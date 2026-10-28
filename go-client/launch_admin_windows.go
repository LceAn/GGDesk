//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellExecuteW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW")

func launchElevated(target, args string) error {
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}

	var argsPtr *uint16
	if args != "" {
		argsPtr, err = windows.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}

	var directoryPtr *uint16
	if directory := filepath.Dir(target); directory != "." && directory != "" {
		directoryPtr, err = windows.UTF16PtrFromString(directory)
		if err != nil {
			return err
		}
	}

	result, _, _ := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		uintptr(unsafe.Pointer(directoryPtr)),
		1,
	)
	if result <= 32 {
		return fmt.Errorf("管理员启动失败（ShellExecuteW 返回 %d）", result)
	}
	return nil
}
