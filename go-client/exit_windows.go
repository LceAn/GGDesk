//go:build windows

package main

import "os"

var (
	procGetCurrentProcess = kernel32.NewProc("GetCurrentProcess")
	procTerminateProcess  = kernel32.NewProc("TerminateProcess")
)

// terminateProcessNow 在收尾工作全部完成之后直接结束进程，不走 ExitProcess。
// ExitProcess 会依次调用所有已加载 DLL 的进程分离例程，任何一个第三方 DLL 卡住，
// 进程就退不出去：本机实测（搜狗输入法）SogouPY.ime 在这一步要等 25 秒左右才放行，
// 期间单实例互斥量和全局热键都还占着，关掉马上再开会"没反应"。
// Chromium 在 Windows 上同样用 TerminateProcess 结束自己，避免被第三方注入的 DLL 拖住。
func terminateProcessNow() {
	process, _, _ := procGetCurrentProcess.Call()
	if ret, _, _ := procTerminateProcess.Call(process, 0); ret != 0 {
		return
	}
	os.Exit(0)
}
