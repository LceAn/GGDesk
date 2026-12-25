//go:build windows

package main

import (
	"context"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 托盘图标。Wails v2 没有托盘接口，这里用 Shell_NotifyIconW 自己做：
// 在一条独立的、锁定 OS 线程的 goroutine 上建一个只收消息的隐藏窗口，
// 鼠标点托盘图标的回调都发到这个窗口——左键叫出主窗口，右键弹菜单（显示 / 退出）。
// 收进托盘、隐藏到后台、开机后台待命时，窗口在任务栏上没有位置，托盘图标是唯一看得见的入口。

var (
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procRegisterClassW         = user32.NewProc("RegisterClassW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
)

const (
	nimAdd    = 0x00
	nimModify = 0x01
	nimDelete = 0x02

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04

	wmTrayCallback = 0x0400 + 19 // WM_APP+19：托盘图标的鼠标消息，lParam 是具体的鼠标消息
	wmTrayMenu     = 0x0400 + 20 // 线程消息：该弹菜单了
	wmTrayStop     = 0x0400 + 21 // 线程退出前让托盘窗口销毁

	wmDestroy       = 0x0002
	wmNull          = 0x0000
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B

	mfString    = 0x0000
	mfSeparator = 0x0800
	mfChecked   = 0x0008

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmBottomAlign = 0x0020

	smCxSmIcon = 49 // SM_CXSMICON：任务栏小图标的边长

	trayIconID      = 1
	trayCmdShow     = 1
	trayCmdExit     = 2
	trayCmdPause    = 3
	trayCmdSettings = 4
	trayCmdDesktop  = 5

	trayTooltip = "GGDesk\n左键显示主窗口，右键打开菜单"
)

var (
	trayWindowClassName = syscall.StringToUTF16Ptr("GGDeskTrayWindow")
	trayWindowText      = syscall.StringToUTF16Ptr("GGDesk 托盘")
	trayMenuShow        = syscall.StringToUTF16Ptr("显示主窗口")
	trayMenuExit        = syscall.StringToUTF16Ptr("退出 GGDesk")
	trayMenuPause       = syscall.StringToUTF16Ptr("暂停全部热键")
	trayMenuSettings    = syscall.StringToUTF16Ptr("设置")
	trayMenuDesktop     = syscall.StringToUTF16Ptr("桌面格子")

	// trayTaskbarCreated 是资源管理器重启后系统广播的消息：收到就得把托盘图标补回去。
	trayTaskbarCreated = registerTrayTaskbarMessage()

	// currentTray 指向正在跑的那一个；窗口过程是包级的回调，只能从这里找到服务本身。
	currentTray *trayService
)

func registerTrayTaskbarMessage() uint32 {
	name, err := syscall.UTF16PtrFromString("TaskbarCreated")
	if err != nil {
		return 0
	}
	ret, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(name)))
	return uint32(ret)
}

type wndClassW struct {
	style       uint32
	windowProc  uintptr
	classExtra  int32
	windowExtra int32
	instance    uintptr
	icon        uintptr
	cursor      uintptr
	background  uintptr
	menuName    *uint16
	className   *uint16
}

// notifyIconDataW 是 Win32 的 NOTIFYICONDATAW（只用到前面的字段，后面的一并留出位置）。
type notifyIconDataW struct {
	size             uint32
	window           uintptr
	id               uint32
	flags            uint32
	callback         uint32
	icon             uintptr
	tooltip          [128]uint16
	state            uint32
	stateMask        uint32
	info             [256]uint16
	timeoutOrVersion uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guidItem         [16]byte
	balloonIcon      uintptr
}

type pointStruct struct {
	X, Y int32
}

// trayWindowProc 是托盘窗口的窗口过程。syscall.NewCallback 的回调总数有上限，只在包初始化时注册一次。
var trayWindowProc = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTrayCallback:
		if currentTray == nil {
			return 0
		}
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			currentTray.show(hwnd)
		case wmRButtonUp, wmContextMenu:
			// 弹菜单会跑一段嵌套的消息循环，放到线程自己的消息循环里做，不嵌在窗口过程里面。
			tid, _, _ := procGetCurrentThreadID.Call()
			procPostThreadMessageW.Call(tid, wmTrayMenu, 0, 0)
		}
		return 0
	case wmTrayStop:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if currentTray != nil {
			currentTray.removeIcon(hwnd)
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	if trayTaskbarCreated != 0 && message == trayTaskbarCreated && currentTray != nil {
		currentTray.addIcon(hwnd)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
})

type trayService struct {
	mu      sync.Mutex
	started bool
	hwnd    uintptr
	ready   chan struct{}
	done    chan struct{}
	icon    uintptr
	ctx     context.Context
	added   bool // 托盘图标加上了没有（资源管理器没在跑时加不上）

	// loadIcon 取托盘图标（默认取程序自己的图标），测试里可以换成别的。
	loadIcon func() uintptr

	// onExit 是菜单里「退出 GGDesk」的动作，由 App 提供（先立「明确要退出」的记号再退出）；没设时直接退出。
	onExit func()

	// 以下几个由 App 提供；没设时菜单里不出现对应的那一项。
	// paused 报告热键此刻是不是被手动停着（菜单项打勾用），togglePause 在暂停 / 恢复之间切换，
	// onSettings 是菜单里的「设置」，onDesktop 是「桌面格子」（叫出窗口直接进桌面页）。
	paused      func() bool
	togglePause func()
	onSettings  func()
	onDesktop   func()

	// summonPosition 读「唤出位置」设置，左键点图标叫出窗口时用。
	summonPosition func() string
}

func (t *trayService) start(ctx context.Context) {
	t.mu.Lock()
	if t.started {
		t.mu.Unlock()
		return
	}
	t.started = true
	t.ctx = ctx
	t.ready, t.done = make(chan struct{}), make(chan struct{})
	if t.loadIcon == nil {
		t.loadIcon = trayAppIcon
	}
	ready, done := t.ready, t.done
	t.mu.Unlock()
	currentTray = t

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		instance, _, _ := procGetModuleHandleW.Call(0, 0)
		class := wndClassW{windowProc: trayWindowProc, instance: instance, className: trayWindowClassName}
		// 类已经注册过（同一个进程里起停了两次）会返回 0，不影响后面建窗口。
		procRegisterClassW.Call(uintptr(unsafe.Pointer(&class)))
		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(trayWindowClassName)),
			uintptr(unsafe.Pointer(trayWindowText)),
			0, // WS_OVERLAPPED：从不显示，只收消息
			0, 0, 0, 0,
			0, 0,
			instance,
			0,
		)
		if hwnd == 0 {
			// 建不出窗口就没有托盘，程序照常运行。
			close(ready)
			return
		}
		t.mu.Lock()
		t.hwnd = hwnd
		t.mu.Unlock()
		t.addIcon(hwnd)
		close(ready)

		var msg msgStruct
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			switch {
			case msg.hwnd != 0:
				procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
			case msg.message == wmTrayMenu:
				t.popupMenu(hwnd)
			}
		}
		// 正常退出时窗口过程里已经删过图标；走到这里再删一次是无害的保险。
		t.removeIcon(hwnd)
		t.mu.Lock()
		icon := t.icon
		t.icon = 0
		t.mu.Unlock()
		if icon != 0 {
			procDestroyIcon.Call(icon)
		}
	}()
}

// stop 让托盘线程删掉图标、销毁窗口，并等它做完：进程随后就被直接结束，不等的话托盘里会留下一个幽灵图标。
func (t *trayService) stop() {
	t.mu.Lock()
	started, ready, done := t.started, t.ready, t.done
	t.mu.Unlock()
	if !started || ready == nil {
		return
	}
	select {
	case <-ready:
	case <-time.After(500 * time.Millisecond):
		return
	}
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}
	procPostMessageW.Call(hwnd, wmTrayStop, 0, 0)
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (t *trayService) addIcon(hwnd uintptr) {
	t.mu.Lock()
	if t.icon == 0 {
		t.icon = t.loadIcon()
	}
	icon := t.icon
	t.mu.Unlock()
	var data notifyIconDataW
	data.size = uint32(unsafe.Sizeof(data))
	data.window, data.id = hwnd, trayIconID
	data.flags = nifMessage | nifIcon | nifTip
	data.callback = wmTrayCallback
	data.icon = icon
	copy(data.tooltip[:], syscall.StringToUTF16(trayTooltip))
	added, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&data)))
	if added == 0 {
		// 资源管理器重启后它可能还记着这一项，加不上就改成更新。
		added, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data)))
	}
	t.mu.Lock()
	t.added = added != 0
	t.mu.Unlock()
}

func (t *trayService) removeIcon(hwnd uintptr) {
	var data notifyIconDataW
	data.size = uint32(unsafe.Sizeof(data))
	data.window, data.id = hwnd, trayIconID
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

// show 左键点托盘图标、或菜单里的「显示主窗口」。
func (t *trayService) show(trayHwnd uintptr) {
	t.mu.Lock()
	ctx := t.ctx
	t.mu.Unlock()
	if ctx == nil {
		return
	}
	// 刚点过自己的托盘图标，先让托盘窗口进前台，系统才肯把前台交给主窗口。
	procSetForegroundWindow.Call(trayHwnd)
	position := ""
	if t.summonPosition != nil {
		position = t.summonPosition()
	}
	showMainWindow(ctx, position)
}

// settings 菜单里的「设置」。
func (t *trayService) settings() {
	if t.onSettings != nil {
		t.onSettings()
	}
}

// desktop 菜单里的「桌面格子」。
func (t *trayService) desktop() {
	if t.onDesktop != nil {
		t.onDesktop()
	}
}

// toggleHotkeys 菜单里的「暂停全部热键」：在暂停 / 恢复之间切换。
func (t *trayService) toggleHotkeys() {
	if t.togglePause != nil {
		t.togglePause()
	}
}

// exit 菜单里的「退出 GGDesk」：先存窗口几何，再收尾、结束进程。
// 选了「最小化到托盘」时别的关闭请求会被改成收进托盘（见 App.beforeClose），所以这一条要表明自己是要退出。
func (t *trayService) exit() {
	if t.onExit != nil {
		t.onExit()
		return
	}
	t.mu.Lock()
	ctx := t.ctx
	t.mu.Unlock()
	if ctx == nil {
		return
	}
	wailsruntime.Quit(ctx)
}

// buildTrayMenu 按当前状态拼出托盘菜单：显示主窗口 / 暂停全部热键（停着时打勾）/ 桌面格子 / 设置 / 分隔线 / 退出 GGDesk。
func (t *trayService) buildTrayMenu() uintptr {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	procAppendMenuW.Call(menu, mfString, trayCmdShow, uintptr(unsafe.Pointer(trayMenuShow)))
	if t.paused != nil && t.togglePause != nil {
		pauseFlags := uintptr(mfString)
		if t.paused() {
			pauseFlags |= mfChecked
		}
		procAppendMenuW.Call(menu, pauseFlags, trayCmdPause, uintptr(unsafe.Pointer(trayMenuPause)))
	}
	if t.onDesktop != nil {
		procAppendMenuW.Call(menu, mfString, trayCmdDesktop, uintptr(unsafe.Pointer(trayMenuDesktop)))
	}
	if t.onSettings != nil {
		procAppendMenuW.Call(menu, mfString, trayCmdSettings, uintptr(unsafe.Pointer(trayMenuSettings)))
	}
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, trayCmdExit, uintptr(unsafe.Pointer(trayMenuExit)))
	return menu
}

// popupMenu 在鼠标位置弹出托盘菜单。在托盘线程的消息循环里调用，不在窗口过程里。
func (t *trayService) popupMenu(hwnd uintptr) {
	menu := t.buildTrayMenu()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	// 菜单弹出前必须让自己的窗口进前台，否则点别处菜单不会消失。
	procSetForegroundWindow.Call(hwnd)
	var cursor pointStruct
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	cmd, _, _ := procTrackPopupMenu.Call(menu,
		tpmRightButton|tpmReturnCmd|tpmBottomAlign,
		uintptr(int32(cursor.X)), uintptr(int32(cursor.Y)),
		0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	t.runTrayCommand(hwnd, cmd)
}

// runTrayCommand 执行托盘菜单里选中的那一条（TrackPopupMenu 的返回值）；没选或者选了分隔线时什么都不做。
func (t *trayService) runTrayCommand(hwnd, cmd uintptr) {
	switch cmd {
	case trayCmdShow:
		t.show(hwnd)
	case trayCmdPause:
		t.toggleHotkeys()
	case trayCmdDesktop:
		t.desktop()
	case trayCmdSettings:
		t.settings()
	case trayCmdExit:
		t.exit()
	}
}

// trayIconSize 是任务栏小图标的边长，跟着系统缩放走。
func trayIconSize() int {
	if ret, _, _ := procGetSystemMetrics.Call(smCxSmIcon); ret > 0 && ret < 256 {
		return int(ret)
	}
	return 16
}

// trayAppIcon 取程序自己的图标，尺寸跟着任务栏的小图标走（100% 缩放是 16 px）。
func trayAppIcon() uintptr {
	exe, err := os.Executable()
	if err != nil {
		return 0
	}
	return defExtractIcon(exe, 0, trayIconSize())
}
