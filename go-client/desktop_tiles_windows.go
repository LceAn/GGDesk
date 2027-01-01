//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procTileCapture    = user32.NewProc("SetCapture")
	procTileRelease    = user32.NewProc("ReleaseCapture")
	procTileLoadCursor = user32.NewProc("LoadCursorW")
	procTileSetCursor  = user32.NewProc("SetCursor")
	tileWindows        sync.Map
	tileClassOnce      sync.Once
	tileClassOK        bool
)

const (
	tileDown           = 0x0201
	tileUp             = 0x0202
	tileMotion         = 0x0200
	tileWheel          = 0x020A
	tileCaptureChanged = 0x0215
	tileCancel         = 0x001F
	tileCursor         = 0x0020
	tileMouseActivate  = 0x0021
	tileErase          = 0x0014
	tileIconsReady     = 0x8000 + 44
)

// 每个图块的底层窗口处理输入，透明上层只绘制文字和图标。窗口之间没有输入层，
// 也不在桌面外监听鼠标。窗口、画布和拖拽状态只在图层的 OS 线程上访问。
type desktopTile struct {
	hwnd, overlay                uintptr
	backing                      *fenceCanvas
	layer                        *fenceLayerService
	canvas                       *fenceCanvas
	widget                       FenceWidget
	request                      fenceLayerRequest
	deferred                     *fenceLayerRequest
	icons                        *tileIconBatch
	offset                       int
	down, drag                   bool
	startX, startY, grabX, grabY int
}

func (s *fenceLayerService) closeTiles() {
	for kind, t := range s.tiles {
		t.destroy()
		delete(s.tiles, kind)
	}
}

func (t *desktopTile) destroy() {
	if t.icons != nil {
		t.icons.cancelled.Store(true)
	}
	tileWindows.Delete(t.overlay)
	if isWindowAlive(t.overlay) {
		procDestroyWindow.Call(t.overlay)
	}
	t.overlay = 0
	if t.backing != nil {
		t.backing.close()
		t.backing = nil
	}
	tileWindows.Delete(t.hwnd)
	if isWindowAlive(t.hwnd) {
		procDestroyWindow.Call(t.hwnd)
	}
	if t.canvas != nil {
		t.canvas.close()
		t.canvas = nil
	}
	t.hwnd = 0
}

func (s *fenceLayerService) syncTiles(parent uintptr, request fenceLayerRequest) error {
	if s.tiles == nil {
		s.tiles = map[string]*desktopTile{}
	}
	keep := map[string]bool{}
	for _, w := range request.widgets {
		keep[w.Kind] = true
	}
	for kind, t := range s.tiles {
		host, _, _ := procGetParent.Call(t.hwnd)
		if !keep[kind] || host != parent || !isWindowAlive(t.hwnd) || !isWindowAlive(t.overlay) {
			t.destroy()
			delete(s.tiles, kind)
		}
	}
	for _, w := range request.widgets {
		t := s.tiles[w.Kind]
		if t == nil {
			t = &desktopTile{layer: s}
			if err := t.create(parent); err != nil {
				return err
			}
			s.tiles[w.Kind] = t
		}
		if t.down {
			if !w.Locked || t.widget.Locked {
				// 不在按下和松开之间换掉指针下的项目或位置。
				t.deferred = &request
				continue
			}
			t.deferred = nil
			t.cancelDrag()
		}
		if err := t.apply(w, request); err != nil {
			return err
		}
	}
	return nil
}

func (t *desktopTile) apply(w FenceWidget, request fenceLayerRequest) error {
	t.request = request
	t.widget = w
	if err := t.redraw(); err != nil {
		return err
	}
	for _, pane := range []uintptr{t.hwnd, t.overlay} {
		if ret, _, err := procSetWindowPos.Call(pane, 0, uintptr(w.X), uintptr(w.Y), uintptr(w.W), uintptr(w.H), fenceSwpNoActivate|fenceSwpFrame); ret == 0 {
			return fmt.Errorf("摆放%s失败：%w", w.Title, err)
		}
		procShowWindow.Call(pane, fenceSwShowNA)
	}
	return nil
}

func (t *desktopTile) flushDeferred(moved bool) {
	if t.deferred == nil {
		return
	}
	req := t.deferred
	t.deferred = nil
	for _, w := range req.widgets {
		if w.Kind != t.widget.Kind {
			continue
		}
		if moved {
			w.X, w.Y = t.widget.X, t.widget.Y
		}
		if err := t.apply(w, *req); err != nil {
			t.layer.markStale()
		}
		break
	}
}

func (t *desktopTile) create(parent uintptr) error {
	name, _ := syscall.UTF16PtrFromString("GGDeskDesktopTile")
	instance, _, _ := procGetModuleHandleW.Call(0)
	tileClassOnce.Do(func() {
		class := wndClassW{windowProc: tileProc, instance: instance, className: name}
		atom, _, _ := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class)))
		tileClassOK = atom != 0
	})
	if !tileClassOK {
		return errors.New("注册桌面组件窗口失败")
	}
	for _, pane := range []*uintptr{&t.hwnd, &t.overlay} {
		style := uintptr(fenceExLayered | fenceExNoActivate | fenceExToolWindow)
		if pane == &t.overlay {
			style |= 0x20
		} // WS_EX_TRANSPARENT
		window, _, err := procCreateWindowExW.Call(style, uintptr(unsafe.Pointer(name)), 0, fenceWsPopup, 0, 0, 0, 0, 0, 0, instance, 0)
		if window == 0 {
			t.destroy()
			return fmt.Errorf("创建桌面组件失败：%w", err)
		}
		*pane = window
		if err := setParentIntoDesktop(window, parent); err != nil {
			t.destroy()
			return err
		}
		procSetWindowLongPtrW.Call(window, gwlStyle, fenceWsChild|fenceWsClipBoth)
		if ok, _, e := procSetLayeredWindowAttribs.Call(window, fenceKeyColor, 255, fenceLwaColorKey|fenceLwaAlpha); ok == 0 {
			t.destroy()
			return fmt.Errorf("设置组件透明度失败：%w", e)
		}
		tileWindows.Store(window, t)
	}
	return nil
}

func (t *desktopTile) redraw() error {
	w := t.widget
	if t.canvas == nil || t.canvas.width != w.W || t.canvas.height != w.H {
		face, err := newFenceCanvas(w.W, w.H)
		if err != nil {
			return err
		}
		back, err := newFenceCanvas(w.W, w.H)
		if err != nil {
			face.close()
			return err
		}
		if t.canvas != nil {
			t.canvas.close()
			t.backing.close()
		}
		t.canvas, t.backing = face, back
	}
	c := t.canvas
	back := t.backing
	w.X, w.Y = 0, 0
	req := t.request
	if req.scale <= 0 {
		req.scale = 1
	}
	if w.scalePercent != 0 {
		req.scale *= float64(w.scalePercent) / 100
	}
	finish := finishFor(w.Style, req.dark)
	back.clear()
	p := widgetSurface{back, w, finish.palette, t.layer, req.scale}
	if w.Style == "glass" {
		p.drawGlass(t.layer.glass.paper, t.widget.X, t.widget.Y)
	} else {
		p.drawBacking()
	}
	copy(c.bits, back.bits)
	p.fenceCanvas = c
	if w.isWidget() {
		if w.Kind == "bluetooth" && req.bluetooth != nil && t.offset >= len(req.bluetooth.Devices) {
			t.offset = 0
		}
		p.drawWidget(req, t.offset)
	} else {
		t.drawPanel(p)
	}
	if !w.Locked {
		grip := min(p.px(13), w.W/12)
		for i := -1; i <= 1; i++ {
			c.disc(w.W/2+i*grip/2, w.H-p.px(6), p.px(1), p.body.mix(p.muted, .54))
		}
	}
	procGdiFlush.Call()
	keyTileContent(c, back)
	if ok, _, err := procSetLayeredWindowAttribs.Call(t.hwnd, fenceKeyColor, finish.opacity, fenceLwaColorKey|fenceLwaAlpha); ok == 0 {
		return err
	}
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procInvalidateRect.Call(t.overlay, 0, 0)
	return nil
}

func (t *desktopTile) geometry() (top, row int) {
	w := t.widget
	if w.header > 0 && w.line > 0 {
		return w.header, w.line
	}
	top = w.H / 5
	return top, max(1, (w.H-top-w.H/16)/tileRows)
}

func (t *desktopTile) drawPanel(p widgetSurface) {
	w := p.FenceWidget
	list := t.request.items[w.Kind]
	t.offset = min(t.offset, max(0, (len(list)-1)/tileRows*tileRows))
	top, row := t.geometry()
	pad := min(p.px(16), w.W/12)
	p.label(w.Title, pad, 0, w.W/2, top, min(p.px(15), top/2), 600, p.text, 0)
	if len(list) > tileRows {
		counter := fmt.Sprintf("%d / %d", t.offset/tileRows+1, (len(list)+tileRows-1)/tileRows)
		left, right := w.W*2/3, w.W-w.W/10
		arrow := min(p.px(4), top/8)
		y := top / 2
		for _, side := range []struct{ x, dir int }{{left, -1}, {right, 1}} {
			p.disc(side.x, y, arrow*3, p.face)
			tip, tail := float64(side.x+side.dir*arrow/2), float64(side.x-side.dir*arrow/2)
			for _, d := range []int{-1, 1} {
				p.stroke(tip, float64(y), tail, float64(y+d*arrow), max(.85, p.scale), p.accent)
			}
		}
		p.label(counter, left+arrow*3, 0, right-left-arrow*6, top, min(p.px(12), top/2), 500, p.muted, 1)
	} else {
		p.label(fmt.Sprint(len(list)), w.W/2, 0, w.W/2-pad, top, min(p.px(13), top/2), 500, p.muted, 2)
	}
	if len(list) == 0 {
		label := t.request.issues[w.Kind]
		if label == "" {
			label = "暂无" + w.Title
			if w.Kind == "recent" || w.Kind == "pinned" {
				label = "暂无" + w.Title + "的快捷方式"
			}
		}
		p.label(label, pad, top, w.W-2*pad, w.H-top*2, p.px(13), 400, p.muted, 1)
	}
	page := list[t.offset:min(t.offset+tileRows, len(list))]
	size := min(p.px(26), row*3/4)
	if w.template() != "tasks" && w.template() != "notes" {
		t.requestIcons(page, size)
	}
	for index, item := range page {
		y := top + row*index
		x := pad + size + pad*2/3
		p.label(item.Name, x, y, w.W-x-pad, row, min(p.px(13), row/2), 400, p.text, 0)
		if item.NotesID != "" {
			cx, cy, radius := pad+size/2, y+row/2, max(2, size/3)
			if item.SourceType == "tasks" {
				p.disc(cx, cy, radius, p.accent)
				p.disc(cx, cy, max(1, radius-p.px(2)), p.face)
			} else {
				p.panel(cx-radius, cy-radius, radius*2, radius*2, radius/3, 0, p.accent.mix(p.face, .4), p.accent, p.accent)
				for _, dy := range []int{-radius / 4, radius / 4} {
					p.stroke(float64(cx-radius/2), float64(cy+dy), float64(cx+radius/2), float64(cy+dy), max(.85, p.scale), p.face)
				}
			}
			continue
		}
		if t.paintIcon(index, pad, y+(row-size)/2) {
			continue
		}
		tag := strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Name), "."))
		if item.ShortcutID > 0 || tag == "" || w.Kind == "folders" {
			if name := []rune(item.Name); len(name) > 0 {
				tag = strings.ToUpper(string(name[0]))
			}
		}
		suffix := tag
		if len([]rune(tag)) > 3 {
			tag = string([]rune(tag)[:3])
		}
		color := fenceColor{37, 105, 215}
		switch w.Kind {
		case "images", "pinned":
			color = fenceColor{20, 144, 105}
		case "archives", "folders":
			color = fenceColor{189, 113, 22}
		case "media":
			color = fenceColor{179, 70, 123}
		case "documents":
			switch suffix {
			case "PDF":
				color = fenceColor{200, 53, 71}
			case "XLS", "XLSX", "CSV", "ODS":
				color = fenceColor{15, 132, 85}
			case "PPT", "PPTX", "ODP":
				color = fenceColor{191, 78, 35}
			case "TXT", "MD":
				color = fenceColor{85, 99, 117}
			}
		}
		white := fenceColor{255, 255, 255}
		p.panel(pad, y+(row-size)/2, size, size, min(size/3, p.px(7)), 0, color.mix(white, .22), color, color)
		tagSize := size / 2
		if len([]rune(tag)) > 1 {
			tagSize = size * 2 / 5
		}
		p.label(tag, pad, y, size, row, tagSize, 600, white, 1)
	}
}

// 命中测试与绘制共用行高。返回正数是行号（从 1 起），负数是前后翻页。
func (t *desktopTile) hit(x, y int) int {
	w := t.widget
	if x < 0 || x >= w.W || y < 0 || y >= w.H {
		return 0
	}
	top, row := t.geometry()
	n := len(t.request.items[w.Kind])
	if y < top {
		if n > tileRows {
			if absInt(x-w.W*2/3) < w.W/14 {
				return -1
			}
			if absInt(x-(w.W-w.W/10)) < w.W/14 {
				return -2
			}
		}
		return 0
	}
	i := (y - top) / row
	if i >= tileRows || t.offset+i >= n {
		return 0
	}
	return t.offset + i + 1
}

func (t *desktopTile) page(delta int) {
	n, size := len(t.request.items[t.widget.Kind]), tileRows
	if t.widget.Kind == "bluetooth" && t.request.bluetooth != nil {
		n, size = len(t.request.bluetooth.Devices), bluetoothPageSize
	}
	if t.down || n <= size {
		return
	}
	pages := (n + size - 1) / size
	t.offset = ((t.offset/size + delta + pages) % pages) * size
	_ = t.redraw()
}

func (t *desktopTile) reposition(x, y int) {
	w := &t.widget
	g := t.request.grid
	x, y = clampPanelPoint(x, y, g.Width, g.Height, w.W, w.H)
	if x == w.X && y == w.Y {
		return
	}
	if ok, _, _ := procSetWindowPos.Call(t.hwnd, 0, uintptr(x), uintptr(y), 0, 0, fenceSwpNoSize|fenceSwpNoActivate); ok != 0 {
		procSetWindowPos.Call(t.overlay, 0, uintptr(x), uintptr(y), 0, 0, fenceSwpNoSize|fenceSwpNoActivate)
		w.X, w.Y = x, y
	}
}

func (t *desktopTile) cancelDrag() {
	if !t.down {
		return
	}
	t.down, t.drag = false, false
	t.reposition(t.startX, t.startY)
	procTileRelease.Call()
	if t.deferred == nil && t.widget.Style == "glass" {
		_ = t.redraw()
	}
	t.flushDeferred(false)
}

func (t *desktopTile) mouse(message uint32, x, y int) {
	switch message {
	case tileDown:
		t.down, t.drag = true, false
		t.startX, t.startY, t.grabX, t.grabY = t.widget.X, t.widget.Y, x, y
		procTileCapture.Call(t.hwnd)
	case tileMotion:
		if !t.down || t.widget.Locked {
			return
		}
		dx, dy := x-t.grabX, y-t.grabY
		threshold := max(4, int(math.Round(4*t.request.scale)))
		if !t.drag && absInt(dx) < threshold && absInt(dy) < threshold {
			return
		}
		t.drag = true
		t.reposition(t.widget.X+dx, t.widget.Y+dy)
	case tileUp:
		if !t.down {
			return
		}
		moved := t.drag
		t.down, t.drag = false, false
		procTileRelease.Call()
		defer t.flushDeferred(moved)
		if moved {
			if t.deferred == nil && t.widget.Style == "glass" {
				_ = t.redraw()
			}
			if t.request.move != nil {
				go t.request.move(t.widget.Kind, t.widget.X, t.widget.Y)
			}
			return
		}
		hit := t.hit(x, y)
		if hit != t.hit(t.grabX, t.grabY) {
			return
		}
		switch hit {
		case 0:
			return
		case -1:
			t.page(-1)
		case -2:
			t.page(1)
		default:
			if t.request.open != nil {
				go t.request.open(t.request.items[t.widget.Kind][hit-1])
			}
		}
	}
}

var tileProc = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if value, ok := tileWindows.Load(hwnd); ok {
		t := value.(*desktopTile)
		switch message {
		case tileIconsReady:
			if t.canvas != nil {
				_ = t.redraw()
			}
			return 0
		case wmFencePaint:
			var paint fencePaintStruct
			dc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
			c := t.canvas
			if hwnd == t.hwnd {
				c = t.backing
			}
			if dc != 0 && c != nil {
				procBitBlt.Call(dc, 0, 0, uintptr(c.width), uintptr(c.height), c.dc, 0, 0, fenceSrcCopy)
			}
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
			return 0
		case tileErase:
			return 1
		case tileMouseActivate:
			return 3 // MA_NOACTIVATE
		case tileDown, tileUp, tileMotion:
			if message == tileMotion && t.down && wParam&1 == 0 {
				t.cancelDrag()
			} else {
				t.mouse(message, int(int16(lParam)), int(int16(lParam>>16)))
			}
			return 0
		case tileCancel, tileCaptureChanged:
			t.cancelDrag()
			return 0
		case tileWheel:
			if int16(wParam>>16) > 0 {
				t.page(-1)
			} else {
				t.page(1)
			}
			return 0
		case tileCursor:
			id := uintptr(32512)
			if !t.widget.Locked {
				id = 32646
			}
			var pt pointValue
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			var rect rectValue
			procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
			if t.hit(int(pt.X-rect.left), int(pt.Y-rect.top)) != 0 && !t.drag {
				id = 32649
			}
			cursor, _, _ := procTileLoadCursor.Call(0, id)
			procTileSetCursor.Call(cursor)
			return 1
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
})
