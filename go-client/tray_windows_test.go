//go:build windows

package main

import (
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	procLoadIconW = user32.NewProc("LoadIconW")
	procIsWindow  = user32.NewProc("IsWindow")
)

const idiApplication = 32512

// TestTrayStartsAddsIconAndStopsCleanly 托盘线程起来后真的向系统登记了图标；stop 之后窗口销毁、线程退出，
// 再停一次也无害。图标在托盘里只停留几十毫秒。
func TestTrayStartsAddsIconAndStopsCleanly(t *testing.T) {
	tray := &trayService{loadIcon: func() uintptr {
		// 测试程序没有自己的图标资源，借系统的默认程序图标（共享句柄，不用销毁）。
		icon, _, _ := procLoadIconW.Call(0, idiApplication)
		return icon
	}}
	tray.start(nil)
	select {
	case <-tray.ready:
	case <-time.After(3 * time.Second):
		t.Fatal("托盘线程没有起来")
	}
	t.Cleanup(tray.stop)
	hwnd := tray.hwnd
	if hwnd == 0 || !tray.added {
		t.Skipf("托盘不可用（资源管理器没在跑？）：hwnd=%#x added=%v", hwnd, tray.added)
	}
	class, err := syscall.UTF16PtrFromString("GGDeskTrayWindow")
	if err != nil {
		t.Fatal(err)
	}
	if found, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0); found != hwnd {
		t.Fatalf("FindWindowW = %#x, want the tray window %#x", found, hwnd)
	}

	tray.stop()
	select {
	case <-tray.done:
	case <-time.After(3 * time.Second):
		t.Fatal("托盘线程没有退出")
	}
	// 只看自己这扇窗口在不在：按类名找会找到同时开着的另一个 GGDesk（沙箱实例）的托盘窗口。
	if alive, _, _ := procIsWindow.Call(hwnd); alive != 0 {
		t.Fatalf("托盘窗口还在：%#x", hwnd)
	}
	tray.stop()
}

// TestTrayExitHandsOffToTheApp 菜单里的「退出 GGDesk」交给 App 去做（它要表明这次是明确要退出）；
// App 没接手时才由托盘服务自己退出。
func TestTrayExitHandsOffToTheApp(t *testing.T) {
	handedOff := false
	tray := &trayService{onExit: func() { handedOff = true }}
	tray.exit()
	if !handedOff {
		t.Fatal("the tray exit must go through the App's handler")
	}
	// 没接手、也没有上下文：什么都不发生，也不崩。
	(&trayService{}).exit()
}

var (
	procGetMenuItemCount = user32.NewProc("GetMenuItemCount")
	procGetMenuStringW   = user32.NewProc("GetMenuStringW")
	procGetMenuState     = user32.NewProc("GetMenuState")
)

const mfByPosition = 0x0400

// trayMenuItems 读出一个弹出菜单里的每一项：分隔线记成 "-"，打勾的项前面加 "*"。
func trayMenuItems(menu uintptr) []string {
	count, _, _ := procGetMenuItemCount.Call(menu)
	items := make([]string, 0, count)
	for pos := 0; pos < int(count); pos++ {
		state, _, _ := procGetMenuState.Call(menu, uintptr(pos), mfByPosition)
		if state&mfSeparator != 0 {
			items = append(items, "-")
			continue
		}
		buffer := make([]uint16, 64)
		procGetMenuStringW.Call(menu, uintptr(pos), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), mfByPosition)
		text := syscall.UTF16ToString(buffer)
		if state&mfChecked != 0 {
			text = "*" + text
		}
		items = append(items, text)
	}
	return items
}

// TestTrayMenuListsShowPauseSettingsExit 托盘菜单的条目和顺序；「暂停全部热键」在停着的时候打勾；
// 没接上暂停 / 桌面格子 / 设置的回调时就不出对应的那几项。
func TestTrayMenuListsShowPauseSettingsExit(t *testing.T) {
	paused := false
	tray := &trayService{
		paused:      func() bool { return paused },
		togglePause: func() {},
		onDesktop:   func() {},
		onSettings:  func() {},
	}
	menu := tray.buildTrayMenu()
	if menu == 0 {
		t.Fatal("CreatePopupMenu 失败")
	}
	want := []string{"显示主窗口", "暂停全部热键", "桌面格子", "设置", "-", "退出 GGDesk"}
	if got := trayMenuItems(menu); !slices.Equal(got, want) {
		t.Fatalf("menu = %v, want %v", got, want)
	}
	procDestroyMenu.Call(menu)

	paused = true
	menu = tray.buildTrayMenu()
	want = []string{"显示主窗口", "*暂停全部热键", "桌面格子", "设置", "-", "退出 GGDesk"}
	if got := trayMenuItems(menu); !slices.Equal(got, want) {
		t.Fatalf("paused menu = %v, want %v", got, want)
	}
	procDestroyMenu.Call(menu)

	menu = (&trayService{onSettings: func() {}}).buildTrayMenu()
	want = []string{"显示主窗口", "设置", "-", "退出 GGDesk"}
	if got := trayMenuItems(menu); !slices.Equal(got, want) {
		t.Fatalf("menu without the desktop hook = %v, want %v", got, want)
	}
	procDestroyMenu.Call(menu)

	menu = (&trayService{}).buildTrayMenu()
	want = []string{"显示主窗口", "-", "退出 GGDesk"}
	if got := trayMenuItems(menu); !slices.Equal(got, want) {
		t.Fatalf("bare menu = %v, want %v", got, want)
	}
	procDestroyMenu.Call(menu)
}

// TestTrayCommandsReachTheirHandlers 菜单里选中的命令各自走到对应的处理函数；
// 没接上回调的、没选中的，什么都不做也不崩。
func TestTrayCommandsReachTheirHandlers(t *testing.T) {
	paused := false
	var handled []string
	tray := &trayService{
		paused:      func() bool { return paused },
		togglePause: func() { paused = !paused },
		onDesktop:   func() { handled = append(handled, "desktop") },
		onSettings:  func() { handled = append(handled, "settings") },
		onExit:      func() { handled = append(handled, "exit") },
	}
	tray.runTrayCommand(0, trayCmdPause)
	if !paused {
		t.Fatal("「暂停全部热键」应当切到暂停")
	}
	tray.runTrayCommand(0, trayCmdDesktop)
	tray.runTrayCommand(0, trayCmdSettings)
	tray.runTrayCommand(0, trayCmdPause)
	tray.runTrayCommand(0, trayCmdExit)
	tray.runTrayCommand(0, 0)
	if paused || !slices.Equal(handled, []string{"desktop", "settings", "exit"}) {
		t.Fatalf("paused = %v, handled = %v", paused, handled)
	}
	bare := &trayService{}
	bare.runTrayCommand(0, trayCmdShow)
	bare.runTrayCommand(0, trayCmdPause)
	bare.runTrayCommand(0, trayCmdDesktop)
	bare.runTrayCommand(0, trayCmdSettings)
	bare.runTrayCommand(0, trayCmdExit)
}
