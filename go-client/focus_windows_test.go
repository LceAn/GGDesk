//go:build windows

package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// 建窗口用的 CreateWindowExW / DestroyWindow / DefWindowProcW / GetModuleHandleW 在 tray_windows.go 里已经声明，这里只补测试自己要用的两个。
var (
	procSetFocus         = user32.NewProc("SetFocus")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
)

type wndClassExStruct struct {
	Size, Style        uint32
	WndProc            uintptr
	ClsExtra, WndExtra int32
	Instance           uintptr
	Icon               uintptr
	Cursor             uintptr
	Background         uintptr
	MenuName           *uint16
	ClassName          *uint16
	SmallIcon          uintptr
}

func testWndProcFn(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return ret
}

// 焦点守卫必须分得清"主窗口自己攥着焦点"和"焦点在子窗口上"，
// 否则 ensureWebViewFocus 要么永远不补焦点，要么每次唤出都重复抢。
func TestWebViewFocusedGuard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	instance, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("GGDeskFocusGuardTest")
	class := wndClassExStruct{
		Size:      uint32(unsafe.Sizeof(wndClassExStruct{})),
		WndProc:   syscall.NewCallback(testWndProcFn),
		Instance:  instance,
		ClassName: className,
	}
	if ret, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); ret == 0 {
		t.Fatalf("RegisterClassExW: %v", err)
	}
	// 屏幕外放一个 1x1 的可见窗口，避免焦点测试受窗口可见性影响。
	const wsVisible = 0x10000000
	offscreen := int64(-3000)
	parent, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), 0, wsVisible,
		uintptr(offscreen), uintptr(offscreen), 1, 1, 0, 0, instance, 0)
	if parent == 0 {
		t.Fatalf("CreateWindowExW parent: %v", err)
	}
	defer procDestroyWindow.Call(parent)
	staticClass, _ := syscall.UTF16PtrFromString("STATIC")
	const wsChild = 0x40000000
	child, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(staticClass)), 0, wsChild|wsVisible,
		0, 0, 1, 1, parent, 0, instance, 0)
	if child == 0 {
		t.Fatalf("CreateWindowExW child: %v", err)
	}

	procSetFocus.Call(parent)
	if webViewFocused(parent) {
		t.Fatal("焦点在主窗口上时不应判定为 WebView 已聚焦")
	}
	procSetFocus.Call(child)
	if !webViewFocused(parent) {
		t.Fatal("焦点在子窗口上时应判定为 WebView 已聚焦")
	}
	procSetFocus.Call(0)
	if webViewFocused(parent) {
		t.Fatal("没有焦点时不应判定为 WebView 已聚焦")
	}
}
