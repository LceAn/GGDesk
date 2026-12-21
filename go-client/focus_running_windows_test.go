//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

var (
	procCreateWindowExWForTest  = user32.NewProc("CreateWindowExW")
	procDestroyWindowForTest    = user32.NewProc("DestroyWindow")
	procGetModuleHandleWForTest = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	swMinimizeForTest  = 6
)

// createTestWindow 在本测试进程里建一扇真正的顶层窗口（带标题、可见），用来验证窗口查找和摆位。
// 整个测试锁在同一个 OS 线程上：窗口属于建它的那个线程，之后挪它（SetWindowPos）如果换了线程，
// 系统会等那个线程来处理消息——测试线程不跑消息循环，等到超时都不会醒。
func createTestWindow(t *testing.T, title string, visible bool) uintptr {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	class, _ := utf16Ptr("STATIC")
	caption, _ := utf16Ptr(title)
	instance, _, _ := procGetModuleHandleWForTest.Call(0, 0)
	style := uintptr(wsOverlappedWindow)
	if visible {
		style |= wsVisible
	}
	hwnd, _, callErr := procCreateWindowExWForTest.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(caption)),
		style, 10, 10, 240, 160, 0, 0, instance, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW: %v", callErr)
	}
	t.Cleanup(func() { procDestroyWindowForTest.Call(hwnd) })
	return hwnd
}

func utf16Ptr(value string) (*uint16, error) {
	return syscall.UTF16PtrFromString(value)
}

// 按进程路径找窗口：找得到本进程那扇带标题的可见窗口；藏起来的、没标题的、别的进程的都不算。
func TestFindProcessWindowFindsOwnVisibleTitledWindow(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	window := createTestWindow(t, "GGDesk 窗口查找测试", true)
	hidden := createTestWindow(t, "GGDesk 藏起来的窗口", false)
	if got := findProcessWindow(exe); got != window {
		t.Fatalf("findProcessWindow = %#x, want %#x（本进程那扇可见窗口）", got, window)
	}
	if isSummonableWindow(hidden) {
		t.Fatal("藏起来的窗口不该被叫到前台")
	}
	if !isSummonableWindow(window) {
		t.Fatal("带标题的可见顶层窗口应当可以被叫到前台")
	}
	if got := findProcessWindow(filepath.Join(t.TempDir(), "no-such-app.exe")); got != 0 {
		t.Fatalf("没有这个程序，却找到了窗口 %#x", got)
	}
	// 进程路径查得到、类名和标题也读得出来。
	if image := processImagePath(windowProcessID(window)); !strings.EqualFold(image, exe) {
		t.Fatalf("processImagePath = %q, want %q", image, exe)
	}
	if title := windowTitle(window); !strings.Contains(title, "窗口查找测试") {
		t.Fatalf("windowTitle = %q", title)
	}
	if windowClass(window) != "Static" {
		t.Fatalf("windowClass = %q", windowClass(window))
	}
}

// shortcutImagePath 决定一条快捷方式参不参与「切到窗口」：文件夹 / 网址 / 系统命令不参与，普通文件要真的存在。
func TestShortcutImagePath(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got := shortcutImagePath(Shortcut{SourceType: "custom", ExePath: exe}); got != exe {
		t.Fatalf("got %q, want %q", got, exe)
	}
	for _, s := range []Shortcut{
		{SourceType: "folder", ExePath: os.TempDir()},
		{SourceType: "url", ExePath: "https://example.com/"},
		{SourceType: "system", ExePath: "sys:lock"},
		{SourceType: "custom", ExePath: filepath.Join(t.TempDir(), "gone.exe")},
		{SourceType: "uwp", ExePath: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"},
		{SourceType: "custom"},
	} {
		if got := shortcutImagePath(s); got != "" {
			t.Fatalf("%+v: got %q, want empty", s, got)
		}
	}
}

// 叫到前台：最小化着的先恢复。
func TestActivateWindowRestoresMinimizedWindow(t *testing.T) {
	window := createTestWindow(t, "GGDesk 激活测试", true)
	procShowWindow.Call(window, swMinimizeForTest)
	if iconic, _, _ := procIsIconic.Call(window); iconic == 0 {
		t.Skip("最小化没有生效（会话里没有可交互的桌面？）")
	}
	activateWindow(window)
	if iconic, _, _ := procIsIconic.Call(window); iconic != 0 {
		t.Fatal("窗口还最小化着")
	}
}

// 唤出位置：remember 不动；center 挪到主屏工作区正中；最大化着的窗口不挪。
func TestPositionSummonedWindow(t *testing.T) {
	displays, known := displayAreas()
	if !known {
		t.Skip("拿不到显示器信息")
	}
	window := createTestWindow(t, "GGDesk 摆位测试", true)
	start := windowRectValue(window)
	positionSummonedWindow(window, popupRemember)
	if after := windowRectValue(window); after != start {
		t.Fatalf("remember 不该挪窗口：%+v → %+v", start, after)
	}
	positionSummonedWindow(window, popupCenter)
	after := windowRectValue(window)
	wantX, wantY, ok := popupWindowPosition(popupCenter, 0, 0, start.width(), start.height(), displays)
	if !ok {
		t.Fatal("displays are known")
	}
	if int(after.left) != wantX || int(after.top) != wantY {
		t.Fatalf("moved to %+v, want %+d+%+d", after, wantX, wantY)
	}
	// 大小没变。
	if after.width() != start.width() || after.height() != start.height() {
		t.Fatalf("size changed: %+v → %+v", start, after)
	}
}
