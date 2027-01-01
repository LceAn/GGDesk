//go:build windows

package main

import (
	"os"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 列出可以切过去的窗口：别的进程的可见、带标题的窗口在列表里（标题、程序路径、句柄都对），
// GGDesk 自己的窗口不在——按进程号排除。
func TestListSummonableWindowsSkipsOwnWindows(t *testing.T) {
	window := createTestWindow(t, "GGDesk 切换窗口测试", true)
	hidden := createTestWindow(t, "GGDesk 切换窗口藏起来的", false)

	// 把自己当成别的进程（进程号填 0）：收集器应当列出那扇可见窗口，藏起来的不列。
	state := openWindowCollector{windows: []OpenWindow{}}
	procEnumWindows.Call(collectOpenWindowsCallback, uintptr(unsafe.Pointer(&state)))
	var found *OpenWindow
	for i := range state.windows {
		if state.windows[i].Hwnd == int64(hidden) {
			t.Fatal("藏起来的窗口不该出现在切换列表里")
		}
		if state.windows[i].Hwnd == int64(window) {
			found = &state.windows[i]
		}
	}
	if found == nil {
		t.Fatalf("本进程那扇可见窗口 %#x 不在收集结果里（共 %d 扇）", window, len(state.windows))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if found.Title != "GGDesk 切换窗口测试" || !strings.EqualFold(found.Exe, exe) {
		t.Fatalf("found = %+v, want 标题「GGDesk 切换窗口测试」、程序 %s", *found, exe)
	}
	// 真实调用按自己的进程号排除：自己的窗口不在列表里。
	for _, item := range listSummonableWindows() {
		if item.Hwnd == int64(window) || item.Hwnd == int64(hidden) {
			t.Fatalf("自己的窗口出现在切换列表里：%+v", item)
		}
		if item.Title == "" {
			t.Fatalf("没有标题的窗口不该出现：%+v", item)
		}
	}
}

// 切换到某个窗口：已经关了的、藏起来的、没法切过去的都给出原因，不崩。
func TestSwitchToWindowChecksTheWindow(t *testing.T) {
	for _, hwnd := range []int64{0, -1} {
		if err := switchToWindow(hwnd); err == nil {
			t.Fatalf("switchToWindow(%d) 应当报错", hwnd)
		}
	}
	if err := switchToWindow(0x7FFF1234); err == nil {
		t.Fatal("不存在的句柄应当报错")
	}
	hidden := createTestWindow(t, "GGDesk 切换窗口藏起来的", false)
	if err := switchToWindow(int64(hidden)); err == nil {
		t.Fatal("藏起来的窗口不该被切过去")
	}
	if err := switchToWindow(int64(hidden)); !strings.Contains(err.Error(), "不能切换") {
		t.Fatalf("err = %v", err)
	}
	// 绑定层：没有指定窗口时报错；指定了就交给切换。
	app := &App{}
	if err := app.ActivateWindow(0); err == nil {
		t.Fatal("ActivateWindow(0) 应当报错")
	}
	if got := app.ListOpenWindows(); got == nil {
		t.Fatal("ListOpenWindows 至少返回一个空列表")
	}
}

// 真的切过去：本进程那扇可见窗口可以被叫到前台（和「已运行则切到窗口」的测试走同一条路）。
func TestSwitchToWindowActivatesVisibleWindow(t *testing.T) {
	window := createTestWindow(t, "GGDesk 切换窗口激活测试", true)
	// 只有收到输入的桌面能验证前台切换。锁屏时仍由单独的还原测试覆盖最小化窗口。
	const uoiIO = 6
	desktop, _, err := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	if desktop == 0 {
		t.Fatalf("GetThreadDesktop: %v", err)
	}
	var receivesInput, needed uint32
	ok, _, err := user32.NewProc("GetUserObjectInformationW").Call(desktop, uoiIO,
		uintptr(unsafe.Pointer(&receivesInput)), unsafe.Sizeof(receivesInput), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 {
		t.Fatalf("GetUserObjectInformationW(UOI_IO): %v", err)
	}
	if receivesInput == 0 {
		t.Skip("测试桌面没有接收输入，前台切换需在解锁的交互会话中验证")
	}
	before, _, _ := procGetForegroundWindow.Call()
	procShowWindow.Call(window, swMinimizeForTest)
	if iconic, _, _ := procIsIconic.Call(window); iconic == 0 {
		t.Skip("最小化没有生效（会话里没有可交互的桌面？）")
	}
	if err := switchToWindow(int64(window)); err != nil {
		after, _, _ := procGetForegroundWindow.Call()
		iconic, _, _ := procIsIconic.Call(window)
		t.Fatalf("switchToWindow: %v (window=%x, before=%x, after=%x, minimized=%d)", err, window, before, after, iconic)
	}
	if iconic, _, _ := procIsIconic.Call(window); iconic != 0 {
		t.Fatal("窗口还最小化着")
	}
}
