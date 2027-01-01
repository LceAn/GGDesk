//go:build windows

package main

import (
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// 仅在显式选择时将一个测试图块短暂挂到真实桌面。通过父窗口命中测试核对层级，
// 不点击、不移动桌面的图标，也不要求把别的程序最小化。
func TestDesktopTileShellHost(t *testing.T) {
	if os.Getenv("GGDESK_TILE_LIVE") != "1" {
		t.Skip("manual desktop host test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	list := findDesktopListView()
	parent, _, _ := procGetParent.Call(list)
	if parent == 0 {
		t.Fatal("no desktop")
	}
	layer := &fenceLayerService{}
	defer layer.teardown()
	w, h := desktopViewSize()
	x, y := w-330, 80
	view, _ := sampleDesktop(t)
	s, _, saved := newFenceTestService(t, view)
	s.panels = DesktopPanelSettings{registry: testDesktopRegistry(t), Tiles: map[string]DesktopTileOption{"documents": {Visible: true}}}
	done := make(chan struct{}, 1)
	s.onPosition = func(string, int, int) { done <- struct{}{} }
	req := fenceLayerRequest{
		grid: FenceGrid{Width: w, Height: h, SpacingX: 76, SpacingY: 84}, scale: 1, now: time.Now(),
		move:    s.rememberTile,
		widgets: []FenceWidget{{Kind: "documents", Title: "文档", X: x, Y: y, W: 290, H: 244}},
		items:   map[string][]panelItem{"documents": {{Name: "项目清单.xlsx"}, {Name: "报告.pdf"}, {Name: "设计规范.docx"}}},
	}
	if err := layer.display(req); err != nil {
		t.Fatal(err)
	}
	tile := layer.tiles["documents"]
	user32.NewProc("UpdateWindow").Call(tile.hwnd)
	check := user32.NewProc("ChildWindowFromPointEx")
	hit, _, _ := check.Call(parent, uintptr(uint32(x+50))|uintptr(uint32(y+50))<<32, 1|2|4)
	if hit != tile.hwnd {
		t.Fatalf("hit %s (%x), want tile (%x)", windowClass(hit), hit, tile.hwnd)
	}
	other, _, _ := check.Call(parent, uintptr(uint32(x-20))|uintptr(uint32(y+50))<<32, 1|2|4)
	if other == tile.hwnd {
		t.Fatal("outside area blocked")
	}
	t.Logf("host=%s tile=%s outside=%s desktop=%dx%d", windowClass(parent), windowClass(hit), windowClass(other), w, h)

	// 只给测试图块自己的窗口过程派发拖动消息，持久化也只写测试配置。
	send := user32.NewProc("SendMessageW")
	mouse := func(msg, px, py int) {
		send.Call(tile.hwnd, uintptr(msg), 1, uintptr(uint16(px))|uintptr(uint16(py))<<16)
	}
	mouse(tileDown, 120, 20)
	mouse(tileMotion, 40, 76)
	mouse(tileUp, 120, 20)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("desktop drag did not persist")
	}
	wantX, wantY := x-80, y+56
	point := pointValue{}
	if ok, _, _ := user32.NewProc("ClientToScreen").Call(tile.hwnd, uintptr(unsafe.Pointer(&point))); ok == 0 {
		t.Fatal("cannot measure desktop tile")
	}
	if ok, _, _ := user32.NewProc("ScreenToClient").Call(parent, uintptr(unsafe.Pointer(&point))); ok == 0 || int(point.X) != wantX || int(point.Y) != wantY {
		t.Fatalf("desktop position: %v, want %d,%d", point, wantX, wantY)
	}
	reloaded := parseDesktopPanels((*saved)[settingDesktopPanels])
	reloaded.registry = testDesktopRegistry(t)
	tiles := reloaded.arrange(DesktopWidgetSettings{}, req.grid, nil, nil)
	if len(tiles) != 1 || tiles[0].X != wantX || tiles[0].Y != wantY || len(view.moves) != 0 {
		t.Fatalf("restored: %+v, icon moves: %d", tiles, len(view.moves))
	}
	t.Logf("drag=%d,%d -> %d,%d reloaded=%d,%d iconMoves=%d", x, y, point.X, point.Y, tiles[0].X, tiles[0].Y, len(view.moves))
}

func TestPanelSettingsPreservePositionsAndNeverMoveIcons(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, shown, saved := newFenceTestService(t, view)
	service.listShortcuts = func(kind string) ([]panelItem, error) { return []panelItem{{Name: "One", ShortcutID: 4}}, nil }
	if err := service.updatePanel("recent", "visible", true); err != nil {
		t.Fatal(err)
	}
	if len(*shown) == 0 || len((*shown)[0].widgets) != 1 || len((*shown)[0].boxes) != 0 {
		t.Fatal("no smart panel or unexpected legacy boxes")
	}
	first := (*shown)[0].widgets[0]
	if err := service.updatePanel("recent", "locked", true); err != nil {
		t.Fatal(err)
	}
	if slot := service.panels.Tiles["recent"]; !slot.Placed || slot.X != first.X || slot.Y != first.Y {
		t.Fatalf("locking did not pin the current position: %+v", slot)
	}
	if err := service.updatePanel("recent", "locked", false); err != nil {
		t.Fatal(err)
	}
	service.rememberTile("recent", 260, 118)
	if err := service.updatePanel("recent", "locked", true); err != nil {
		t.Fatal(err)
	}
	service.rememberTile("recent", 0, 0)
	if err := service.updatePanel("recent", "visible", false); err != nil {
		t.Fatal(err)
	}
	p := parseDesktopPanels((*saved)[settingDesktopPanels])
	recent := p.Tiles["recent"]
	if recent.Visible || !recent.Locked || !recent.Placed || recent.X != 260 || recent.Y != 118 {
		t.Fatalf("saved options: %+v", p)
	}
	if err := service.updatePanel("recent", "visible", true); err != nil {
		t.Fatal(err)
	}
	if err := service.setEnabled(false); err != nil {
		t.Fatal(err)
	}
	state := service.state()
	if len(state.Widgets) != 1 || state.Widgets[0].X != 260 || !state.Widgets[0].Locked || state.PanelCounts["recent"] != 1 {
		t.Fatalf("state after toggling: %v", state.Widgets)
	}
	reloaded, _, _ := newFenceTestService(t, view)
	reloaded.panels = parseDesktopPanels((*saved)[settingDesktopPanels])
	reloaded.panels.registry = testDesktopRegistry(t)
	if w := reloaded.state().Widgets; len(w) != 1 || w[0] != state.Widgets[0] {
		t.Fatalf("position changed after reload: %v", w)
	}
	if err := service.updatePanel("recent", "reset", true); err != nil {
		t.Fatal(err)
	}
	if service.state().Panels.Tiles["recent"].Placed {
		t.Fatal("reset did not clear manual placement")
	}
	if err := service.updatePanel("wrong", "visible", true); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := service.changePanelSource("relative"); err == nil {
		t.Fatal("relative source accepted")
	}
	if err := service.changePanelSource(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if len(view.moves) != 0 {
		t.Fatalf("moved icons: %v", view.moves)
	}
}

func TestPanelFileRefreshOnlyOnChanges(t *testing.T) {
	view, _ := sampleDesktop(t)
	s, shown, _ := newFenceTestService(t, view)
	root := t.TempDir()
	if err := s.changePanelSource(root); err != nil {
		t.Fatal(err)
	}
	if err := s.updatePanel("documents", "visible", true); err != nil {
		t.Fatal(err)
	}
	n := len(*shown)
	if err := s.refresh(); err != nil || len(*shown) != n {
		t.Fatal("unnecessary frame", err)
	}
	path := filepath.Join(root, "Notes.txt")
	if err := os.WriteFile(path, []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.refresh(); err != nil || len(*shown) != n+1 {
		t.Fatal("file not detected", err)
	}
	if got := (*shown)[n].items["documents"]; len(got) != 1 || got[0].Name != "Notes.txt" {
		t.Fatalf("content: %v", got)
	}
	if err := os.Rename(path, filepath.Join(root, "Notes.tmp")); err != nil {
		t.Fatal(err)
	}
	if err := s.refresh(); err != nil || len(*shown) != n+2 || len((*shown)[n+1].items["documents"]) != 0 {
		t.Fatal("stale file", err)
	}
	if len(view.moves) > 0 {
		t.Fatal("a smart panel moved desktop icons")
	}
}

func TestPanelIconDecodeAndComposition(t *testing.T) {
	data := mustPNGDataURL(t, solidRGBA(32, 32, color.RGBA{R: 211, G: 21, B: 22, A: 255}))
	img := decodeTileIcon(data, 20)
	if img == nil || img.Rect.Dx() != 20 || decodeTileIcon("invalid", 20) != nil {
		t.Fatal("PNG decode")
	}
	c, err := newFenceCanvas(32, 32)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	tile := desktopTile{canvas: c, icons: &tileIconBatch{}}
	tile.icons.images[0] = img
	tile.icons.ready.Store(true)
	if !tile.paintIcon(0, 1, 1) || tile.paintIcon(1, 1, 1) || tile.paintIcon(0, 30, 30) {
		t.Fatal("icon clipping")
	}
	i := (10*32 + 10) * 4
	if c.bits[i] != 22 || c.bits[i+1] != 21 || c.bits[i+2] != 211 {
		t.Fatal("red and blue swapped")
	}
}

func TestPanelRenderScaledAndDark(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	layer := &fenceLayerService{}
	defer layer.teardown()
	for _, tc := range []struct {
		name  string
		scale float64
		dark  bool
		kind  string
	}{
		{"panel-light", 1, false, "documents"}, {"panel-dark", 1.5, true, "recent"}, {"panel-small", .8, false, "images"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h := scaled(290, tc.scale), scaled(244, tc.scale)
			c, err := newFenceCanvas(w, h)
			if err != nil {
				t.Fatal(err)
			}
			defer c.close()
			c.clear()
			content := []panelItem{{Name: "项目资料与工作总结 - 周五会议最终稿修订版.docx"}, {Name: "产品时间表.xlsx"}, {Name: "2026-12-30.pdf"}, {Name: "技术备忘录.md"}, {Name: "Workshop.txt"}, {Name: "合同.pdf"}}
			if tc.kind == "recent" {
				content = []panelItem{{Name: "Visual Studio Code", ShortcutID: 1}, {Name: "Google Chrome", ShortcutID: 2}, {Name: "记事本", ShortcutID: 3}}
			}
			if tc.kind == "images" {
				content = []panelItem{{Name: "Cover.png"}, {Name: "DSC2201.jpg"}}
			}
			widget := FenceWidget{Kind: tc.kind, Title: tileTitle(tc.kind), W: w, H: h}
			tile := desktopTile{widget: widget, layer: layer, canvas: c, request: fenceLayerRequest{items: map[string][]panelItem{tc.kind: content}, dark: tc.dark, scale: tc.scale}}
			views := []FenceWidget{widget}
			compactPanelTiles(views, tile.request.items, DesktopPanelSettings{}, FenceGrid{Width: 1920, Height: 1080})
			tile.widget = views[0]
			tile.widget.Y = 0
			h = tile.widget.H
			p := widgetSurface{c, tile.widget, widgetPaletteFor(tc.dark), layer, tc.scale}
			p.drawBacking()
			tile.drawPanel(p)
			procGdiFlush.Call()
			colored := 0
			for i := 0; i < len(c.bits); i += 4 {
				if c.bits[i] != 255 || c.bits[i+1] != 0 || c.bits[i+2] != 255 {
					colored++
				}
			}
			if colored < w*h*95/100 {
				t.Fatal("empty panel")
			}
			if dir := os.Getenv("GGDESK_PANEL_SCREENSHOTS"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.name+".png"), canvasCrop(c, 0, 0, w, h, 1), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestPanelHotkeyActionsAndConflictRollback(t *testing.T) {
	events := make(chan string, 5)
	s := &hotkeyService{onTrigger: func() { events <- "toggle" }, onHide: func() { events <- "hide" }, onSearch: func() { events <- "search" }}
	s.start(nil, "")
	t.Cleanup(s.stop)
	keys := claimHotkeyCombos(t, s, 45, 46, 47, 48)
	if f, err := s.apply(hotkeyState{Shortcuts: map[int64]string{}}); err != nil || f.failed() {
		t.Fatal(err, f)
	}
	app := &App{hotkey: s}
	stored := settingsWith(map[string]string{"hotkey_enabled": "false", "hotkey": keys[0], "hotkey_hide": keys[1], "hotkey_search": keys[2]})
	next := maps.Clone(stored)
	next["hotkey_enabled"] = "true"
	if err := app.applyHotkeySetting(next, stored); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	tid := s.threadID
	s.mu.Unlock()
	for i, want := range []string{"toggle", "hide", "search"} {
		procPostThreadMessageW.Call(uintptr(tid), wmHotkey, uintptr(hotkeyID-i), 0)
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("action: got %s, expected %s", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("panel key timeout")
		}
	}
	if _, err := s.pause(true); err != nil {
		t.Fatal(err)
	}
	other := startHotkeyService(t, nil)
	if err := other.set(keys[3]); err != nil {
		t.Fatal(err)
	}
	fail := maps.Clone(next)
	fail["hotkey_search"] = keys[3]
	if err := app.applyHotkeySetting(fail, next); err == nil || !maps.Equal(next, fail) {
		t.Fatal("recorder failed to roll back")
	}
	if f, err := s.pause(false); err != nil || f.failed() {
		t.Fatal(f, err)
	}
	fail["hotkey_hide"] = keys[3]
	if err := app.applyHotkeySetting(fail, next); err == nil || !maps.Equal(next, fail) {
		t.Fatal("active keys failed to roll back")
	}
	s.mu.Lock()
	panel := s.panel
	s.mu.Unlock()
	if panel != desiredPanelKeys(next).panel() {
		t.Fatalf("registered keys: %v", panel)
	}
}

// 真正的子窗口和窗口过程；父窗口隐藏，不向资源管理器或用户桌面发送输入。
func TestDesktopTileWindowDragLockClickAndPaging(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent, err := createFenceLayerWindow()
	if err != nil {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(parent)
	layer := &fenceLayerService{}
	defer layer.teardown()
	moved := make(chan pointValue, 4)
	opened := make(chan panelItem, 4)
	req := fenceLayerRequest{
		grid:  FenceGrid{Width: 1200, Height: 900, SpacingX: 76, SpacingY: 84},
		scale: 1, now: time.Now(),
		widgets: []FenceWidget{{Kind: "recent", Title: "最近使用", W: 290, H: 244, X: 20, Y: 30}, {Kind: "clock", W: 290, H: 154, X: 340, Y: 20}},
		items:   map[string][]panelItem{"recent": {{Name: "First"}, {Name: "Two"}, {Name: "3"}, {Name: "4"}, {Name: "5"}, {Name: "Six"}}},
		move:    func(_ string, x, y int) { moved <- pointValue{int32(x), int32(y)} },
		open:    func(item panelItem) { opened <- item },
	}
	if err := layer.syncTiles(parent, req); err != nil {
		t.Fatal(err)
	}
	send := user32.NewProc("SendMessageW")
	target := layer.tiles["recent"]
	if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(target.hwnd); enabled == 0 {
		t.Fatal("tile cannot receive pointer input")
	}
	msg := func(id, x, y int) {
		send.Call(target.hwnd, uintptr(id), 1, uintptr(uint16(x))|uintptr(uint16(y))<<16)
	}
	move := func(x, y int) {
		t.Helper()
		msg(tileDown, 32, 60)
		msg(tileMotion, 32+x, 60+y)
		msg(tileUp, 32, 60)
		select {
		case <-opened:
			t.Fatal("drag accidentally opened an entry")
		case p := <-moved:
			if int(p.X) != target.widget.X || int(p.Y) != target.widget.Y {
				t.Fatalf("wrong position: %v", p)
			}
		case <-time.After(time.Second):
			t.Fatal("no position callback")
		}
	}
	move(160, 140)
	if target.widget.X != 180 || target.widget.Y != 170 {
		t.Fatalf("no drag: %+v", target.widget)
	}
	var rect rectValue
	procGetWindowRect.Call(target.hwnd, uintptr(unsafe.Pointer(&rect)))
	var overlay rectValue
	procGetWindowRect.Call(target.overlay, uintptr(unsafe.Pointer(&overlay)))
	if rect != overlay {
		t.Fatalf("overlay separated from tile: %v / %v", rect, overlay)
	}
	if rect.left != 180 || rect.top != 170 {
		t.Fatalf("actual native position: %+v", rect)
	}
	move(3000, 3000)
	if target.widget.X != 910 || target.widget.Y != 656 {
		t.Fatalf("unclamped: %+v", target.widget)
	}
	req.widgets[0].Locked = true
	if err := layer.syncTiles(parent, req); err != nil {
		t.Fatal(err)
	}
	msg(tileDown, 10, 12)
	msg(tileMotion, 60, 84)
	msg(tileUp, 60, 84)
	if target.widget.X != 20 || target.widget.Y != 30 || target.drag {
		t.Fatal("locked tile moved")
	}
	for _, name := range []string{"First", "Six"} {
		msg(tileDown, 36, 60)
		msg(tileUp, 36, 60)
		select {
		case got := <-opened:
			if got.Name != name {
				t.Fatal(got.Name, name)
			}
		case <-moved:
			t.Fatal("unexpected drag")
		case <-time.After(time.Second):
			t.Fatal("click did not open")
		}
		msg(tileDown, 264, 20)
		msg(tileUp, 264, 20)
	}
	msg(tileDown, 36, 60)
	req.items = map[string][]panelItem{"recent": {{Name: "New"}}}
	if err := layer.syncTiles(parent, req); err != nil {
		t.Fatal(err)
	}
	msg(tileUp, 36, 60)
	select {
	case item := <-opened:
		if item.Name != "First" || target.request.items["recent"][0].Name != "New" {
			t.Fatal("content changed during click or did not refresh after it")
		}
	case <-time.After(time.Second):
		t.Fatal("click lost during refresh")
	}
	target = layer.tiles["clock"]
	move(-40, 54)
	if target.widget.X != 300 || target.widget.Y != 74 {
		t.Fatal("clock not draggable")
	}
	closed, closedOverlay := target.hwnd, target.overlay
	if err := layer.syncTiles(parent, fenceLayerRequest{}); err != nil {
		t.Fatal(err)
	}
	if isWindowAlive(closed) || isWindowAlive(closedOverlay) || len(layer.tiles) != 0 {
		t.Fatal("window still alive after hide")
	}
}
