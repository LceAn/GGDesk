package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestArchiveCorruptionIsolatedBeforeRestore(t *testing.T) {
	app, src := archiveFixture(t)
	id := archiveSaveSample(t, src)
	good := archiveSaveSample(t, src)
	batchPath := func(id string) string { return filepath.Join(shortcutArchives.path(), id+archiveSuffix) }
	path := batchPath(id)
	saved := archiveBytes(t, path)
	badPayload := bytes.Clone(saved)
	badPayload[len(badPayload)-1] ^= 1
	badLength := bytes.Clone(saved)
	binary.LittleEndian.PutUint32(badLength[len(archiveMagic):], archiveHeaderLimit+1)
	dst := t.TempDir()
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"excessive header", badLength},
		{"different batch", archiveBytes(t, batchPath(good))},
		{"truncated", saved[:len(saved)-1]},
		{"trailing", append(bytes.Clone(saved), 0)},
		{"last file", badPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archiveWrite(t, path, tc.data)
			if files, err := app.VerifyShortcutArchive(id); err == nil || len(files) != 0 {
				t.Fatal(files, err)
			}
			if _, err := app.RestoreShortcutArchive(id, dst); err == nil {
				t.Fatal("restored corrupted backup")
			}
			if items, err := os.ReadDir(dst); err != nil || len(items) != 0 {
				t.Fatal("wrote before full validation", items, err)
			}
			rows, err := app.ListShortcutArchives()
			if err != nil || len(rows) != 2 {
				t.Fatal("healthy batch unavailable", rows, err)
			}
			for _, row := range rows {
				if row.ID == good && (row.Issue != "" || row.Count != 2) {
					t.Fatalf("healthy batch: %+v", row)
				}
			}
			if tc.name == "different batch" && app.RemoveShortcutArchive(id, true) == nil {
				t.Fatal("deleted substituted batch")
			}
		})
	}
	archiveWrite(t, path, saved)
	if report, err := app.RestoreShortcutArchive(id, dst); err != nil || report.Restored != 2 {
		t.Fatal("retry", report, err)
	}
	archiveWrite(t, path, badPayload)
	if err := app.RemoveShortcutArchive(id, true); err != nil {
		t.Fatal("could not remove identified batch with corrupt payload", err)
	}
}

func TestArchiveRejectsUntrustedPaths(t *testing.T) {
	app, src := archiveFixture(t)
	id := archiveSaveSample(t, src)
	outside := t.TempDir()
	for _, bad := range []string{"", "..", "../" + id, id + archiveSuffix, strings.ToUpper(id), strings.Repeat("x", 64), outside} {
		_, verify := app.VerifyShortcutArchive(bad)
		_, restore := app.RestoreShortcutArchive(bad, outside)
		if verify == nil || restore == nil || app.RemoveShortcutArchive(bad, true) == nil {
			t.Fatalf("accepted untrusted ID %q", bad)
		}
	}
	for _, dst := range []string{"", ".", "..", shortcutArchives.path(),
		outside + `\..\` + filepath.Base(outside), filepath.Join(outside, "missing")} {
		if _, err := app.RestoreShortcutArchive(id, dst); err == nil {
			t.Fatalf("accepted directory %q", dst)
		}
	}
	for _, name := range []string{"..", "../x.lnk", `..\x.lnk`, `C:\x.lnk`, `dir/x.lnk`, "x:stream.lnk", ".lnk", "x.exe", "x.lnk.", "x.lnk ", "x\n.lnk"} {
		if archiveLinkName(name) {
			t.Errorf("accepted file name %q", name)
		}
	}
	if _, err := shortcutArchives.save(src, []string{"B.lnk", "b.LNK"}); err == nil {
		t.Fatal("duplicate names")
	}
	// Even a self-consistent digest does not authorize a path from a manifest.
	data := archiveSample(1)
	meta := archiveManifest{
		CreatedAt: 1, Nonce: "fixture", OutputPath: src,
		Files: []ArchiveFile{{Name: "../escape.lnk", Size: len(data), SHA256: archiveHash(data)}},
	}
	header, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	evil := archiveHash(header)
	raw := binary.LittleEndian.AppendUint32([]byte(archiveMagic), uint32(len(header)))
	raw = append(raw, header...)
	archiveWrite(t, filepath.Join(shortcutArchives.path(), evil+archiveSuffix), append(raw, data...))
	if _, err := app.RestoreShortcutArchive(evil, outside); err == nil {
		t.Fatal("restored traversal from validly hashed manifest")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestArchiveExclusiveWriteAndReplacement(t *testing.T) {
	dir := t.TempDir()
	root, err := archiveDirectory(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const name = "copy.lnk"
	info, err := archiveWriteNew(root, name, archiveSample(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archiveWriteNew(root, name, archiveSample(2)); !errors.Is(err, os.ErrExist) {
		t.Fatal("exclusive create did not report collision", err)
	}
	if err := root.Rename(name, "kept.lnk"); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveWriteNew(root, name, archiveSample(3)); err != nil {
		t.Fatal(err)
	}
	if err := archiveRemoveSame(root, name, info); err == nil {
		t.Fatal("cleanup removed a replacement")
	}
	if !bytes.Equal(archiveBytes(t, filepath.Join(dir, name)), archiveSample(3)) ||
		!bytes.Equal(archiveBytes(t, filepath.Join(dir, "kept.lnk")), archiveSample(1)) {
		t.Fatal("changed a previously created file")
	}
}

func TestArchiveHardLinksAndQuota(t *testing.T) {
	app, src := archiveFixture(t)
	id := archiveSaveSample(t, src)
	root := shortcutArchives.path()
	path := filepath.Join(root, id+archiveSuffix)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := app.VerifyShortcutArchive(id); err == nil || app.RemoveShortcutArchive(id, true) == nil {
		t.Fatal("accepted hard-linked backup")
	}
	if err := os.Link(filepath.Join(src, "B.LNK"), filepath.Join(src, "alias.lnk")); err != nil {
		t.Fatal(err)
	}
	if _, err := shortcutArchives.save(src, []string{"alias.lnk"}); err == nil {
		t.Fatal("accepted hard-linked source")
	}
	if _, err := shortcutArchives.save(src, make([]string, archiveFileLimit+1)); err == nil {
		t.Fatal("accepted oversized list")
	}
	for i := range archiveCountLimit - 1 {
		archiveWrite(t, filepath.Join(root, fmt.Sprintf("%064x%s", i, archiveSuffix)), nil)
	}
	if _, err := shortcutArchives.save(src, []string{"工作 (2).lnk"}); err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatal("batch quota", err)
	}
	if !bytes.Equal(archiveBytes(t, path), archiveBytes(t, alias)) {
		t.Fatal("modified existing backup")
	}
}

func TestArchiveConcurrentRetry(t *testing.T) {
	app, src := archiveFixture(t)
	id := archiveSaveSample(t, src)
	dst := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan ArchiveRestoreReport, 4)
	for range cap(results) {
		wg.Go(func() {
			r, err := app.RestoreShortcutArchive(id, dst)
			if err != nil || len(r.Failures) != 0 {
				t.Errorf("restore: %+v %v", r, err)
			}
			results <- r
		})
	}
	wg.Wait()
	close(results)
	var restored, skipped int
	for r := range results {
		restored += r.Restored
		skipped += len(r.Skipped)
	}
	if restored != 2 || skipped != 6 {
		t.Fatal("concurrent counts", restored, skipped)
	}
	if entries, err := os.ReadDir(dst); err != nil || len(entries) != 2 {
		t.Fatal("temporary file leaked", entries, err)
	}
}
