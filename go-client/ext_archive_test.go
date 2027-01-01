package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func archiveFixture(t *testing.T) (*App, string) {
	t.Helper()
	base := t.TempDir()
	previous := shortcutArchives
	shortcutArchives = &archiveStore{dataDir: func() string { return filepath.Join(base, "data") }}
	t.Cleanup(func() { shortcutArchives = previous })
	app := &App{plugins: &pluginStore{}}
	app.plugins.active.Store(&map[string]bool{"ggdesk.archive": true})
	return app, t.TempDir()
}

func archiveSample(marker byte) []byte {
	data := make([]byte, 80)
	data[0], data[4], data[5], data[6], data[12], data[19] = 76, 1, 20, 2, 192, 70
	data[24] = marker
	return data
}

func archiveWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func archiveBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func archiveSaveSample(t *testing.T, src string) string {
	t.Helper()
	names := []string{"工作 (2).lnk", "B.LNK"}
	for i, name := range names {
		archiveWrite(t, filepath.Join(src, name), archiveSample(byte(i)))
	}
	id, err := shortcutArchives.save(src, names)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestArchiveInactive(t *testing.T) {
	app, output := archiveFixture(t)
	shortcutArchives.dataDir = func() string {
		t.Fatal("inactive plugin accessed storage")
		return ""
	}
	for _, plugins := range []*pluginStore{nil, {}} {
		app.plugins = plugins
		report := GenerateReport{OutputPath: output, Created: 1}
		app.archiveGenerated(&report, []lnkJob{{Path: filepath.Join(output, "item.lnk")}}, nil)
		raw, err := json.Marshal(report)
		if err != nil || bytes.Contains(raw, []byte("archive")) {
			t.Fatalf("unexpected disabled fields: %s %v", raw, err)
		}
		_, listErr := app.ListShortcutArchives()
		_, verifyErr := app.VerifyShortcutArchive("")
		_, restoreErr := app.RestoreShortcutArchive("", output)
		for _, err := range []error{listErr, verifyErr, restoreErr, app.RemoveShortcutArchive("", true)} {
			if !errors.Is(err, errPluginInactive) {
				t.Fatalf("extension gate: %v", err)
			}
		}
	}
}

func TestArchiveBatchRoundTrip(t *testing.T) {
	app, src := archiveFixture(t)
	if rows, err := app.ListShortcutArchives(); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if _, err := os.Stat(shortcutArchives.path()); !os.IsNotExist(err) {
		t.Fatal("listing created storage")
	}
	id := archiveSaveSample(t, src)
	other := archiveSaveSample(t, src)
	if id == other {
		t.Fatal("two exports merged")
	}
	rows, err := app.ListShortcutArchives()
	if err != nil || len(rows) != 2 || rows[0].Count != 2 || rows[0].OutputPath != src || rows[0].CreatedAt < rows[1].CreatedAt {
		t.Fatalf("list: %+v %v", rows, err)
	}
	files, err := app.VerifyShortcutArchive(id)
	if err != nil || len(files) != 2 || files[0].SHA256 != archiveHash(archiveSample(0)) || files[1].Size != 80 {
		t.Fatalf("verify: %+v %v", files, err)
	}
	dst := t.TempDir()
	original := filepath.Join(src, files[0].Name)
	archiveWrite(t, original, []byte("edited since export"))
	held := filepath.Join(dst, files[1].Name)
	archiveWrite(t, held, []byte("existing"))
	first, err := app.RestoreShortcutArchive(id, dst)
	if err != nil || first.Restored != 1 || !slices.Equal(first.Skipped, []string{files[1].Name}) || len(first.Failures) != 0 {
		t.Fatalf("restore: %+v %v", first, err)
	}
	again, err := app.RestoreShortcutArchive(id, dst)
	if err != nil || again.Restored != 0 || len(again.Skipped) != 2 || len(again.Failures) != 0 {
		t.Fatal(again, err)
	}
	if err := app.RemoveShortcutArchive(id, false); err == nil {
		t.Fatal("missing confirmation")
	}
	if err := app.RemoveShortcutArchive(id, true); err != nil {
		t.Fatal(err)
	}
	if err := app.RemoveShortcutArchive(id, true); err == nil {
		t.Fatal("removed twice")
	}
	rows, err = app.ListShortcutArchives()
	if err != nil || len(rows) != 1 || rows[0].ID != other {
		t.Fatal(rows, err)
	}
	if string(archiveBytes(t, original)) != "edited since export" || string(archiveBytes(t, held)) != "existing" ||
		!bytes.Equal(archiveBytes(t, filepath.Join(dst, files[0].Name)), archiveSample(0)) {
		t.Fatal("changed original, overwritten collision or restored from live source")
	}
}

func TestArchiveFailedGenerationAndRetry(t *testing.T) {
	app, src := archiveFixture(t)
	good, bad, skipped := filepath.Join(src, "good.lnk"), filepath.Join(src, "bad.lnk"), filepath.Join(src, "skipped.lnk")
	archiveWrite(t, good, archiveSample(1))
	archiveWrite(t, skipped, archiveSample(2))
	jobs := []lnkJob{{Path: good}, {Path: skipped}, {Path: bad}}
	run := func() GenerateReport {
		report := GenerateReport{OutputPath: src, Created: 2, FailedIndices: []int{3}, Failures: []string{"failed"}}
		app.archiveGenerated(&report, jobs, map[int]string{1: "failed"})
		return report
	}
	for _, invalid := range [][]byte{nil, {}, []byte("not a link"), make([]byte, archiveLinkLimit+1)} {
		if invalid != nil {
			archiveWrite(t, bad, invalid)
		}
		report := run()
		if report.Archived != 0 || report.ArchiveID != "" || !strings.Contains(report.ArchiveError, "bad.lnk") ||
			report.Created != 2 || !slices.Equal(report.FailedIndices, []int{3}) || !slices.Equal(report.Failures, []string{"failed"}) {
			t.Fatalf("status: %+v", report)
		}
		if rows, err := app.ListShortcutArchives(); err != nil || len(rows) != 0 {
			t.Fatal("partial archive", rows, err)
		}
	}
	archiveWrite(t, bad, archiveSample(3))
	report := run()
	files, err := app.VerifyShortcutArchive(report.ArchiveID)
	if err != nil || report.Archived != 2 || report.ArchiveError != "" || len(files) != 2 ||
		files[0].Name != "good.lnk" || files[1].Name != "bad.lnk" {
		t.Fatalf("retry: %+v %+v %v", report, files, err)
	}
}
