//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"GGDeskGo/internal/plugin"
)

func TestPluginTileMaterialsAndIndependentSources(t *testing.T) {
	view, _ := sampleDesktop(t)
	s, _, disk := newFenceTestService(t, view)
	defs := []plugin.Manifest{}
	for _, id := range []string{plugin.Panels, plugin.Widgets, "demo.study"} {
		m, err := plugin.Parse(pluginFixture(t, id))
		if err != nil {
			t.Fatal(err)
		}
		defs = append(defs, m)
	}
	s.panels.registry = newDesktopRegistry(defs)
	for _, pair := range [][2]string{{plugin.Panels, "notes.pdf"}, {"demo.study", "book.pdf"}} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, pair[1]), nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.changePluginSource(pair[0], dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"documents", "demo.study:books"} {
		if err := s.updatePanel(kind, "visible", true); err != nil {
			t.Fatal(err)
		}
	}
	items, issues := s.panelContents(s.panels)
	for key, want := range map[string]string{"documents": "notes.pdf", "demo.study:books": "book.pdf"} {
		if len(items[key]) != 1 || items[key][0].Name != want {
			t.Fatalf("sources crossed: %v / %v", items, issues)
		}
	}
	a := &App{fence: s}
	if err := a.PlaceDesktopTile("documents", 124, 130); err != nil {
		t.Fatal(err)
	}
	if err := a.PlaceDesktopTile("clock", 1, 1); err == nil {
		t.Fatal("hidden item moved")
	}
	if err := a.PlaceDesktopTile("documents", -1, 0); err == nil {
		t.Fatal("negative coordinate accepted")
	}
	if err := a.SetDesktopTile("documents", "locked", true); err != nil {
		t.Fatal(err)
	}
	if err := a.PlaceDesktopTile("documents", 200, 180); err == nil {
		t.Fatal("locked item moved")
	}
	for _, pair := range [][2]string{{"plugin:ggdesk.panels", "mint"}, {"plugin:ggdesk.widgets", "clear"}, {"calendar", "ink"}, {"plugin:demo.study", "solid"}} {
		if err := a.SetDesktopTileStyle(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"#abcd", "#11223300", "#abzzzz", "#-10000", "rgb(0,0,0)"} {
		if a.SetDesktopTileStyle("documents", bad) == nil {
			t.Fatalf("invalid color: %s", bad)
		}
	}
	if err := a.SetDesktopTileStyle("plugin:ggdesk.widgets", "#386AF0"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetDesktopTileStyle("calendar", "#fcf4E6"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetDesktopTileStyle("clock", "invalid"); err == nil {
		t.Fatal("bad style accepted")
	}
	reread := parseDesktopPanels((*disk)[settingDesktopPanels])
	for k, want := range map[string]string{"clock": "#386AF0", "calendar": "#fcf4E6", "documents": "mint", "demo.study:books": "solid", "demo.study:exam": "solid"} {
		if reread.Tiles[k].Style != want {
			t.Fatalf("%s: %+v", k, reread.Tiles[k])
		}
	}
	if d := reread.Tiles["documents"]; !d.Locked || !d.Placed || d.X != 124 || d.Y != 130 || !d.Visible {
		t.Fatal("material overwrote placement", d)
	}
	if len(view.moves) > 0 {
		t.Fatal("tile settings moved Windows icons")
	}
}

func TestPluginInactiveDoesNotStartDesktopServices(t *testing.T) {
	v, _ := sampleDesktop(t)
	s, _, saved := newFenceTestService(t, v)
	(*saved)[settingWidgets] = `{"clock":true,"weather":true,"bluetooth":true}`
	(*saved)[settingDesktopPanels] = `{"tiles":{"recent":{"visible":true,"style":"mint"}}}`
	(*saved)[settingFenceEnabled] = "true"
	started := false
	s.startLayer = func() { started = true }
	s.setRegistry(newDesktopRegistry(nil))
	if started || s.stopPoll != nil || s.weatherLoop != nil || s.hasTiles() || s.isEnabled() {
		t.Fatal("inactive plugin started work")
	}
	if err := s.updatePanel("recent", "visible", true); err == nil {
		t.Fatal("inactive plugin changed")
	}
	if err := s.setWidgets(DesktopWidgetSettings{Clock: true}); err == nil {
		t.Fatal("disabled widgets changed")
	}
	p := parseDesktopPanels((*saved)[settingDesktopPanels])
	if !p.Tiles["recent"].Visible || p.Tiles["recent"].Style != "mint" {
		t.Fatal("lost preferences")
	}
	s.shutdown()
}

func TestDesktopColorContrastAndTransparency(t *testing.T) {
	for style, white := range map[string]bool{"#000000": true, "#ffffff": false, "#ff00ff": false, "#717171": true, "#0066ff": true, "#ffbc43": false} {
		p := finishFor(style, false).palette
		if (p.text.r == 255) != white || p.text == p.body || p.body.colorRef() == fenceKeyColor || p != finishFor(style, true).palette {
			t.Errorf("%s: %+v", style, p)
		}
	}
}

func TestDesktopTileMaterialOpacityAndContent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent, err := createFenceLayerWindow()
	if err != nil {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(parent)
	layer := &fenceLayerService{}
	defer layer.teardown()
	r := fenceLayerRequest{scale: 1, grid: FenceGrid{Width: 1200, Height: 900, SpacingX: 76, SpacingY: 84},
		now:     time.Date(2026, 12, 30, 9, 35, 0, 0, time.Local),
		widgets: []FenceWidget{{Kind: "clock", Title: "时钟", W: 294, H: 158}, {Kind: "documents", Title: "文档", W: 294, H: 244, Y: 200}, {Kind: "demo.study:exam", Template: "countdown", Title: "考试倒计时", date: "2027-06-07", W: 294, H: 244, Y: 500}},
		items:   map[string][]panelItem{"documents": {{Name: "假期安排.pdf"}}}}
	getAlpha := user32.NewProc("GetLayeredWindowAttributes")
	for _, style := range append(desktopStyles, "#ff00ff", "#2a2749", "#f7f8f9") {
		for i := range r.widgets {
			r.widgets[i].Style = style
		}
		if err := layer.syncTiles(parent, r); err != nil {
			t.Fatal(err)
		}
		for _, tile := range layer.tiles {
			for window, want := range map[uintptr]uintptr{tile.hwnd: finishFor(style, false).opacity, tile.overlay: 255} {
				var alpha byte
				if ok, _, _ := getAlpha.Call(window, 0, uintptr(unsafe.Pointer(&alpha)), 0); ok == 0 || uintptr(alpha) != want {
					t.Fatalf("%s opacity %d, expected %d", style, alpha, want)
				}
			}
			pixels := 0
			for i := 0; i < len(tile.canvas.bits); i += 4 {
				b := tile.canvas.bits[i : i+3]
				if b[0] != 255 || b[1] != 0 || b[2] != 255 {
					pixels++
				}
			}
			if pixels < 160 || pixels > tile.widget.W*tile.widget.H/2 {
				t.Fatalf("%s/%s: unexpected content pixels %d", style, tile.widget.Kind, pixels)
			}
			if tile.widget.Kind == "clock" {
				t.Logf("style=%s background=%d content=255 glyphPixels=%d", style, finishFor(style, false).opacity, pixels)
			}
		}
	}
}
