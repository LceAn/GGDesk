//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func init() {
	listOpenWindows = listSummonableWindows
	activateOpenWindow = switchToWindow
}

// maxOpenWindows 是「切换窗口」列表的上限：开得再多，一屏也看不过来。
const maxOpenWindows = 200

// openWindowCollector 是 EnumWindows 的收集状态。
type openWindowCollector struct {
	selfPID uint32 // GGDesk 自己的进程：自己的窗口不列
	windows []OpenWindow
}

// firstChildSearch 找一扇窗口里第一个符合条件的孩子窗口。
type firstChildSearch struct {
	found uintptr
}

// collectOpenWindowsCallback 枚举顶层窗口（Z 序，最靠前的先来），收集可以切过去的窗口。
// 和 findWindowCallback 一样：回调的形参必须正好两个。
var collectOpenWindowsCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*openWindowCollector)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if len(state.windows) >= maxOpenWindows {
		return 0
	}
	pid := windowProcessID(hwnd)
	// GGDesk 自己的窗口（主窗口、托盘窗口、回复窗口）都不列。
	if pid == 0 || pid == state.selfPID || !isSummonableWindow(hwnd) {
		return 1
	}
	image := processImagePath(pid)
	// 商店应用：顶层窗口是 ApplicationFrameHost 的画框，真正的程序是它里面的子窗口所属的进程。
	if strings.EqualFold(filepath.Base(image), appFrameHostExe) {
		child := firstChildSearch{}
		procEnumChildWindows.Call(hwnd, firstCoreWindowCallback, uintptr(unsafe.Pointer(&child)))
		image = ""
		if child.found != 0 {
			image = processImagePath(windowProcessID(child.found))
		}
	}
	state.windows = append(state.windows, OpenWindow{Title: windowTitle(hwnd), Exe: image, Hwnd: int64(hwnd)})
	return 1
})

// firstCoreWindowCallback 在商店应用的画框窗口里找第一个 CoreWindow。
var firstCoreWindowCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*firstChildSearch)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if windowClass(hwnd) == uwpCoreWindow {
		state.found = hwnd
		return 0
	}
	return 1
})

// listSummonableWindows 返回当前可以切过去的窗口：看得见、有标题、没有所有者、不是工具窗口、
// 不在别的虚拟桌面上——和 Alt+Tab 的条件一致。
func listSummonableWindows() []OpenWindow {
	state := openWindowCollector{selfPID: windows.GetCurrentProcessId(), windows: []OpenWindow{}}
	procEnumWindows.Call(collectOpenWindowsCallback, uintptr(unsafe.Pointer(&state)))
	return state.windows
}

// switchToWindow 把一扇窗口叫到前台；它已经关了或现在不能切过去时给出原因。
func switchToWindow(hwnd int64) error {
	if hwnd <= 0 || !isSummonableWindow(uintptr(hwnd)) {
		return errors.New("这个窗口已经关闭，或者现在不能切换过去")
	}
	if !activateWindow(uintptr(hwnd)) {
		return errors.New("系统没有允许切换到这个窗口")
	}
	return nil
}
