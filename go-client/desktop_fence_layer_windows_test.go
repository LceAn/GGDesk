//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const (
	gwHwndPrev = 3
	// 截屏时取样点每一步的像素数。
	uncoveredStep = 6
)

var (
	procTestGetTopWindow     = user32.NewProc("GetTopWindow")
	procTestWindowFromPoint  = user32.NewProc("WindowFromPoint")
	procTestBitBlt           = gdi32.NewProc("BitBlt")
	procTestPrintWindow      = user32.NewProc("PrintWindow")
	procTestGetWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
)

// LVITEMW 的大小在 desktop_icons_windows_test.go 里对过；这里对 PAINTSTRUCT：它要原样交给系统。
func TestFencePaintStructMatchesTheSystemLayout(t *testing.T) {
	if size := unsafe.Sizeof(fencePaintStruct{}); size != 72 {
		t.Errorf("PAINTSTRUCT 的大小是 %d，系统的是 72", size)
	}
	if offset := unsafe.Offsetof(fencePaintStruct{}.paintRect); offset != 16 {
		t.Errorf("rcPaint 的偏移是 %d，系统的是 16", offset)
	}
}

// 画布：格子、标题栏、标题文字都画在该画的地方，格子外面是色键。不需要桌面。
func TestFenceCanvasRendersBoxes(t *testing.T) {
	canvas, err := newFenceCanvas(260, 160)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.close()
	layer := &fenceLayerService{}
	if err := layer.ensureFont(1); err != nil {
		t.Fatal(err)
	}
	defer func() {
		procDeleteObject.Call(layer.font)
		layer.font = 0
	}()
	box := FenceBox{Kind: "shortcut", Title: "快捷方式", X: 20, Y: 12, W: 200, H: 130, Count: 12}
	if err := canvas.render([]FenceBox{box}, false, layer.font, 1); err != nil {
		t.Fatal(err)
	}
	palette := fencePaletteFor(false)
	is := func(x, y int, color fenceColor) bool {
		i := (y*canvas.width + x) * 4
		return canvas.bits[i] == color.b && canvas.bits[i+1] == color.g && canvas.bits[i+2] == color.r
	}
	key := fenceColor{r: 0xFF, g: 0x00, b: 0xFF}
	if !is(150, 12+fenceHeaderPX/2, palette.header) {
		t.Errorf("标题栏中间应当是标题栏的颜色")
	}
	if !is(150, 100, palette.body) {
		t.Errorf("格子身体中间应当是身体的颜色")
	}
	if !is(20, 80, palette.border) || !is(20+200-1, 80, palette.border) {
		t.Errorf("格子左右两边应当各有一像素的边框")
	}
	for _, point := range [][2]int{{5, 5}, {250, 150}, {20, 12}, {21, 12}, {20, 13}} {
		if !is(point[0], point[1], key) {
			t.Errorf("坐标 (%d,%d) 在格子外面（圆角之外），应当是色键", point[0], point[1])
		}
	}
	// 标题文字：标题栏里靠左的一段里应当有不是标题栏颜色的像素。
	text := 0
	for x := 20 + fenceInsetPX; x < 20+fenceInsetPX+120; x++ {
		for y := box.Y + 2; y < box.Y+fenceHeaderPX-2; y++ {
			if !is(x, y, palette.header) {
				text += 1
			}
		}
	}
	if text < 40 {
		t.Errorf("标题栏里没有看到标题文字（非底色的像素只有 %d 个）", text)
	}
	if dir := os.Getenv("GGDESK_FENCE_DIR"); dir != "" {
		both := []bool{false, true}
		for _, dark := range both {
			if err := canvas.render([]FenceBox{box}, dark, layer.font, 1); err != nil {
				t.Fatal(err)
			}
			name := "fence-sample-light.png"
			if dark {
				name = "fence-sample-dark.png"
			}
			if err := os.WriteFile(filepath.Join(dir, name), canvasCrop(canvas, 0, 0, canvas.width, canvas.height, 3), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// 图层窗口能不能作为子窗口挂进桌面的壁纸层、排在最前面。全程不显示窗口，桌面上看不到任何变化。
//
//	GGDESK_DESKTOP_LIVE=1 go test -count=1 -run TestFenceLayerAttachHidden -v .
func TestFenceLayerAttachHidden(t *testing.T) {
	if os.Getenv("GGDESK_DESKTOP_LIVE") != "1" {
		t.Skip("设 GGDESK_DESKTOP_LIVE=1 才碰真实的桌面窗口")
	}
	// 窗口的创建和销毁必须在同一条线程上。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	layer := &fenceLayerService{}
	if err := layer.attach(); err != nil {
		t.Fatal(err)
	}
	defer layer.teardown()
	if layer.window == 0 {
		t.Fatal("图层窗口没有建出来")
	}
	// SetParent 不给窗口加 WS_CHILD，这里 attach 自己把它改成了子窗口；两种查法都应当指到壁纸层。
	parent, _, _ := procGetAncestor.Call(layer.window, gaParent)
	ownerSide, _, _ := procGetParent.Call(layer.window)
	top, _, _ := procGetWindow.Call(layer.window, gwHwndPrev)
	visible, _, _ := procIsWindowVisible.Call(layer.window)
	t.Logf("桌面结构：图标视图的上级 0x%X（%s）| 壁纸层 0x%X（%s）| 图层 0x%X", layer.defView, windowClass(layer.defView), layer.host, windowClass(layer.host), layer.window)
	t.Logf("图层的上级 = 壁纸层: %v | 同一层的兄弟里没有窗口排在它前面: %v | 是子窗口: %v | 可见: %v",
		parent == layer.host, top == 0, windowStyleLong(layer.window)&fenceWsChild != 0, visible != 0)
	if parent != layer.host || ownerSide != layer.host {
		t.Errorf("图层没有作为子窗口挂进壁纸层")
	}
	if top != 0 {
		t.Errorf("壁纸层里还有一扇窗口排在图层前面：0x%X（%s）", top, windowClass(top))
	}
	if windowStyleLong(layer.window)&fenceWsChild == 0 {
		t.Errorf("图层不是子窗口")
	}
	if findWallpaperHost() != layer.host {
		t.Errorf("挂进去的不是图标视图后面的第一扇 WorkerW")
	}
	if visible != 0 {
		t.Errorf("图层不该是可见的")
	}
	layer.teardown()
	if isWindowAlive(layer.window) {
		t.Errorf("图层窗口没有销毁")
	}
}

// 真机实测：走正式的路径（图层线程 + show），在桌面上露在外面的那一小块里画一个格子，截下那一块，
// 确认标题栏的颜色按透明度混着壁纸出现在屏幕上，然后收掉。
// 桌面上会闪现一个小格子，所以只在用户空闲时跑；而且只截「确认是桌面露在外面」的那一块。
//
//	GGDESK_DESKTOP_VISIBLE=1 go test -count=1 -run TestFenceLayerVisible -v .
func TestFenceLayerVisible(t *testing.T) {
	if os.Getenv("GGDESK_DESKTOP_VISIBLE") != "1" {
		t.Skip("设 GGDESK_DESKTOP_VISIBLE=1 才在真实的桌面上显示图层")
	}
	if idle := userIdleTime(); idle < 2*time.Minute {
		t.Skipf("用户 %.0f 秒前还在操作，不在桌面上显示东西", idle.Seconds())
	}
	free := uncoveredDesktopRect(30, 70, 260, 150)
	left, top, right, bottom := free.left, free.top, free.right, free.bottom
	if right-left < 120 || bottom-top < 70 {
		t.Skipf("桌面左上角被别的窗口挡着，露出来的地方太小：(%d,%d)-(%d,%d)", left, top, right, bottom)
	}
	// 先留一张「没有格子」的底，用来取壁纸的颜色和比对。
	before, err := newFenceCanvas(right-left, bottom-top)
	if err != nil {
		t.Fatal(err)
	}
	defer before.close()
	if captureScreen(before, left, top) == 0 {
		t.Fatal("截不到屏幕")
	}

	layer := &fenceLayerService{}
	layer.start()
	defer layer.stop()
	box := FenceBox{Kind: "folder", Title: "文件夹", X: left + 14, Y: top + 14, W: right - left - 28, H: bottom - top - 28, Count: 3}
	if err := layer.show(fenceLayerRequest{boxes: []FenceBox{box}, scale: 1}); err != nil {
		t.Fatal(err)
	}
	// 等一帧画面合成上去，再多等一会儿留出余量。
	time.Sleep(500 * time.Millisecond)
	shot, err := newFenceCanvas(right-left, bottom-top)
	if err != nil {
		_ = layer.show(fenceLayerRequest{})
		t.Fatal(err)
	}
	captured := captureScreen(shot, left, top)
	if err := layer.show(fenceLayerRequest{}); err != nil {
		t.Fatal(err)
	}
	if captured == 0 {
		t.Fatal("截不到屏幕")
	}

	header := fencePaletteFor(false).header
	hx, hy := box.X+box.W/2-left, box.Y+13-top
	at := func(c *fenceCanvas, x, y int) (int, int, int) {
		i := (y*c.width + x) * 4
		return int(c.bits[i+2]), int(c.bits[i+1]), int(c.bits[i+0])
	}
	wallR, wallG, wallB := at(before, hx, hy)
	gotR, gotG, gotB := at(shot, hx, hy)
	factor := float64(fenceLayerAlpha) / 255
	want := func(a, b int) int { return int(float64(a)*factor + float64(b)*(1-factor) + 0.5) }
	wantR, wantG, wantB := want(int(header.r), wallR), want(int(header.g), wallG), want(int(header.b), wallB)
	t.Logf("露出来的那一块 (%d,%d)-(%d,%d)；那里原来是 RGB(%d,%d,%d)（壁纸），画上格子后标题栏中心是 RGB(%d,%d,%d)，按透明度算应为 RGB(%d,%d,%d)",
		left, top, right, bottom, wallR, wallG, wallB, gotR, gotG, gotB, wantR, wantG, wantB)
	if dir := os.Getenv("GGDESK_FENCE_DIR"); dir != "" {
		name := filepath.Join(dir, "fence-desktop-shot.png")
		if err := os.WriteFile(name, canvasCrop(shot, 0, 0, shot.width, shot.height, 3), 0644); err != nil {
			t.Fatal(err)
		}
		t.Logf("屏幕截图（放大 3 倍）: %s", name)
	}
	shot.close()
	if absDiff(gotR, wantR) > 8 || absDiff(gotG, wantG) > 8 || absDiff(gotB, wantB) > 8 {
		t.Errorf("截图里格子的标题栏中心是 RGB(%d,%d,%d)，应当是 RGB(%d,%d,%d)", gotR, gotG, gotB, wantR, wantG, wantB)
	}
}

// 只读：画出桌面相关窗口的层级——顶层的 Progman / WorkerW 按 Z 序列出来（带它们的所有者），再各自展开子窗口。
//
//	GGDESK_DESKTOP_LIVE=1 go test -count=1 -run TestDesktopWindowTree -v .
func TestDesktopWindowTree(t *testing.T) {
	if os.Getenv("GGDESK_DESKTOP_LIVE") != "1" {
		t.Skip("设 GGDESK_DESKTOP_LIVE=1 才读桌面窗口层级")
	}
	state := desktopTreeState{t: t}
	procEnumWindows.Call(desktopTreeCallback, uintptr(unsafe.Pointer(&state)))
	if state.progman != 0 {
		dumpWindowTree(t, state.progman, 1)
	}
	for _, workerw := range state.workerws {
		dumpWindowTree(t, workerw, 1)
	}
}

type desktopTreeState struct {
	t        *testing.T
	progman  uintptr
	workerws []uintptr
	index    int
}

// desktopTreeCallback 按顶层窗口的 Z 序（最靠前的先来）记下 Progman 和各个 WorkerW。回调的形参必须正好两个。
var desktopTreeCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*desktopTreeState)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	state.index += 1
	switch windowClass(hwnd) {
	case "Progman":
		state.progman = hwnd
	case "WorkerW":
		state.workerws = append(state.workerws, hwnd)
	default:
		return 1
	}
	style, _, _ := procTestGetWindowLongPtr.Call(hwnd, gwlStyle)
	exStyle, _, _ := procTestGetWindowLongPtr.Call(hwnd, uintptr(gwlExStyle))
	owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	state.t.Logf("顶层 Z 序第 %d 位：0x%X %s style=0x%X ex=0x%X owner=0x%X visible=%d rect=%s",
		state.index, hwnd, windowClass(hwnd), style, exStyle, owner, visible, windowRectText(hwnd))
	return 1
})

func dumpWindowTree(t *testing.T, hwnd uintptr, depth int) {
	if hwnd == 0 || depth > 4 {
		return
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	t.Logf("%s0x%X %s style=0x%X visible=%d rect=%s", strings.Repeat("    ", depth), hwnd, windowClass(hwnd), windowStyleLong(hwnd), visible, windowRectText(hwnd))
	child, _, _ := procTestGetTopWindow.Call(hwnd)
	for n := 0; child != 0 && n < 12; n++ {
		dumpWindowTree(t, child, depth+1)
		child, _, _ = procGetWindow.Call(child, gwHwndNext)
	}
}

func windowStyleLong(hwnd uintptr) uintptr {
	style, _, _ := procTestGetWindowLongPtr.Call(hwnd, gwlStyle)
	return style
}

func windowRectText(hwnd uintptr) string {
	var rect rectValue
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	return fmt.Sprintf("(%d,%d)-(%d,%d)", rect.left, rect.top, rect.right, rect.bottom)
}

// canvasCrop 把画布 (x0, y0) 处 w×h 的一块合成到灰绿色的底上（色键的像素就是底色），放大 zoom 倍，编码成 PNG。
func canvasCrop(canvas *fenceCanvas, x0, y0, w, h, zoom int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w*zoom, h*zoom))
	for y := 0; y < h*zoom; y++ {
		for x := 0; x < w*zoom; x++ {
			sx, sy := x0+x/zoom, y0+y/zoom
			o := (y*w*zoom + x) * 4
			img.Pix[o+3] = 255
			if sx >= canvas.width || sy >= canvas.height {
				continue
			}
			i := (sy*canvas.width + sx) * 4
			if canvas.bits[i] == 0xFF && canvas.bits[i+1] == 0x00 && canvas.bits[i+2] == 0xFF {
				img.Pix[o+0], img.Pix[o+1], img.Pix[o+2] = 118, 140, 118
				continue
			}
			img.Pix[o+0], img.Pix[o+1], img.Pix[o+2] = canvas.bits[i+2], canvas.bits[i+1], canvas.bits[i+0]
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, img)
	return buffer.Bytes()
}

// uncoveredRect 是屏幕上的一块（像素）。
type uncoveredRect struct{ left, top, right, bottom int }

// isDesktopPoint 报告屏幕上 (x, y) 处最上面的窗口是不是桌面自己（桌面窗口、壁纸层、图标视图）。
func isDesktopPoint(x, y int) bool {
	hwnd, _, _ := procTestWindowFromPoint.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
	if hwnd == 0 {
		return false
	}
	switch windowClass(hwnd) {
	case "Progman", "WorkerW", "SHELLDLL_DefView", "SysListView32":
		return true
	}
	return false
}

// uncoveredDesktopRect 从 (seedX, seedY) 出发，向四周扩展出屏幕上一块「上面没有别的窗口」的矩形，
// 每 uncoveredStep 像素取一个点确认是桌面。最多到 wantW×wantH。
func uncoveredDesktopRect(seedX, seedY, wantW, wantH int) uncoveredRect {
	const step = uncoveredStep
	if !isDesktopPoint(seedX, seedY) {
		return uncoveredRect{left: seedX, top: seedY, right: seedX, bottom: seedY}
	}
	free := uncoveredRect{left: seedX, top: seedY, right: seedX + 1, bottom: seedY + 1}
	rowClear := func(y, x0, x1 int) bool {
		for x := x0; x <= x1; x += step {
			if !isDesktopPoint(x, y) {
				return false
			}
		}
		return true
	}
	columnClear := func(x, y0, y1 int) bool {
		for y := y0; y <= y1; y += step {
			if !isDesktopPoint(x, y) {
				return false
			}
		}
		return true
	}
	screenW, screenH := func() (int, int) {
		w, _, _ := procGetSystemMetrics.Call(0)
		h, _, _ := procGetSystemMetrics.Call(1)
		return int(w), int(h)
	}()
	for free.right-free.left < wantW {
		next := free.right + step
		if next >= screenW || !columnClear(next, free.top, free.bottom) {
			break
		}
		free.right = next
	}
	for free.right-free.left < wantW && free.left > step {
		next := free.left - step
		if next < 0 || !columnClear(next, free.top, free.bottom) {
			break
		}
		free.left = next
	}
	for free.bottom-free.top < wantH {
		next := free.bottom + step
		if next >= screenH || !rowClear(next, free.left, free.right) {
			break
		}
		free.bottom = next
	}
	for free.bottom-free.top < wantH && free.top > step {
		next := free.top - step
		if next < 0 || !rowClear(next, free.left, free.right) {
			break
		}
		free.top = next
	}
	return free
}

// captureScreen 把屏幕上 (x, y) 起、和 shot 一样大的一块截进 shot，返回非 0 表示成功。
func captureScreen(shot *fenceCanvas, x, y int) uintptr {
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screen)
	ret, _, _ := procTestBitBlt.Call(shot.dc, 0, 0, uintptr(shot.width), uintptr(shot.height), screen, uintptr(x), uintptr(y), fenceSrcCopy)
	procGdiFlush.Call()
	return ret
}
