//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// 桌面格子的图层：一扇画着格子的窗口，挂在桌面的壁纸层里、排在最前面——壁纸画在它下面，图标层在它上面。
//
// 资源管理器平时把壁纸和图标画在同一扇窗口里，中间插不进别的东西。给 Progman 发 0x052C（它内部的消息，
// 动态壁纸软件都靠它）之后，它会在图标视图后面新建一扇 WorkerW 来画壁纸，图标视图自己的底变成透明的；
// 图层就挂在那扇 WorkerW 里。已经拆开过的桌面上再发一次没有副作用；资源管理器重启后恢复成原样。
//
// 透明用色键：窗口里是品红色的像素不显示，其余像素按整体透明度显示。本机实测（Windows 11 26200），
// 逐像素透明（UpdateLayeredWindow）的窗口挂进桌面之后系统并不显示它，三种位置、两种窗口类型都一样；
// 色键的看得见。代价是边缘不能做抗锯齿——半透明的边缘会和色键混出毛边——所以格子的边是硬的。
//
// 窗口属于一条自己的、锁定 OS 线程的 goroutine：和别的线程的窗口建立父子关系之后两边共用输入状态，
// 这条线程必须随时处理消息，不能被别的事拖住。

var (
	procGetParent               = user32.NewProc("GetParent")
	procGetAncestor             = user32.NewProc("GetAncestor")
	procSetParent               = user32.NewProc("SetParent")
	procFenceIsWindow           = user32.NewProc("IsWindow")
	procSetTimer                = user32.NewProc("SetTimer")
	procKillTimer               = user32.NewProc("KillTimer")
	procSetThreadDpiAwareness   = user32.NewProc("SetThreadDpiAwarenessContext")
	procSetLastError            = kernel32.NewProc("SetLastError")
	procSetLayeredWindowAttribs = user32.NewProc("SetLayeredWindowAttributes")
	procBeginPaint              = user32.NewProc("BeginPaint")
	procEndPaint                = user32.NewProc("EndPaint")
	procInvalidateRect          = user32.NewProc("InvalidateRect")
	procDrawTextW               = user32.NewProc("DrawTextW")
	procCreateCompatibleDC      = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection        = gdi32.NewProc("CreateDIBSection")
	procSelectObject            = gdi32.NewProc("SelectObject")
	procDeleteDC                = gdi32.NewProc("DeleteDC")
	procSetTextColor            = gdi32.NewProc("SetTextColor")
	procSetBkMode               = gdi32.NewProc("SetBkMode")
	procCreateFontW             = gdi32.NewProc("CreateFontW")
	procBitBlt                  = gdi32.NewProc("BitBlt")
	procGdiFlush                = gdi32.NewProc("GdiFlush")
)

const (
	fenceLayerClass  = "GGDeskFenceLayer"
	wmFenceLayerShow = 0x0400 + 22 // 线程消息：有一组新的格子要画
	wmFenceLayerStop = 0x0400 + 23 // 线程消息：收工
	wmFencePaint     = 0x000F
	fenceWmTimer     = 0x0113
	// wmSpawnWorkerW 让资源管理器把桌面拆成图标层和壁纸层（Progman 的内部消息 0x052C，动态壁纸软件都用它）。
	wmSpawnWorkerW     = 0x052C
	gwHwndNext         = 2
	gaParent           = 1
	fenceExLayered     = 0x00080000
	fenceExNoActivate  = 0x08000000
	fenceExToolWindow  = 0x00000080
	fenceWsPopup       = 0x80000000
	fenceWsChild       = 0x40000000
	fenceWsClipBoth    = 0x06000000 // WS_CLIPSIBLINGS | WS_CLIPCHILDREN
	fenceWsDisabled    = 0x08000000 // 仅原有壁纸背景不接收鼠标输入
	fenceSwHide        = 0
	fenceSwShowNA      = 8
	fenceSwpNoActivate = 0x0010
	fenceSwpNoMove     = 0x0002
	fenceSwpNoSize     = 0x0001
	fenceSwpFrame      = 0x0020
	fenceLwaColorKey   = 0x00000001
	fenceLwaAlpha      = 0x00000002
	fenceSrcCopy       = 0x00CC0020
	fenceDibRGBColors  = 0
	fenceBkTransparent = 1
	fenceAntialiased   = 4
	fenceDefaultChar   = 1
	fenceVariablePitch = 2
	fenceSemibold      = 600
	fenceTimerID       = 1
	// fenceKeyColor 是色键：图层里这个颜色的像素不显示（品红，配色里不会出现）。
	fenceKeyColor = 0x00FF00FF
	// fenceLayerAlpha 是格子的整体不透明度（235/255 ≈ 92%，能隐约看到底下的壁纸）。
	fenceLayerAlpha = 235
	// fenceWatchdogMs 是图层线程自查的间隔：资源管理器重启、桌面大小变化都在这里发现。
	fenceWatchdogMs = 2000
	// wallpaperHostSettle 是发完 0x052C 之后等资源管理器把壁纸层建好的时间。
	wallpaperHostSettle = 120 * time.Millisecond
	// fenceLayerTimeout 是等图层线程画完一次的时限。
	fenceLayerTimeout = 8 * time.Second
	// fenceLayerFont 是标题用的字体（系统自带，中英文都有）。
	fenceLayerFont = "Microsoft YaHei UI"
	// 标题栏高、圆角、文字内边距都按这几个基准随缩放走（像素，100% 缩放时的值）。
	fenceRadiusPX = 16
	fenceInsetPX  = 12
	fenceFontPX   = 13
)

var errFenceLayerNotRunning = errors.New("桌面图层没有在运行")

// fencePaintStruct 是 PAINTSTRUCT（x64 下 72 字节）。
type fencePaintStruct struct {
	hdc       uintptr
	erase     int32
	_         uint32
	paintRect rectValue
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

// fenceLayerRequest 是一次「画这些格子」的托付：boxes 和 widgets 都为空表示把图层藏起来。
type fenceLayerRequest struct {
	icon    func(panelItem) string
	grid    FenceGrid
	items   map[string][]panelItem
	issues  map[string]string
	move    func(string, int, int)
	open    func(panelItem)
	boxes   []FenceBox
	widgets []FenceWidget
	dark    bool
	scale   float64
	// weather 是天气小组件要画的内容（没开天气时为 nil）；now 是画这一帧的时刻（时钟、万年历都按它画）。
	weather   *WeatherSnapshot
	bluetooth *BluetoothSnapshot
	now       time.Time
}

// fenceLayerService 管图层窗口和它所在的线程。公开方法可以在任意 goroutine 上调用。
type fenceLayerService struct {
	requestMu sync.Mutex
	tiles     map[string]*desktopTile
	done      chan struct{}
	mu        sync.Mutex
	started   bool
	ready     chan struct{}
	threadID  uint32
	pending   fenceLayerRequest
	hasReq    bool
	reply     chan error

	// 以下几项只在图层线程上碰。
	window  uintptr
	host    uintptr // 壁纸层
	defView uintptr // 桌面的图标视图
	canvas  *fenceCanvas
	font    uintptr
	fontPX  int
	shown   bool
	last    fenceLayerRequest
	// fonts 是小组件用的几档字体（常规 / 粗体 / 细体，按像素大小分开缓存）。
	fonts map[widgetFontKey]uintptr
	// lastWidgetMinute 是上一次画上小组件的时刻：整分 / 跨天这类要换画面的点在 watchdog 里检查。
	lastWidgetMinute time.Time
	hasWidgets       bool
	glass            desktopGlass
	// shownAtomic 是 s.shown 的线程安全读法（别的 goroutine 的 refresh 要看图层是不是还显示着）。
	shownAtomic bool
	// onResize 在桌面大小变了的时候被调用（在图层线程上，实现里自己开 goroutine）。
	onResize func()
}

// start 起图层线程。已经起着就不做事。
func (s *fenceLayerService) start() {
	s.requestMu.Lock()
	defer s.requestMu.Unlock()
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	ready := make(chan struct{})
	done := make(chan struct{})
	s.done = done
	s.started, s.ready = true, ready
	s.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer func() {
			s.mu.Lock()
			s.started, s.threadID = false, 0
			s.mu.Unlock()
			close(done)
		}()

		tid, _, _ := procGetCurrentThreadID.Call()
		s.mu.Lock()
		s.threadID = uint32(tid)
		s.mu.Unlock()
		// 先建好消息队列再放行（和热键线程同理）：队列要到第一次调用 user32 才创建。
		var bootstrap msgStruct
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&bootstrap)), 0, 0, 0, pmNoRemove)
		close(ready)
		procSetTimer.Call(0, fenceTimerID, fenceWatchdogMs, 0)

		var message msgStruct
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(ret) <= 0 {
				s.teardown()
				return
			}
			switch message.message {
			case wmFenceLayerShow:
				err := s.runRequest()
				s.mu.Lock()
				reply := s.reply
				s.reply = nil
				s.mu.Unlock()
				if reply != nil {
					reply <- err
				}
				continue
			case wmFenceLayerStop:
				procKillTimer.Call(0, fenceTimerID)
				s.teardown()
				return
			case fenceWmTimer:
				s.watchdog()
				s.tickWidgets()
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
		}
	}()
}

// stop 让图层线程收工：窗口销毁，格子从桌面上消失。
func (s *fenceLayerService) stop() {
	s.requestMu.Lock()
	defer s.requestMu.Unlock()
	s.mu.Lock()
	started, ready, done := s.started, s.ready, s.done
	s.mu.Unlock()
	if !started {
		return
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		return
	}
	s.mu.Lock()
	tid := s.threadID
	s.mu.Unlock()
	if tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmFenceLayerStop, 0, 0)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

// isRunning 报告图层线程是否起着。
func (s *fenceLayerService) isRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// setShown 在图层线程上记下显示 / 藏起，让别的 goroutine 也能读到。
func (s *fenceLayerService) setShown(shown bool) {
	s.mu.Lock()
	s.shownAtomic = shown
	s.mu.Unlock()
}

// isShown 报告图层窗口此刻是不是显示在桌面上。
func (s *fenceLayerService) isShown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shownAtomic
}

// markStale 是图层线程上切换了深浅色的提示：下一次刷新就当内容变了，照新颜色重画一遍。
func (s *fenceLayerService) markStale() {
	s.mu.Lock()
	s.shownAtomic = false
	s.mu.Unlock()
}

// show 让图层线程画出一组格子（boxes 为空是藏起来），等它画完才返回。
func (s *fenceLayerService) show(request fenceLayerRequest) error {
	s.requestMu.Lock()
	defer s.requestMu.Unlock()
	s.mu.Lock()
	started, ready := s.started, s.ready
	s.mu.Unlock()
	if !started {
		return errFenceLayerNotRunning
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		return errors.New("桌面图层启动超时")
	}
	s.mu.Lock()
	tid := s.threadID
	if tid == 0 {
		s.mu.Unlock()
		return errFenceLayerNotRunning
	}
	s.pending = request
	s.pending.boxes = append([]FenceBox(nil), request.boxes...)
	s.pending.widgets = append([]FenceWidget(nil), request.widgets...)
	s.hasReq = true
	reply := make(chan error, 1)
	s.reply = reply
	s.mu.Unlock()
	if ret, _, _ := procPostThreadMessageW.Call(uintptr(tid), wmFenceLayerShow, 0, 0); ret == 0 {
		return errFenceLayerNotRunning
	}
	select {
	case err := <-reply:
		return err
	case <-time.After(fenceLayerTimeout):
		return errors.New("桌面图层没有响应")
	}
}

// runRequest 在图层线程上执行最近一次托付。
func (s *fenceLayerService) runRequest() error {
	s.mu.Lock()
	request, has := s.pending, s.hasReq
	s.hasReq = false
	s.mu.Unlock()
	if !has {
		return nil
	}
	return s.display(request)
}

func (s *fenceLayerService) display(request fenceLayerRequest) error {
	if len(request.boxes) == 0 && s.window != 0 {
		procShowWindow.Call(s.window, fenceSwHide)
	}
	if len(request.boxes) > 0 {
		if err := s.attach(); err != nil {
			return err
		}
		if err := s.paint(request); err != nil {
			return err
		}
		procShowWindow.Call(s.window, fenceSwShowNA)
	}
	if len(request.widgets) == 0 {
		s.closeTiles()
	} else {
		list := findDesktopListView()
		parent, _, _ := procGetParent.Call(list)
		if list == 0 || parent == 0 {
			return errDesktopViewMissing
		}
		if err := s.syncTiles(parent, request); err != nil {
			return err
		}
		s.defView = list
	}
	s.last = request
	s.hasWidgets = len(request.widgets) > 0
	needsGlass := false
	for _, w := range request.widgets {
		if w.Style == "glass" {
			needsGlass = true
			break
		}
	}
	if !needsGlass {
		s.glass = desktopGlass{}
	} else if s.glass.loading == nil {
		s.glass.poll(time.Now())
	}
	s.lastWidgetMinute = request.now
	s.shown = s.hasWidgets || len(request.boxes) > 0
	s.setShown(s.shown)
	return nil
}

// paint 按托付重画：换画布（桌面大小变了）、换字体、画格子、让窗口重画自己。
func (s *fenceLayerService) paint(request fenceLayerRequest) error {
	width, height := desktopViewSize()
	if width <= 0 || height <= 0 {
		return errDesktopViewMissing
	}
	if s.canvas == nil || s.canvas.width != width || s.canvas.height != height {
		if s.canvas != nil {
			s.canvas.close()
		}
		canvas, err := newFenceCanvas(width, height)
		if err != nil {
			return err
		}
		s.canvas = canvas
	}
	if err := s.ensureFont(request.scale); err != nil {
		return err
	}
	if err := s.canvas.render(request.boxes, request.dark, s.font, request.scale); err != nil {
		return err
	}
	fencePaintHook = s.canvas
	procInvalidateRect.Call(s.window, 0, 1)
	return nil
}

// attach 保证图层窗口存在，并且作为子窗口挂在壁纸层里、排在最前面。
func (s *fenceLayerService) attach() error {
	list := findDesktopListView()
	if list == 0 {
		return errDesktopViewMissing
	}
	if isWindowAlive(s.window) && s.defView == list && isWindowAlive(s.host) {
		return nil
	}
	if s.window != 0 {
		procDestroyWindow.Call(s.window)
		s.window, s.host, s.defView, s.shown = 0, 0, 0, false
	}
	defView, _, _ := procGetParent.Call(list)
	if defView == 0 {
		return errors.New("找不到桌面图标视图的上级窗口")
	}
	host, err := wallpaperHost()
	if err != nil {
		return err
	}
	window, err := createFenceLayerWindow()
	if err != nil {
		return err
	}
	if err := setParentIntoDesktop(window, host); err != nil {
		procDestroyWindow.Call(window)
		return err
	}
	// 做成真正的子窗口（先不显示：画完、设好色键再显示），铺满壁纸层，排在它的最前面（它自己画壁纸）。
	procSetWindowLongPtrW.Call(window, gwlStyle, fenceWsChild|fenceWsClipBoth|fenceWsDisabled)
	width, height := desktopViewSize()
	if ret, _, callErr := procSetWindowPos.Call(window, 0 /* HWND_TOP */, 0, 0, uintptr(width), uintptr(height),
		fenceSwpNoActivate|fenceSwpFrame); ret == 0 {
		procDestroyWindow.Call(window)
		return errors.Join(errors.New("摆放桌面图层失败"), callErr)
	}
	if ret, _, callErr := procSetLayeredWindowAttribs.Call(window, fenceKeyColor, fenceLayerAlpha, fenceLwaColorKey|fenceLwaAlpha); ret == 0 {
		procDestroyWindow.Call(window)
		return errors.Join(errors.New("设置桌面图层的透明方式失败"), callErr)
	}
	s.window, s.host, s.defView, s.shown = window, host, defView, false
	return nil
}

// setParentIntoDesktop 把窗口挂进桌面窗口。跨进程的父子关系要求两边线程的 DPI 感知方式一致，
// 不一致时系统拒绝（ERROR_INVALID_STATE）：依次换成和资源管理器可能一致的那几种再试。
func setParentIntoDesktop(child, parent uintptr) error {
	contexts := []uintptr{0, ^uintptr(0), ^uintptr(1), ^uintptr(2), ^uintptr(3), ^uintptr(4)}
	var last error
	for _, context := range contexts {
		if context != 0 {
			procSetThreadDpiAwareness.Call(context)
		}
		procSetLastError.Call(0)
		ret, _, callErr := procSetParent.Call(child, parent)
		// 成功时返回的是原来的上级（本来就没有上级时是 0），所以要看最后一次的错误码而不是返回值。
		if ret != 0 || callErr == syscall.Errno(0) {
			return nil
		}
		last = callErr
		if callErr != syscall.Errno(0x139F) /* ERROR_INVALID_STATE */ {
			break
		}
	}
	return fmt.Errorf("把图层挂进桌面窗口失败：%w", last)
}

// watchdog 在图层线程上定时自查。
func (s *fenceLayerService) watchdog() {
	if !s.shown {
		return
	}
	dead := !isWindowAlive(s.defView)
	if len(s.last.boxes) > 0 {
		dead = dead || !isWindowAlive(s.window) || !isWindowAlive(s.host)
	}
	for _, t := range s.tiles {
		dead = dead || !isWindowAlive(t.hwnd) || !isWindowAlive(t.overlay)
	}
	if dead {
		s.setShown(false)
		// Explorer 重启后先重新挂载，再重画；找不到桌面时下次继续尝试。
		last := s.last
		last.now = time.Now()
		_ = s.display(last)
		return
	}
	if s.canvas != nil && s.onResize != nil {
		if width, height := desktopViewSize(); width != s.canvas.width || height != s.canvas.height {
			s.onResize()
		}
	}
}

// 走时只更新组件自己的小画布，不重排格子，也不覆盖正在拖动的位置。
func (s *fenceLayerService) tickWidgets() {
	if !s.hasWidgets || !s.shown {
		return
	}
	now := time.Now()
	newMinute := now.Truncate(time.Minute) != s.lastWidgetMinute.Truncate(time.Minute)
	changed := !s.glass.nextCheck.IsZero() && s.glass.poll(now)
	if !newMinute && !changed && s.tiles[monitorKey] == nil {
		return
	}
	s.lastWidgetMinute = now
	for _, t := range s.tiles {
		if (newMinute && t.widget.isWidget()) || (changed && t.widget.Style == "glass") || (t.widget.Kind == monitorKey && !t.down) {
			t.request.now = now
			_ = t.redraw()
		}
	}
}

func (s *fenceLayerService) teardown() {
	s.closeTiles()
	s.glass = desktopGlass{}
	s.last = fenceLayerRequest{}
	s.hasWidgets = false
	fencePaintHook = nil
	if s.window != 0 {
		procShowWindow.Call(s.window, fenceSwHide)
		procDestroyWindow.Call(s.window)
	}
	s.window, s.host, s.defView, s.shown = 0, 0, 0, false
	s.setShown(false)
	if s.canvas != nil {
		s.canvas.close()
		s.canvas = nil
	}
	if s.font != 0 {
		procDeleteObject.Call(s.font)
		s.font = 0
	}
	for key, font := range s.fonts {
		if font != 0 {
			procDeleteObject.Call(font)
		}
		delete(s.fonts, key)
	}
}

// ensureFont 准备标题字体：字高跟着缩放走，缩放变了就换一个。只在图层线程上调用。
func (s *fenceLayerService) ensureFont(scale float64) error {
	pixels := int(math.Round(fenceFontPX * scale))
	if pixels < 9 {
		pixels = 9
	}
	if s.font != 0 && s.fontPX == pixels {
		return nil
	}
	if s.font != 0 {
		procDeleteObject.Call(s.font)
		s.font = 0
	}
	name, err := syscall.UTF16PtrFromString(fenceLayerFont)
	if err != nil {
		return err
	}
	// 字高传负数：表示字符的高度，而不是单元格的高度。
	font, _, callErr := procCreateFontW.Call(uintptr(int32(-pixels)), 0, 0, 0, fenceSemibold, 0, 0, 0,
		fenceDefaultChar, 0, 0, fenceAntialiased, fenceVariablePitch, uintptr(unsafe.Pointer(name)))
	if font == 0 {
		return errors.Join(errors.New("创建图层字体失败"), callErr)
	}
	s.font, s.fontPX = font, pixels
	return nil
}

func isWindowAlive(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	ret, _, _ := procFenceIsWindow.Call(hwnd)
	return ret != 0
}

// desktopViewSize 是桌面图标视图的大小（像素），图层和它一样大。
func desktopViewSize() (int, int) {
	view := desktopView{list: findDesktopListView()}
	return view.ClientSize()
}

// wallpaperHost 找到桌面的壁纸层，也就是图标视图后面那扇 WorkerW；还没有就发消息让资源管理器把它拆出来。
func wallpaperHost() (uintptr, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if host := findWallpaperHost(); host != 0 {
			return host, nil
		}
		if attempt == 0 {
			progman := findWindowByClass("Progman")
			if progman == 0 {
				return 0, errDesktopViewMissing
			}
			procSendMessageTimeoutW.Call(progman, wmSpawnWorkerW, 0, 0, smtoAbortIfHung, 1000, 0)
			time.Sleep(wallpaperHostSettle)
		}
	}
	return 0, errors.New("找不到桌面的壁纸层")
}

// findWallpaperHost 按现状找壁纸层。发完 0x052C 之后有两种摆法，都认：
//
//	Progman → [SHELLDLL_DefView（图标，底是透明的）, WorkerW（画壁纸）]        （Windows 11 实测）
//	Progman → [WorkerW → SHELLDLL_DefView, WorkerW（画壁纸）]
func findWallpaperHost() uintptr {
	list := findDesktopListView()
	if list == 0 {
		return 0
	}
	defView, _, _ := procGetParent.Call(list)
	if defView == 0 {
		return 0
	}
	if host := nextWorkerW(defView); host != 0 {
		return host
	}
	if iconsHost, _, _ := procGetParent.Call(defView); iconsHost != 0 && windowClass(iconsHost) == "WorkerW" {
		return nextWorkerW(iconsHost)
	}
	return 0
}

// nextWorkerW 从 window 开始往后（Z 序的下面）找第一扇 WorkerW。
func nextWorkerW(window uintptr) uintptr {
	for next, _, _ := procGetWindow.Call(window, gwHwndNext); next != 0; next, _, _ = procGetWindow.Call(next, gwHwndNext) {
		if windowClass(next) == "WorkerW" {
			return next
		}
	}
	return 0
}

// fencePaintHook 是 WM_PAINT 时要整张贴出来的画布；只在图层线程上改。
var fencePaintHook *fenceCanvas

// fenceLayerWndProc 是图层窗口的窗口过程：系统要它重画时把画布整张贴上去，其余交给默认处理。
var fenceLayerWndProc = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message == wmFencePaint && fencePaintHook != nil {
		var paint fencePaintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
		if hdc != 0 {
			procBitBlt.Call(hdc, 0, 0, uintptr(fencePaintHook.width), uintptr(fencePaintHook.height), fencePaintHook.dc, 0, 0, fenceSrcCopy)
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
})

var (
	fenceLayerClassOnce       sync.Once
	fenceLayerClassRegistered bool
)

// createFenceLayerWindow 建一扇分层窗口（先不显示，也还不属于哪个桌面窗口）。
func createFenceLayerWindow() (uintptr, error) {
	name, err := syscall.UTF16PtrFromString(fenceLayerClass)
	if err != nil {
		return 0, err
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	fenceLayerClassOnce.Do(func() {
		class := wndClassW{windowProc: fenceLayerWndProc, instance: instance, className: name}
		atom, _, _ := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class)))
		fenceLayerClassRegistered = atom != 0
	})
	if !fenceLayerClassRegistered {
		return 0, errors.New("注册桌面图层的窗口类失败")
	}
	window, _, callErr := procCreateWindowExW.Call(fenceExLayered|fenceExNoActivate|fenceExToolWindow,
		uintptr(unsafe.Pointer(name)), 0, fenceWsPopup, 0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		return 0, errors.Join(errors.New("创建桌面图层窗口失败"), callErr)
	}
	return window, nil
}

// fenceColor 是一个颜色（色键的画法里没有透明度）。
type fenceColor struct{ r, g, b uint8 }

// colorRef 是 GDI 要的 COLORREF（0x00BBGGRR）。
func (c fenceColor) colorRef() uint32 {
	return uint32(c.b)<<16 | uint32(c.g)<<8 | uint32(c.r)
}

// fencePalette 是一套配色：标题栏、格子底、边框、标题文字。
type fencePalette struct{ header, body, border, text fenceColor }

func fencePaletteFor(dark bool) fencePalette {
	if dark {
		return fencePalette{
			header: fenceColor{49, 54, 63},
			body:   fenceColor{33, 37, 45},
			border: fenceColor{78, 85, 96},
			text:   fenceColor{246, 248, 253},
		}
	}
	return fencePalette{
		header: fenceColor{249, 251, 255},
		body:   fenceColor{215, 226, 239},
		border: fenceColor{245, 249, 255},
		text:   fenceColor{32, 43, 60},
	}
}

// fenceCanvas 是图层的一张位图：32 位、自上而下的 BGRA，WM_PAINT 时整张贴到窗口上。
type fenceCanvas struct {
	width, height int
	dc            uintptr
	bitmap        uintptr
	oldBitmap     uintptr
	bits          []byte
}

func newFenceCanvas(width, height int) (*fenceCanvas, error) {
	dc, _, callErr := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return nil, errors.Join(errors.New("创建图层画布失败"), callErr)
	}
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(width), Height: int32(-height), Planes: 1, BitCount: 32,
	}}
	var bits unsafe.Pointer
	bitmap, _, callErr := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), fenceDibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		procDeleteDC.Call(dc)
		return nil, errors.Join(errors.New("创建图层位图失败"), callErr)
	}
	old, _, _ := procSelectObject.Call(dc, bitmap)
	return &fenceCanvas{width: width, height: height, dc: dc, bitmap: bitmap, oldBitmap: old, bits: unsafe.Slice((*byte)(bits), width*height*4)}, nil
}

func (c *fenceCanvas) close() {
	if c.dc != 0 {
		if c.oldBitmap != 0 {
			procSelectObject.Call(c.dc, c.oldBitmap)
		}
		procDeleteDC.Call(c.dc)
	}
	if c.bitmap != 0 {
		procDeleteObject.Call(c.bitmap)
	}
	c.dc, c.bitmap, c.oldBitmap, c.bits = 0, 0, 0, nil
}

// render 清空画布（全部是色键），画上所有格子和它们的标题。
func (c *fenceCanvas) render(boxes []FenceBox, dark bool, font uintptr, scale float64) error {
	c.clear()
	palette := fencePaletteFor(dark)
	for _, box := range boxes {
		header := scaled(fenceHeaderPX, scale)
		c.panel(box.X, box.Y, box.W, box.H, scaled(fenceRadiusPX, scale), header, palette.header, palette.body, palette.border)
	}
	for _, box := range boxes {
		if err := c.drawLabel(box, palette, font, scale, dark); err != nil {
			return err
		}
	}
	// GDI 的输出是攒着下的：等它真的写进位图。
	procGdiFlush.Call()
	return nil
}

// clear 把整张画布涂成色键。
func (c *fenceCanvas) clear() {
	key := fenceColor{r: 0xFF, g: 0x00, b: 0xFF}
	for i := 0; i+3 < len(c.bits); i += 4 {
		c.bits[i+0], c.bits[i+1], c.bits[i+2], c.bits[i+3] = key.b, key.g, key.r, 255
	}
}

func scaled(value int, scale float64) int {
	return int(math.Round(float64(value) * scale))
}

// 格子色标与桌面页图例一致。单列格子优先保留完整名称。
func (c *fenceCanvas) drawLabel(box FenceBox, palette fencePalette, font uintptr, scale float64, dark bool) error {
	header := min(box.H, scaled(fenceHeaderPX, scale))
	if font == 0 || header < 6 || box.W < 24 {
		return nil
	}
	color := map[string]fenceColor{
		"shortcut": {44, 116, 233}, "folder": {218, 139, 18},
		"file": {10, 152, 120}, "system": {133, 98, 205},
	}[box.Kind]
	if dark {
		color = color.mix(palette.text, .28)
	}
	padding := min(scaled(fenceInsetPX, scale), box.W/12)
	left, right := box.X+padding, box.X+box.W-padding
	count := fmt.Sprint(box.Count)
	countW := scaled(13+8*len(count), scale)
	labelW := scaled(14*len([]rune(box.Title)), scale)
	if right-left >= labelW+countW+scaled(20, scale) {
		r := max(2, scaled(4, scale))
		c.disc(left+r, box.Y+header/2, r, color)
		left += scaled(15, scale)
	}
	if right-left >= labelW+countW+scaled(3, scale) {
		h := scaled(18, scale)
		bg := palette.header.mix(color, .16)
		c.panel(right-countW, box.Y+(header-h)/2, countW, h, h/2, 0, bg, bg, bg)
		c.drawText(count, right-countW, box.Y, countW, header, font, palette.text, 1)
		right -= countW + scaled(3, scale)
	}
	if !c.drawText(box.Title, left, box.Y, right-left, header, font, palette.text, 0) {
		return errors.New("写格子的标题失败")
	}
	return nil
}

func (a fenceColor) mix(b fenceColor, t float64) fenceColor {
	blend := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + .5) }
	return fenceColor{blend(a.r, b.r), blend(a.g, b.g), blend(a.b, b.b)}
}

// 外边缘必须保持色键干净。按扫描线求圆角，每行只计算一次颜色和左右端点。
func (c *fenceCanvas) panel(x, y, w, h, radius, header int, top, body, border fenceColor) {
	radius = min(radius, w/2, h/2)
	inset := func(d, r int) int {
		if d < 0 {
			return r
		}
		if d >= r || r <= 0 {
			return 0
		}
		delta := float64(r-d) - .5
		return r - int(math.Round(math.Sqrt(float64(r*r)-delta*delta)))
	}
	for py := max(0, y); py < min(c.height, y+h); py++ {
		row := py - y
		d := min(row, h-row-1)
		outer := inset(d, radius)
		inner := 1 + inset(d-1, radius-1)
		fill := top
		if row >= header {
			fade := min(1., float64(row-header)/float64(max(1, (h-header)/2)))
			if header > 0 {
				fade = .66 + .34*fade
			}
			fill = top.mix(body, fade)
		}
		for px := max(0, x+outer); px < min(c.width, x+w-outer); px++ {
			if d == 0 || px < x+inner || px >= x+w-inner {
				c.put(px, py, border)
			} else {
				c.put(px, py, fill)
			}
		}
	}
}

func (c *fenceCanvas) put(px, py int, color fenceColor) {
	i := (py*c.width + px) * 4
	c.bits[i+0], c.bits[i+1], c.bits[i+2] = color.b, color.g, color.r
}

// 表盘和天气符号只在面板内部做边缘混色，避免与窗口外的色键混色。
func (c *fenceCanvas) stroke(x1, y1, x2, y2, radius float64, ink fenceColor) {
	dx, dy := x2-x1, y2-y1
	length2 := dx*dx + dy*dy
	pad := int(math.Ceil(radius)) + 1
	for y := max(0, int(min(y1, y2))-pad); y < min(c.height, int(max(y1, y2))+pad+1); y++ {
		for x := max(0, int(min(x1, x2))-pad); x < min(c.width, int(max(x1, x2))+pad+1); x++ {
			a, b := float64(x)-x1, float64(y)-y1
			t := 0.
			if length2 > 0 {
				t = min(1., max(0., (a*dx+b*dy)/length2))
			}
			coverage := radius + .5 - math.Hypot(a-t*dx, b-t*dy)
			if coverage <= 0 {
				continue
			}
			i := (y*c.width + x) * 4
			bg := fenceColor{c.bits[i+2], c.bits[i+1], c.bits[i]}
			if bg.colorRef() == fenceKeyColor {
				continue
			}
			c.put(x, y, bg.mix(ink, min(1., coverage)))
		}
	}
}

func (c *fenceCanvas) disc(x, y, r int, color fenceColor) {
	c.stroke(float64(x), float64(y), float64(x), float64(y), float64(r), color)
}
