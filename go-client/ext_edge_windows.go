//go:build windows

package main

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	edgeMonitorFromRect = user32.NewProc("MonitorFromRect")
	edgeWindows         sync.Map
	edgeWindowProc      = syscall.NewCallback(edgeWndProc)
)

const (
	edgeTimer       = 1
	edgePollMs      = 50
	edgeWmActivate  = 0x0006
	edgeWmKillFocus = 0x0008
	edgeWmClose     = 0x0010
	edgeWmDisplay   = 0x007E
	edgeWmDPI       = 0x02E0
	edgeWmKeyDown   = 0x0100
	edgeEscape      = 0x1B
)

type edgeResult struct {
	items []edgeItem
	dark  bool
	err   error
}

// 只有窗口线程操作 HWND、GDI 和交互状态。后台任务仅发送不可变的列表或图标。
type edgePanel struct {
	ctx        context.Context
	run        *edgeBarRun
	hwnd       uintptr
	tracker    edgeTracker
	monitor    rectValue
	work       rectValue
	foreground uintptr
	anchorY    int
	captured   bool
	outside    time.Time
	pending    <-chan edgeResult
	cancel     context.CancelFunc
	edgeList
	items []edgeItem
	view  edgeView
}

func startNativeEdgeBar(ctx context.Context, run *edgeBarRun) (func(), error) {
	if run.app.ctx == nil {
		return nil, errors.New("启动栏尚未就绪")
	}
	ready := make(chan error, 1)
	var active atomic.Bool
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(run.done)
		defer run.cancel()
		if procSetThreadDpiAwareness.Find() == nil {
			if old, _, _ := procSetThreadDpiAwareness.Call(^uintptr(3)); old != 0 { // PER_MONITOR_AWARE_V2
				defer procSetThreadDpiAwareness.Call(old)
			}
		}
		p := &edgePanel{ctx: ctx, run: run}
		if err := p.create(); err != nil {
			ready <- err
			return
		}
		defer p.destroy()
		// 即使窗口被遮挡导致计时器降频，停用时也立即唤醒 GetMessage。
		wake := context.AfterFunc(ctx, func() { procPostMessageW.Call(p.hwnd, wmNull, 0, 0) })
		defer wake()
		ready <- nil
		var msg msgStruct
		for ctx.Err() == nil {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 || ctx.Err() != nil {
				break
			}
			if msg.hwnd == p.hwnd && msg.message == fenceWmTimer && msg.wParam == edgeTimer {
				if active.Load() {
					if !run.app.extensionEnabled(edgeID) {
						break
					}
					p.poll(time.Now())
				}
				continue
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	if err := <-ready; err != nil {
		<-run.done
		return nil, err
	}
	return func() { active.Store(true) }, nil
}

func (p *edgePanel) create() error {
	instance, _, _ := procGetModuleHandleW.Call(0)
	name, _ := syscall.UTF16PtrFromString("GGDeskEdgeBar")
	cursor, _, _ := procTileLoadCursor.Call(0, 32512)
	class := wndClassW{windowProc: edgeWindowProc, instance: instance, cursor: cursor, className: name}
	// 同进程二次启用时该类已经注册；回调地址在整个进程内不变。
	procRegisterClassW.Call(uintptr(unsafe.Pointer(&class)))
	hwnd, _, err := procCreateWindowExW.Call(fenceExLayered|fenceExToolWindow,
		uintptr(unsafe.Pointer(name)), 0, fenceWsPopup, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		return errors.Join(errors.New("创建边缘启动栏失败"), err)
	}
	if ok, _, err := procSetLayeredWindowAttribs.Call(hwnd, fenceKeyColor, 245, fenceLwaColorKey|fenceLwaAlpha); ok == 0 {
		procDestroyWindow.Call(hwnd)
		return errors.Join(errors.New("设置启动栏透明度失败"), err)
	}
	if ok, _, err := procSetTimer.Call(hwnd, edgeTimer, edgePollMs, 0); ok == 0 {
		procDestroyWindow.Call(hwnd)
		return errors.Join(errors.New("设置启动栏计时器失败"), err)
	}
	p.hwnd = hwnd
	edgeWindows.Store(hwnd, p)
	return nil
}

func (p *edgePanel) destroy() {
	procKillTimer.Call(p.hwnd, edgeTimer)
	p.hide()
	edgeWindows.Delete(p.hwnd)
	procDestroyWindow.Call(p.hwnd)
}

// 用单像素矩形查当前屏幕和相邻像素；不反复分配 EnumDisplayMonitors 的回调。
func edgeMonitor(x, y int) uintptr {
	r := rectValue{int32(x), int32(y), int32(x + 1), int32(y + 1)}
	m, _, _ := edgeMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 0)
	return m
}

func edgeBusy(fg uintptr, monitor rectValue) bool {
	if fg == 0 || mouseButtonsDown() {
		return true
	}
	var info guithreadInfoStruct
	info.Size = uint32(unsafe.Sizeof(info))
	got, _, _ := procGetGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&info)))
	if got != 0 && (info.Capture != 0 || info.MoveSize != 0 || info.Flags&0x1e != 0) {
		return true
	}
	return edgeCoversScreen(fg, monitor)
}

func edgeCoversScreen(fg uintptr, m rectValue) bool {
	const wsMaximize, wsCaption = 0x01000000, 0x00C00000
	style, _, _ := procGetWindowLongPtrW.Call(fg, gwlStyle)
	framedMaximized := style&wsMaximize != 0 && style&wsCaption == wsCaption
	return edgeFullscreen(m, windowRectValue(fg), windowClass(fg), framedMaximized)
}

func edgeKeyDown(key uintptr) bool {
	state, _, _ := procGetAsyncKeyState.Call(key)
	return state&0x8000 != 0
}

func (p *edgePanel) poll(now time.Time) {
	var pt pointValue
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		p.hide()
		return
	}
	x, y := int(pt.X), int(pt.Y)
	if p.view.canvas != nil {
		p.pollVisible(now, x, y)
		return
	}
	var info monitorInfoStruct
	info.Size = uint32(unsafe.Sizeof(info))
	m := edgeMonitor(x, y)
	if ok, _, _ := procGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&info))); ok == 0 {
		p.hide()
		return
	}
	c := p.run.settings
	inside := edgeExposed(info.Monitor, x, y, c.Side, func(x, y int) bool { return edgeMonitor(x, y) != 0 })
	if !inside {
		if p.pending != nil {
			p.hide()
		}
		p.tracker.update(now, info.Monitor, y, false, false, 0)
		return
	}
	if !p.tracker.armed && p.pending == nil {
		return
	}
	fg, _, _ := procGetForegroundWindow.Call()
	blocked := edgeBusy(fg, info.Monitor) || edgeKeyDown(edgeEscape)
	if p.pending != nil {
		if blocked || fg != p.foreground || info.Monitor != p.monitor || info.Work != p.work || cornerDistance(y, p.anchorY) > 6 {
			p.hide()
			return
		}
		select {
		case result := <-p.pending:
			p.pending = nil
			if err := p.show(result); err != nil {
				log.Printf("edge: %v", err)
				p.hide()
			}
		default:
		}
		return
	}
	if p.tracker.update(now, info.Monitor, y, true, blocked, time.Duration(c.DelayMs)*time.Millisecond) {
		p.monitor, p.work, p.foreground, p.anchorY = info.Monitor, info.Work, fg, y
		p.load()
	}
}

func (p *edgePanel) load() {
	ctx, cancel := context.WithCancel(p.ctx)
	results := make(chan edgeResult, 1)
	p.cancel, p.pending = cancel, results
	a, settings := p.run.app, p.run.settings
	go func() {
		items, err := a.edgeItems(ctx, settings, 0)
		if ctx.Err() == nil {
			results <- edgeResult{items, systemIsDark(), err}
		}
	}()
}

func (p *edgePanel) show(result edgeResult) error {
	// 先在目标工作区移动隐藏窗口，再按该屏 DPI 排版。
	if ok, _, err := procSetWindowPos.Call(p.hwnd, 0, uintptr(p.work.left), uintptr(p.work.top), 1, 1,
		fenceSwpNoActivate|swpNoZOrder); ok == 0 {
		return err
	}
	c := p.run.settings
	l, ok := edgePlacement(p.work, c.Side, p.anchorY, len(result.items), windowDPIScale(p.hwnd))
	if !ok {
		return errors.New("工作区太小")
	}
	p.items = result.items
	p.edgeList = edgeList{edgeLayout: l, count: len(p.items), hover: edgeNoHit, pressed: edgeNoHit}
	if err := p.view.prepare(l, c, result); err != nil {
		return err
	}
	p.refreshPage()
	if p.ctx.Err() != nil || !p.run.app.extensionEnabled(edgeID) {
		return errPluginInactive
	}
	const swpShowWindow = 0x0040
	r := l.bounds
	if ok, _, err := procSetWindowPos.Call(p.hwnd, ^uintptr(0), uintptr(r.left), uintptr(r.top),
		uintptr(r.width()), uintptr(r.height()), fenceSwpNoActivate|swpShowWindow); ok == 0 {
		return err
	}
	return nil
}

func (p *edgePanel) hide() {
	if p.cancel != nil {
		p.cancel()
		p.pending, p.cancel = nil, nil
	}
	p.tracker = edgeTracker{}
	p.outside = time.Time{}
	if p.view.canvas == nil {
		return
	}
	p.releaseCapture()
	p.view.close()
	p.items = nil
	procShowWindow.Call(p.hwnd, fenceSwHide)
}

func (p *edgePanel) releaseCapture() {
	p.pressed = edgeNoHit
	if p.captured {
		p.captured = false
		procTileRelease.Call()
	}
}

func (p *edgePanel) pollVisible(now time.Time, x, y int) {
	fg, _, _ := procGetForegroundWindow.Call()
	if (fg != p.hwnd && (fg != p.foreground || edgeCoversScreen(fg, p.monitor))) ||
		edgeKeyDown(edgeEscape) || p.dismiss(now, &p.outside, x, y, p.monitor, p.run.settings.Side, mouseButtonsDown()) {
		p.hide()
		return
	}
	if p.captured && !edgeKeyDown(vkLButton) {
		p.releaseCapture()
	}
	changed := p.view.collect()
	if p.move(x-int(p.bounds.left), y-int(p.bounds.top)) || changed {
		p.invalidate()
	}
}

func (p *edgePanel) refreshPage() {
	end := min(p.count, p.offset+p.rows)
	p.view.request(p.ctx, p.run.app, p.items[p.offset:end], p.px(24))
	p.invalidate()
}

func (p *edgePanel) invalidate() {
	procInvalidateRect.Call(p.hwnd, 0, 0)
}

func (p *edgePanel) activate(hit int) {
	switch hit {
	case edgeNoHit:
		return
	case edgeClose:
		p.hide()
	case edgePrev, edgeNext:
		lines := p.rows
		if hit == edgePrev {
			lines = -lines
		}
		if p.scroll(lines) {
			p.refreshPage()
		}
	default:
		if hit >= 0 && hit < len(p.items) {
			item := p.items[hit]
			p.hide()
			p.run.launches.Go(func() { p.run.open(p.ctx, item) })
		}
	}
}

func edgeWndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	if value, ok := edgeWindows.Load(hwnd); ok {
		p := value.(*edgePanel)
		switch msg {
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		case edgeWmDisplay, wmSettingChange, edgeWmClose, edgeWmKillFocus:
			p.hide()
			return 0
		case edgeWmDPI:
			if p.view.canvas != nil {
				p.hide()
			}
			return 0
		case edgeWmActivate:
			if uint16(wp) == 0 {
				p.hide()
			}
		case wmFencePaint:
			p.paint()
			return 0
		case tileErase:
			return 1
		}
		if p.view.canvas != nil && p.ctx.Err() == nil {
			x, y := int(int16(lp)), int(int16(lp>>16))
			switch msg {
			case tileDown:
				p.press(x, y)
				if p.pressed != edgeNoHit {
					procTileCapture.Call(hwnd)
					p.captured = true
				}
				return 0
			case tileMotion:
				if p.move(x, y) {
					p.invalidate()
				}
				return 0
			case tileUp:
				hit := p.release(x, y)
				p.releaseCapture()
				p.activate(hit)
				return 0
			case tileCancel, tileCaptureChanged:
				p.releaseCapture()
				return 0
			case tileWheel:
				if p.rotate(int(int16(wp >> 16))) {
					p.refreshPage()
				}
				return 0
			case edgeWmKeyDown:
				switch wp {
				case edgeEscape:
					p.hide()
				case 0x21, 0x26: // PageUp, Up
					p.activate(edgePrev)
				case 0x22, 0x28: // PageDown, Down
					p.activate(edgeNext)
				}
				return 0
			case tileCursor:
				if p.hover != edgeNoHit {
					cursor, _, _ := procTileLoadCursor.Call(0, 32649)
					procTileSetCursor.Call(cursor)
					return 1
				}
			}
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return ret
}
