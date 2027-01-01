//go:build windows

package main

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestDesktopLinkResources(t *testing.T) {
	a, d := migrationFixture(t)
	dir := t.TempDir()
	ico := filepath.Join(os.Getenv("SystemRoot"), "System32", "shell32.dll")
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	link := filepath.Join(dir, "custom, icon.lnk")
	target := filepath.Join(dir, "normal.lnk")
	for _, tc := range []struct {
		s     string
		index int
	}{
		{`"C:\A,b\logo.dll",-7`, -7}, {`C:\A,b\logo.dll,3`, 3},
	} {
		if loc, index, ok := parseIconLocation(tc.s); !ok || loc != `C:\A,b\logo.dll` || index != tc.index {
			t.Fatal(loc, index, ok)
		}
	}
	if img := localLinkResource(link, `\\server\share\image.ico`, 0); img != nil {
		t.Fatal("non-local resource")
	}
	if img := localLinkResource(link, "https://example.invalid/favicon.ico", 0); img != nil {
		t.Fatal("remote icon")
	}
	jobs := []lnkJob{{Path: target, Target: exe}}
	if failures, err := createShortcutFilesBatch(jobs); err != nil || len(failures) > 0 {
		t.Fatal(failures, err)
	}
	internet := filepath.Join(dir, "game.url")
	if err := os.WriteFile(internet, []byte("[InternetShortcut]\r\nURL=steam://rungameid/1\r\nIconFile="+ico+"\r\nIconIndex=3\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	custom, err := pngDataURL(scaleIconTo(iconResourceImage(ico, 3), launcherIconSize))
	if err != nil || custom == "" {
		t.Fatal(err)
	}
	normal := fileIconToBase64(exe)
	if normal == "" || normal == custom {
		t.Fatal("expected different icons")
	}
	for _, tc := range []struct{ path, want string }{{target, normal}, {internet, custom}} {
		if got := a.GetIconBase64(tc.path, "", "desktop_preview", ""); got != tc.want {
			t.Errorf("wrong preview: %s", filepath.Base(tc.path))
		}
		if got := a.GetIconBase64("", tc.path, "desktop_link", ""); got != tc.want {
			t.Errorf("wrong launcher icon: %s", filepath.Base(tc.path))
		}
	}
	if d.Hidden || len(d.setCalls) != 0 {
		t.Fatal("desktop changed")
	}
}

func TestDesktopIconRefreshScope(t *testing.T) {
	a, d := migrationFixture(t)
	file := filepath.Join(t.TempDir(), "custom.url")
	update := func(index string) {
		text := "[InternetShortcut]\r\nURL=https://example.invalid/\r\nIconFile=%SystemRoot%\\System32\\shell32.dll\r\nIconIndex=" + index + "\r\n"
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	update("3")
	d.Items = []desktopEntry{{Name: "Custom", Kind: "desktop_link", Path: file}}
	preview, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	key := iconCacheKey(file)
	other := iconCacheKey("other.exe")
	defer iconCache.Delete(key)
	defer iconCache.Delete(other)
	iconCache.Store(key, "arrow")
	iconCache.Store(other, "keep")
	if _, err = a.db.Exec("INSERT INTO icon_cache(key,data_url) VALUES (?,'arrow'),(?,'keep')", key, other); err != nil {
		t.Fatal(err)
	}
	s, err := a.MigrateDesktopWithVisibility(preview.Token, true)
	if err != nil {
		t.Fatal(err)
	}
	first := a.GetIconBase64("", file, "desktop_link", "Custom")
	if first == "" || first == "arrow" {
		t.Fatal("stale pre-migration cache")
	}
	update("13")
	second := a.GetIconBase64(file, "", "desktop_preview", "Custom")
	if second == "" || second == first {
		t.Fatal("preview did not pick up the new icon")
	}
	if got := a.GetIconBase64("", file, "desktop_link", "Custom"); got != first {
		t.Fatal("preview replaced the launcher cache")
	}
	if n, err := a.RefreshDesktopIcons(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := a.GetIconBase64("", file, "desktop_link", "Custom"); got != second {
		t.Fatal("stale refreshed image")
	}
	if got, ok := a.loadIconFromDisk(other); !ok || got != "keep" {
		t.Fatal("unrelated disk cache changed")
	}
	if got, ok := iconCache.Load(other); !ok || got != "keep" {
		t.Fatal("unrelated memory cache changed")
	}
	after, err := a.GetDesktopMigrationState()
	if err != nil || s != after || len(d.setCalls) > 0 {
		t.Fatal("refresh changed desktop or snapshot")
	}
}

// Optional end-to-end check. Work on a private copy of a consistent SQLite
// backup; the Explorer adapter here never calls the real visibility setter.
func TestDesktopUpgradeOnBackup(t *testing.T) {
	src := os.Getenv("GGDESK_DESKTOP_CHECK_BACKUP")
	if src == "" {
		t.Skip("requires an offline SQLite snapshot")
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "upgrade.db")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	d := &simulatedDesktop{desktopCapture: desktopCapture{Hidden: true}}
	a := &App{db: db, dbPath: path, migration: d}
	before, err := currentDesktopSnapshot(db)
	if err != nil || before == nil || before.Pending {
		t.Fatal("expected a complete active snapshot", err)
	}
	original, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.initSchema(); err != nil {
		t.Fatal(err)
	}
	updated, err := currentDesktopSnapshot(db)
	if err != nil || updated == nil || !updated.Classified || before.DesktopMigrationState != updated.DesktopMigrationState {
		t.Fatal("snapshot changed", err)
	}
	items, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || len(items) != len(original) {
		t.Fatal("missing items", err)
	}
	counts := map[string]int{}
	changed := 0
	for i, item := range items {
		counts[item.Category]++
		if item.Category != original[i].Category {
			changed++
		}
		item.Category = original[i].Category
		if !reflect.DeepEqual(item, original[i]) {
			t.Fatalf("launch data changed: id=%d", item.ID)
		}
	}
	if len(d.setCalls) > 0 {
		t.Fatal("upgrade touched the desktop")
	}
	clearIconMemoryCache()
	defer clearIconMemoryCache()
	pics := make([]string, len(items))
	workers := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, item := range items {
		workers <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-workers }()
			pics[i] = a.GetIconBase64(item.ExePath, item.LnkPath, item.SourceType, item.Name)
		}()
	}
	wg.Wait()
	unique := map[string]bool{}
	valid := 0
	for i, pic := range pics {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(pic, "data:image/png;base64,"))
		if err != nil {
			t.Errorf("bad image id=%d", items[i].ID)
			continue
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil || img.Bounds().Dx() != launcherIconSize || img.Bounds().Dy() != launcherIconSize || !imageHasInk(imageToRGBA(img)) {
			t.Errorf("empty or wrong-size image id=%d source=%s", items[i].ID, items[i].SourceType)
			continue
		}
		valid++
		unique[pic] = true
	}
	t.Logf("items=%d changedCategories=%d groups=%d counts=%v PNG=%d unique=%d idsPathsArgsUnchanged=true tokenUnchanged=true shellWrites=%d", len(items), changed, len(counts), counts, valid, len(unique), len(d.setCalls))
	if counts[defaultCategory] != 0 {
		t.Error("unclassified entries")
	}
	if err = a.initSchema(); err != nil {
		t.Fatal(err)
	}
	again, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || !reflect.DeepEqual(items, again) {
		t.Fatal("non-idempotent upgrade", err)
	}
	report, err := a.RestoreDesktopMigration(before.Token)
	if err != nil || report.Removed != before.Added || report.Kept != 0 {
		t.Fatal(report, err)
	}
	list, err := a.ListShortcuts(ShortcutFilter{})
	if err != nil || len(list) != before.Total-before.Added {
		t.Fatal("undo did not restore count", err)
	}
	categories, err := a.GetCategories(false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("simulatedRestore removed=%d kept=%d remaining=%d categories=%v visible=%v", report.Removed, report.Kept, len(list), categories, !d.Hidden)
}
