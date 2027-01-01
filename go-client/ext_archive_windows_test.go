package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

func TestArchiveWindowsExport(t *testing.T) {
	enabled, dir := archiveFixture(t)
	app := scanFixture(t)
	app.plugins = enabled.plugins
	target := filepath.Join(t.TempDir(), "fixture.exe")
	archiveWrite(t, target, []byte("synthetic target"))
	keep := filepath.Join(dir, "样例.lnk")
	archiveWrite(t, keep, []byte("unrelated original"))
	input := []ScanResult{
		{Name: "样例", ExePath: target, Selected: true},
		{Name: "跳过", ExePath: target},
		{Name: "空目标", Selected: true},
		{Name: "不存在", ExePath: target + ".missing", Selected: true},
		{Name: "样例", ExePath: target, Selected: true, Args: "--fixture"},
	}
	report, err := app.GenerateShortcutsFromScan(input, dir, false)
	if err != nil || report.Created != 2 || report.Added != 0 || report.Archived != 2 ||
		report.ArchiveError != "" || !slices.Equal(report.FailedIndices, []int{2, 3}) {
		t.Fatalf("native export: %+v %v", report, err)
	}
	files, err := app.VerifyShortcutArchive(report.ArchiveID)
	if err != nil || len(files) != 2 || files[0].Name != "样例 (2).lnk" || files[1].Name != "样例 (3).lnk" {
		t.Fatalf("actual produced names: %+v %v", files, err)
	}
	restore := t.TempDir()
	result, err := app.RestoreShortcutArchive(report.ArchiveID, restore)
	if err != nil || result.Restored != 2 {
		t.Fatal(result, err)
	}
	for _, f := range files {
		if !bytes.Equal(archiveBytes(t, filepath.Join(dir, f.Name)), archiveBytes(t, filepath.Join(restore, f.Name))) {
			t.Fatal("copy differs from generated shortcut", f.Name)
		}
	}

	// A failed archive must not turn successful exports into scan retries.
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	archiveWrite(t, blocked, []byte("unchanged"))
	shortcutArchives.dataDir = func() string { return blocked }
	report, err = app.GenerateShortcutsFromScan(input[:1], dir, true)
	if err != nil || report.Created != 1 || report.Added != 1 || report.Archived != 0 ||
		report.ArchiveError == "" || len(report.FailedIndices) != 0 || len(report.Failures) != 0 {
		t.Fatalf("independent status: %+v %v", report, err)
	}
	if string(archiveBytes(t, keep)) != "unrelated original" || string(archiveBytes(t, blocked)) != "unchanged" ||
		!archiveIsLink(archiveBytes(t, filepath.Join(dir, "样例 (4).lnk"))) {
		t.Fatal("original, storage or generated file changed")
	}

	// A DB failure after generation must not suppress the new archive.
	data := t.TempDir()
	shortcutArchives.dataDir = func() string { return data }
	if err := app.currentDB().Close(); err != nil {
		t.Fatal(err)
	}
	report, err = app.GenerateShortcutsFromScan(input[:1], dir, true)
	if err == nil || report.Created != 1 || report.Archived != 1 || report.Added != 0 {
		t.Fatalf("post-export database failure: %+v %v", report, err)
	}
	if files, err := app.VerifyShortcutArchive(report.ArchiveID); err != nil || len(files) != 1 || files[0].Name != "样例 (5).lnk" {
		t.Fatal(files, err)
	}
}

// Construct a junction between two ephemeral directories without a shell or
// symbolic-link privileges. Mount-point offsets and lengths are in bytes.
func archiveTestJunction(t *testing.T, link, target string) {
	t.Helper()
	if err := os.Mkdir(link, 0700); err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(link)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(path, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	sub, err := windows.UTF16FromString(`\??\` + target)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	data := make([]byte, 16)
	le.PutUint32(data, windows.IO_REPARSE_TAG_MOUNT_POINT)
	le.PutUint16(data[10:], uint16(2*len(sub)-2))
	le.PutUint16(data[12:], uint16(2*len(sub)))
	for _, c := range sub {
		data = le.AppendUint16(data, c)
	}
	data = le.AppendUint16(data, 0)
	le.PutUint16(data[4:], uint16(len(data)-8))
	var written uint32
	if err = windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &written, nil); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveWindowsJunction(t *testing.T) {
	app, src := archiveFixture(t)
	id := archiveSaveSample(t, src)
	outside := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	archiveTestJunction(t, alias, outside)
	if err := os.Mkdir(filepath.Join(outside, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{alias, filepath.Join(alias, "nested")} {
		if _, err := app.RestoreShortcutArchive(id, path); err == nil {
			t.Fatal("restored across junction")
		}
	}
	archiveWrite(t, filepath.Join(outside, "item.lnk"), archiveSample(1))
	if _, err := shortcutArchives.save(alias, []string{"item.lnk"}); err == nil {
		t.Fatal("read source across junction")
	}
	shortcutArchives.dataDir = func() string { return alias }
	if _, err := shortcutArchives.save(src, []string{"B.LNK"}); err == nil {
		t.Fatal("wrote backup across junction")
	}
	if _, err := app.ListShortcutArchives(); err == nil {
		t.Fatal("listed across junction")
	}
	if items, err := os.ReadDir(outside); err != nil || len(items) != 2 {
		t.Fatal("modified junction target", items, err)
	}
}
