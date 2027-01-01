package main

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSmartPanelsReadFilesByKindWithoutTouchingSources(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"新.PDF", "旧.docx", "a.JPG", "b.WEBM", "c.7Z", "~$editing.docx", "desktop.ini", ".ignored.txt", "shell.url", "快捷方式.lnk", "setup.exe", "command.bat"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	older := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, "旧.docx"), older, older); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "folder.pdf"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "folder.pdf", "inside.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	p := parseDesktopPanels("")
	p.registry = testDesktopRegistry(t)
	for _, k := range p.registry.order {
		if k != "recent" && k != "pinned" {
			p.Tiles[k] = DesktopTileOption{Visible: true}
		}
	}
	items, errs := p.contents([]string{root}, func(string) ([]panelItem, error) { t.Fatal("disabled shortcut grid queried"); return nil, nil })
	if len(errs) != 0 || len(items) != 5 {
		t.Fatalf("items: %v issues: %v", items, errs)
	}
	for kind, want := range map[string]string{"documents": "新.PDF", "images": "a.JPG", "media": "b.WEBM", "archives": "c.7Z", "folders": "folder.pdf"} {
		got := items[kind]
		if len(got) == 0 || got[0].Name != want || got[0].Path != filepath.Join(root, want) {
			t.Fatalf("%s: %v", kind, got)
		}
	}
	if len(items["documents"]) != 2 {
		t.Fatalf("unexpected nested or temporary files %v", items)
	}
	if data, err := os.ReadFile(filepath.Join(root, "新.PDF")); err != nil || string(data) != "新.PDF" {
		t.Fatal("source file changed")
	}
	p.Source = filepath.Join(root, "folder.pdf")
	custom, _ := p.contents([]string{root}, nil)
	if len(custom["documents"]) != 1 || custom["documents"][0].Name != "inside.txt" {
		t.Fatalf("custom source: %v", custom)
	}
	p.Source = filepath.Join(root, "gone")
	_, errs = p.contents([]string{root}, nil)
	if len(errs) != 5 {
		t.Fatalf("missing source should be reported: %v", errs)
	}
}

func TestSmartPanelRecentAndPinnedUseRealRunHistory(t *testing.T) {
	app := newShortcutFixture(t)
	for i, name := range []string{"未打开", "最近", "较早", "已删除", "已固定"} {
		insertShortcut(t, app, int64(i+1), name, name+".exe", "custom", i)
	}
	for _, sql := range []string{
		"UPDATE shortcuts SET last_run_at='2026-03-01 12:00:00' WHERE id=2",
		"UPDATE shortcuts SET last_run_at='2026-01-01 12:00:00' WHERE id=3",
		"UPDATE shortcuts SET last_run_at='2026-04-01 12:00:00',deleted_at='2026-04-01',is_pinned=1 WHERE id=4",
		"UPDATE shortcuts SET is_pinned=1 WHERE id=5",
	} {
		if _, err := app.db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	recent, err := app.panelShortcuts("recent")
	if err != nil || len(recent) != 2 || recent[0].ShortcutID != 2 || recent[1].ShortcutID != 3 {
		t.Fatalf("%v, %v", recent, err)
	}
	pinned, err := app.panelShortcuts("pinned")
	if err != nil || len(pinned) != 1 || pinned[0].Name != "已固定" {
		t.Fatalf("%v, %v", pinned, err)
	}
}

func TestSmartPanelManualPositionsAndAutoPlacement(t *testing.T) {
	p := parseDesktopPanels(`{"tiles":{"recent":{"visible":true,"placed":true,"x":90,"y":110,"locked":true},"clock":{"placed":true,"x":0,"y":0},"bad":{"visible":true}}}`)
	p.registry = testDesktopRegistry(t)
	if _, ok := p.Tiles["bad"]; ok {
		t.Fatal("unknown type accepted")
	}
	p.Tiles["clock"] = DesktopTileOption{Placed: true, X: 2500, Y: 1700}
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, Width: 1366, Height: 750}
	tiles := p.arrange(DesktopWidgetSettings{Clock: true, Calendar: true}, grid, nil, nil)
	if len(tiles) != 3 {
		t.Fatalf("tiles: %+v", tiles)
	}
	for i, w := range tiles {
		if w.X < 0 || w.Y < 0 || w.X+w.W > grid.Width || w.Y+w.H > grid.Height {
			t.Fatalf("outside desktop: %+v", w)
		}
		if w.Kind == "recent" && (!w.Locked || w.X != 90 || w.Y != 110) {
			t.Fatalf("manual position lost: %+v", w)
		}
		for _, other := range tiles[:i] {
			if fenceRectsOverlap(w.X, w.Y, w.W, w.H, other.X, other.Y, other.W, other.H) {
				t.Fatalf("overlap: %v", tiles)
			}
		}
	}
	if p.Tiles["clock"].X != 2500 {
		t.Fatal("smaller viewport overwrote saved position")
	}
}

func TestPanelKeyValidation(t *testing.T) {
	stored := settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": "Ctrl+Alt+G", "hotkey_hide": "Ctrl+Alt+H", "hotkey_search": "Ctrl+Alt+K"})
	app := newShortcutFixture(t)
	for _, invalid := range []string{"Ctrl+Alt+H", "ctrl+alt+g", "Ctrl+Alt+X+P", "Alt+"} {
		next := maps.Clone(stored)
		next["hotkey_search"] = invalid
		if err := app.applyHotkeySetting(next, stored); err == nil || !maps.Equal(next, stored) {
			t.Fatalf("accepted or did not roll back: %q", invalid)
		}
	}
	next := maps.Clone(stored)
	next["hotkey_hide"], next["hotkey_search"] = "", "alt+ctrl+j"
	if err := app.applyHotkeySetting(next, stored); err != nil || next["hotkey_hide"] != "" || next["hotkey_search"] != "Ctrl+Alt+J" {
		t.Fatalf("%+v: %v", next, err)
	}
	insertShortcut(t, app, 1, "Mail", "mail.exe", "custom", 1)
	if _, err := app.db.Exec("UPDATE shortcuts SET hotkey='Ctrl+Alt+M' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	next = maps.Clone(stored)
	next["hotkey_hide"] = "Ctrl+Alt+M"
	if err := app.applyHotkeySetting(next, stored); err == nil {
		t.Fatal("panel took over a shortcut")
	}
	if err := app.SetShortcutHotkey(1, "Ctrl+Alt+K"); err == nil {
		t.Fatal("shortcut took over global search")
	}
}

func TestPanelDefaultsRespectExistingShortcutAndUserKeys(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Mail", "mail.exe", "custom", 1)
	if _, err := app.db.Exec("UPDATE shortcuts SET hotkey='alt+ctrl+k' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	changes := app.availablePanelDefaults(map[string]string{"hotkey": "alt+ctrl+h"})
	if len(changes) != 2 || changes["hotkey_search"] != "" || changes["hotkey_hide"] != "" {
		t.Fatalf("conflicting defaults: %v", changes)
	}
	if len(app.availablePanelDefaults(map[string]string{"hotkey_search": "Ctrl+Shift+J"})) != 0 {
		t.Fatal("explicit settings replaced")
	}
}

func TestCompactGeometryProfileIndependentFromSettings(t *testing.T) {
	large, w, h := geometryProfile(false)
	small, sw, sh := geometryProfile(true)
	if large == small || w != 760 || h != 560 || sw != 360 || sh != 240 {
		t.Fatalf("window profiles: %s %s", large, small)
	}
	stored := map[string]string{large: "1120x760+400+131", small: "520x300+2+4"}
	next := map[string]string{large: "", small: ""}
	preserveBackendOwnedSettings(next, stored)
	if !maps.Equal(stored, next) {
		t.Fatalf("stale frontend overwrote dimensions: %v", next)
	}
}
