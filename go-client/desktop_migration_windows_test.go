//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopMigrationPreviewIconsAreTransient(t *testing.T) {
	a, desk := migrationFixture(t)
	for _, i := range []int{0, 1} {
		path := desk.Items[i].Path
		icon := a.GetIconBase64(path, "", "desktop_preview", "")
		if !strings.HasPrefix(icon, "data:image/png;base64,") {
			t.Fatal("missing preview icon")
		}
		if _, hit := iconCache.Load(iconCacheKey(path)); hit {
			t.Fatal("preview must not poison the high-resolution launcher cache")
		}
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM icon_cache").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestDesktopMigrationLinksVsScan(t *testing.T) {
	a, desk := migrationFixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	alias := filepath.Join(dir, "A.lnk")
	primary := filepath.Join(dir, "B.lnk")
	jobs := []lnkJob{
		{Path: alias, Target: exe, Args: "--profile=work"},
		{Path: primary, Target: exe, Args: "--profile=work"},
		{Path: filepath.Join(dir, "C.lnk"), Target: exe, Args: "--profile=home"},
	}
	if failed, err := createShortcutFilesBatch(jobs); err != nil || len(failed) != 0 {
		t.Fatal(failed, err)
	}
	desk.Items = []desktopEntry{{Name: "B", Kind: "desktop_link", Path: primary}}
	opts := ScanOptions{CustomPath: dir, IncludeLinks: true}
	rows, err := a.ScanPrograms(opts)
	if err != nil || len(rows) != 2 || rows[0].LnkPath != alias {
		t.Fatal(rows, err)
	}
	preview, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.MigrateDesktop(preview.Token)
	if err != nil || s.Added != 1 {
		t.Fatal(s, err)
	}
	matches, err := a.ScanLibraryMatches(rows)
	if err != nil || len(matches) != 1 || matches[0] != preview.Entries[0].Category || matches[0] == defaultCategory {
		t.Fatal("same launch profile should match, other profile should remain new", matches, err)
	}
	if n, err := a.AddScanResults(rows[:1]); err != nil || n != 0 {
		t.Fatal("duplicate import", n, err)
	}
	if _, err := a.RestoreDesktopMigration(s.Token); err != nil {
		t.Fatal(err)
	}
	if matches, err := a.ScanLibraryMatches(rows); err != nil || len(matches) != 0 {
		t.Fatal("stale matches", matches, err)
	}
	if n, err := a.AddScanResults(rows[:1]); err != nil || n != 1 {
		t.Fatal("import after restore", n, err)
	}
	desk.Items = append(desk.Items, desktopEntry{Name: "A", Kind: "desktop_link", Path: alias})
	preview, err = a.PreviewDesktopMigration()
	if err != nil || preview.Existing != 1 || preview.Total != 2 {
		t.Fatal("keep both desktop icons, reuse only one record", preview, err)
	}
	s, err = a.MigrateDesktop(preview.Token)
	if err != nil || s.Added != 1 || s.Available != 2 {
		t.Fatal(s, err)
	}
	if r, err := a.RestoreDesktopMigration(s.Token); err != nil || r.Removed != 1 {
		t.Fatal(r, err)
	}
	// The same .lnk filename in the library can describe an earlier launch
	// profile. Do not replace that entry or claim it is the new profile.
	if _, err := a.db.Exec("UPDATE shortcuts SET args='--profile=old' WHERE lnk_path=? AND deleted_at IS NULL", alias); err != nil {
		t.Fatal(err)
	}
	if matches, err := a.ScanLibraryMatches(rows); err != nil || len(matches) != 0 {
		t.Fatal("reused the old profile by link path", matches, err)
	}
	if p, err := a.PreviewDesktopMigration(); err != nil || p.Existing != 0 {
		t.Fatal("desktop ignored changed link arguments", p, err)
	}
}

// Opt-in, read-only integration check. No user paths or names in the log.
func TestDesktopMigrationReadOnly(t *testing.T) {
	if os.Getenv("GGDESK_VERIFY_DESKTOP") != "read-only" {
		t.Skip("requires interactive Explorer desktop")
	}
	a := scanFixture(t)
	preview, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	positions := 0
	if visible, err := a.GetDesktopIconsVisible(); err != nil || visible == preview.WasHidden {
		t.Fatal("visibility disagrees with Explorer", visible, err)
	}
	icons := 0
	for _, e := range preview.Entries {
		if e.Position != nil {
			positions++
		}
		if e.Kind == "desktop_shell" {
			if icon := a.GetIconBase64(e.Path, "", "desktop_preview", e.Name); icon != "" {
				icons++
			}
		}
	}
	t.Logf("enumerated=%d categories=%v positions=%d namespaceIcons=%d hidden=%v", preview.Total, preview.Counts, positions, icons, preview.WasHidden)
	if preview.Total != len(preview.Entries) || preview.Total < 1 || preview.Token == "" {
		t.Fatal("empty preview")
	}
	if active, err := a.GetDesktopMigrationState(); err != nil || active.Active {
		t.Fatal("preview must not create a snapshot", err)
	}
}
