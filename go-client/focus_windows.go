//go:build windows

package main

import (
	"context"
	"time"
	"unsafe"
)

// Wails 只在主窗口收到 WM_SETFOCUS 时把焦点转交给 WebView2（chromium.Focus）。
// 首次启动时 WM_SETFOCUS 早于 WebView2 控制器创建，转发落空，主窗口自己攥着键盘焦点：
// 按键全落在主窗口的消息队列上，页面一个键都收不到，输入法还会对着主窗口弹出候选词。
// 这里在页面导航完成后补一次焦点转交。

const (
	wmSetFocus      = 0x0007
	smtoAbortIfHung = 0x0002
)

var (
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procSendMessageTimeoutW      = user32.NewProc("SendMessageTimeoutW")
	procIsChild                  = user32.NewProc("IsChild")
)

type guithreadInfoStruct struct {
	Size      uint32
	Flags     uint32
	Active    uintptr
	Focus     uintptr
	Capture   uintptr
	MenuOwner uintptr
	MoveSize  uintptr
	Caret     uintptr
	Rect      [4]int32
}

// domReady 在首次导航完成后确保 WebView2 拿到键盘焦点。
// Wails 在新的 goroutine 上调用它，所以这里用跨线程消息，不直接碰 UI 线程。
func (a *App) domReady(ctx context.Context) {
	for attempt := 0; attempt < 5; attempt++ {
		if ensureWebViewFocus() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ensureWebViewFocus 在主窗口自己攥着焦点时，让 Wails 再转交一次焦点给 WebView2。
// 返回 true 表示焦点已经在 WebView2 上。人为补发 WM_SETFOCUS 只会触发 Wails 的
// onFocus → chromium.Focus()（控制器未就绪时是空操作），没有别的副作用。
func ensureWebViewFocus() bool {
	main := findGGDeskWindow()
	if main == 0 || webViewFocused(main) {
		return main != 0
	}
	var result uintptr
	procSendMessageTimeoutW.Call(main, wmSetFocus, 0, 0, smtoAbortIfHung, 1000, uintptr(unsafe.Pointer(&result)))
	return webViewFocused(main)
}

// webViewFocused 报告主窗口所在线程的键盘焦点是否落在它的子窗口（WebView2）上。
func webViewFocused(main uintptr) bool {
	tid, _, _ := procGetWindowThreadProcessId.Call(main, 0)
	info := guithreadInfoStruct{}
	info.Size = uint32(unsafe.Sizeof(info))
	ret, _, _ := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&info)))
	// 查不到线程状态就当作没问题，宁可不动也别乱抢焦点。
	if ret == 0 {
		return true
	}
	if info.Focus == 0 || info.Focus == main {
		return false
	}
	child, _, _ := procIsChild.Call(main, info.Focus)
	return child != 0
}
