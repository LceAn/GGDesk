//go:build windows

package main

import (
	"os"
	"unsafe"
)

var procSetHomeAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

// Windows 11 的外框由 DWM 管理，不对无边框窗口使用会破坏 Acrylic 的裁剪区域。
func (a *App) SetLauncherCorners(mode string) bool {
	const (
		dwmwaWindowCornerPreference = 33
		dwmwaBorderColor            = 34
		dwmColorNone                = 0xfffffffe
	)
	value, ok := map[string]uint32{"system": 0, "square": 1, "round": 2, "small": 3}[mode]
	if !ok || a.ctx == nil || procSetHomeAttribute.Find() != nil {
		return false
	}
	window := findGGDeskWindow()
	if window == 0 || windowProcessID(window) != uint32(os.Getpid()) {
		return false
	}
	// Keep system hit testing, clipping and shadow, but not a second outline.
	border := uint32(dwmColorNone)
	procSetHomeAttribute.Call(window, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border))
	hr, _, _ := procSetHomeAttribute.Call(window, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	return hr == 0
}
