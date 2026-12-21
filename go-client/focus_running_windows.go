//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 「已运行则切到窗口」：再点一次已经在运行的程序时，不再开第二个实例，而是把它已有的窗口叫到前台
// （Raycast、Keypirinha 等启动器的做法）。默认关闭：有些程序（编辑器、终端、模拟器）本来就允许开多个实例，
// 关着的时候行为和从前完全一样。
//
// 怎么认窗口：按进程的可执行文件路径找。文件夹、网页、系统命令不参与——资源管理器的所有窗口都是同一个进程，
// 按「哪个窗口」分不清；商店应用（UWP）的顶层窗口属于 ApplicationFrameHost，要去它的子窗口里找真正的进程。

var (
	procEnumWindows           = user32.NewProc("EnumWindows")
	procEnumChildWindows      = user32.NewProc("EnumChildWindows")
	procGetClassName          = user32.NewProc("GetClassNameW")
	procGetWindowTextW        = user32.NewProc("GetWindowTextW")
	procGetWindow             = user32.NewProc("GetWindow")
	procGetWindowLongPtrW     = user32.NewProc("GetWindowLongPtrW")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procGetWindowPlacement    = user32.NewProc("GetWindowPlacement")
	procKeybdEvent            = user32.NewProc("keybd_event")
	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	// GWL_EXSTYLE 是负数下标。写成变量而不是常量：转 uintptr 时要按运行期转换表示负数，常量转换会在编译期报溢出。
	gwlExStyle = -20
)

const (
	gwOwner         = 4    // GW_OWNER
	wsExToolWindow  = 0x80 // WS_EX_TOOLWINDOW：工具窗口不在任务栏和 Alt+Tab 里，不该被叫到前台
	wsExNoActivate  = 0x08000000
	dwmwaCloaked    = 14   // DWMWA_CLOAKED：虚拟桌面之外的窗口是「被遮蔽」的
	swShowMaximized = 3    // SW_SHOWMAXIMIZED
	swpNoSize       = 0x01 // SWP_NOSIZE
	swpNoZOrder     = 0x04 // SWP_NOZORDER
	vkMenu          = 0x12 // VK_MENU
	keyeventfKeyup  = 0x02 // KEYEVENTF_KEYUP
	uwpCoreWindow   = "Windows.UI.Core.CoreWindow"
	appFrameHostExe = "ApplicationFrameHost.exe"
	maxWindowTitle  = 512
	maxWindowClass  = 256
)

type pointValue struct{ X, Y int32 }

type windowPlacement struct {
	Length         uint32
	Flags          uint32
	ShowCommand    uint32
	MinPosition    pointValue
	MaxPosition    pointValue
	NormalPosition rectValue
}

// windowSearch 是 EnumWindows 的查找状态。
type windowSearch struct {
	imagePath string  // 要找的可执行文件完整路径（小写）
	self      uintptr // GGDesk 自己的主窗口，永远不选
	match     uintptr
}

// windowProcessID 返回窗口所属进程的 ID；拿不到时为 0。
// GetWindowThreadProcessId 的返回值是线程 ID，进程 ID 要从第二个参数带出来。
func windowProcessID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// processImagePath 返回进程的可执行文件完整路径；进程已经退出或没权限时返回空串。
func processImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	buffer := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

func windowClass(hwnd uintptr) string {
	buffer := make([]uint16, maxWindowClass)
	n, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return windows.UTF16ToString(buffer[:n])
}

func windowTitle(hwnd uintptr) string {
	buffer := make([]uint16, maxWindowTitle)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return strings.TrimSpace(windows.UTF16ToString(buffer[:n]))
}

// isSummonableWindow 判断一扇顶层窗口该不该被叫到前台：看得见、有标题、没有所有者、不是工具窗口、
// 不在别的虚拟桌面上（被遮蔽）。和 Alt+Tab 列窗口的条件一致。
func isSummonableWindow(hwnd uintptr) bool {
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return false
	}
	if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner != 0 {
		return false
	}
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle))
	if uintptr(style)&(wsExToolWindow|wsExNoActivate) != 0 {
		return false
	}
	var cloaked uint32
	if hr, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked)); hr == 0 && cloaked != 0 {
		return false
	}
	return windowTitle(hwnd) != ""
}

// findWindowCallback 枚举顶层窗口（按 Z 序，最靠前的先来），找到第一扇属于目标程序的就停。
// EnumWindowsProc 只有两个参数（hwnd、lParam），回调的形参必须正好两个：多写的形参会占着
// lParam 的位置，真正带着查找状态的那个就成了寄存器里的残值。
// syscall.NewCallback 的回调总数有上限，只在包初始化时注册一次。
var findWindowCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*windowSearch)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if hwnd == state.self || !isSummonableWindow(hwnd) {
		return 1
	}
	image := processImagePath(windowProcessID(hwnd))
	if image == "" {
		return 1
	}
	// 商店应用：顶层窗口是 ApplicationFrameHost 的画框，真正的窗口是它里面那个子窗口，属于应用自己的进程。
	if strings.EqualFold(filepath.Base(image), appFrameHostExe) {
		child := windowSearch{imagePath: state.imagePath}
		procEnumChildWindows.Call(hwnd, findCoreWindowCallback, uintptr(unsafe.Pointer(&child)))
		if child.match == 0 {
			return 1
		}
		state.match = hwnd
		return 0
	}
	if strings.EqualFold(image, state.imagePath) {
		state.match = hwnd
		return 0
	}
	return 1
})

// findCoreWindowCallback 在商店应用的画框窗口里找属于目标进程的 CoreWindow。
var findCoreWindowCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*windowSearch)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if windowClass(hwnd) == uwpCoreWindow && strings.EqualFold(processImagePath(windowProcessID(hwnd)), state.imagePath) {
		state.match = hwnd
		return 0
	}
	return 1
})

// findProcessWindow 返回 imagePath 这个程序最靠前的顶层窗口；没有则为 0。
func findProcessWindow(imagePath string) uintptr {
	state := windowSearch{imagePath: strings.ToLower(imagePath), self: findGGDeskWindow()}
	procEnumWindows.Call(findWindowCallback, uintptr(unsafe.Pointer(&state)))
	runtime.KeepAlive(&state)
	return state.match
}

// activateWindow 把窗口叫到前台：最小化着的先恢复。返回系统是否接受了前台切换。
func activateWindow(hwnd uintptr) bool {
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	if foreground, _, _ := procSetForegroundWindow.Call(hwnd); foreground != 0 {
		return true
	}
	// 系统不肯把前台交出来时（比如是从热键线程叫的、自己并不在前台）：点一下 Alt 再试一次，
	// 这是绕过前台锁的通行做法；只在第一次失败后才用。
	procKeybdEvent.Call(vkMenu, 0, 0, 0)
	procKeybdEvent.Call(vkMenu, 0, keyeventfKeyup, 0)
	foreground, _, _ := procSetForegroundWindow.Call(hwnd)
	return foreground != 0
}

// shortcutImagePath 返回一条快捷方式对应的可执行文件：不参与「切到窗口」的类型返回空串。
func shortcutImagePath(s Shortcut) string {
	switch s.SourceType {
	case "folder", "url", "system":
		return ""
	}
	target := strings.TrimSpace(s.ExePath)
	if target == "" {
		target = strings.TrimSpace(s.LnkPath)
	}
	if target == "" || !looksLikeFilesystemPath(target) {
		return "" // 应用列表条目、环境变量形态之外的写法：交给常规启动
	}
	if expanded, err := expandTargetPath(target); err == nil && expanded != "" {
		target = expanded
	}
	if strings.EqualFold(filepath.Ext(target), ".lnk") {
		target = resolveShortcutsBatch([]string{target})[0]
		if target == "" {
			return ""
		}
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		return ""
	}
	return target
}

// focusExistingWindow 如果这条快捷方式的程序已经开着窗口，就把它叫到前台并返回 true；否则 false，照常启动。
func focusExistingWindow(s Shortcut) bool {
	image := shortcutImagePath(s)
	if image == "" {
		return false
	}
	hwnd := findProcessWindow(image)
	if hwnd == 0 {
		return false
	}
	return activateWindow(hwnd)
}

// 唤出位置：热键 / 托盘图标把窗口从后台叫出来时，按设置决定落在哪块屏。

type cursorPoint struct{ X, Y int32 }

// windowRectValue 返回窗口在虚拟桌面上的位置与大小。
func windowRectValue(hwnd uintptr) rectValue {
	var rect rectValue
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	return rect
}

func cursorPosition() cursorPoint {
	var point cursorPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&point)))
	return point
}

func windowMaximized(hwnd uintptr) bool {
	var placement windowPlacement
	placement.Length = uint32(unsafe.Sizeof(placement))
	if ret, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&placement))); ret == 0 {
		return false
	}
	return placement.ShowCommand == swShowMaximized
}

// positionSummonedWindow 按设置把刚叫出来的窗口挪到鼠标所在屏 / 主屏的正中（remember 不动）。
func positionSummonedWindow(hwnd uintptr, position string) {
	if hwnd == 0 || position == popupRemember || windowMaximized(hwnd) {
		return
	}
	displays, known := displayAreas()
	if !known {
		return
	}
	rect := windowRectValue(hwnd)
	cursor := cursorPosition()
	x, y, ok := popupWindowPosition(position, int(cursor.X), int(cursor.Y), rect.width(), rect.height(), displays)
	if !ok {
		return
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder)
}
