//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// singleInstanceName 用 Local\ 前缀：同一登录会话内唯一，不同用户各开一个互不影响。
const singleInstanceName = `Local\GGDeskSingleInstance`

// instanceMutex 必须活到进程结束，句柄一关互斥量就释放了。
var instanceMutex windows.Handle

// ensureSingleInstance 返回 true 表示当前是第一个实例。
// 已有实例在跑时，把它的窗口叫到前台并返回 false，让调用方直接退出。
func ensureSingleInstance() bool {
	name, err := windows.UTF16PtrFromString(singleInstanceName)
	if err != nil {
		return true
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		// 只有 ERROR_ALREADY_EXISTS 才是「已有实例」；其他错误不拦启动。
		if err == windows.ERROR_ALREADY_EXISTS {
			focusExistingInstance(2 * time.Second)
			return false
		}
		return true
	}
	instanceMutex = handle
	return true
}

// focusExistingInstance 轮询查找已有窗口。第一个实例可能还在创建窗口，
// 所以不能只查一次就放弃。
func focusExistingInstance(timeout time.Duration) {
	title, err := syscall.UTF16PtrFromString("GGDesk")
	if err != nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
		if hwnd != 0 {
			procShowWindow.Call(hwnd, swRestore)
			procSetForegroundWindow.Call(hwnd)
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
}
