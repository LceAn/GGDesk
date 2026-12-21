//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// monitorInfoStruct 是 Win32 的 MONITORINFO。
type monitorInfoStruct struct {
	Size    uint32
	Monitor rectValue
	Work    rectValue
	Flags   uint32
}

const (
	monitorInfoPrimary      = 1
	monitorDefaultToNearest = 2
)

var (
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
)

// displayAreas 枚举所有显示器的工作区；known=false 表示一台都拿不到（走"直接恢复"的保守回退）。
func displayAreas() (areas []displayArea, known bool) {
	callback := syscall.NewCallback(func(hmonitor, _, _, _ uintptr) uintptr {
		var info monitorInfoStruct
		info.Size = uint32(unsafe.Sizeof(info))
		if ret, _, _ := procGetMonitorInfoW.Call(hmonitor, uintptr(unsafe.Pointer(&info))); ret != 0 {
			areas = append(areas, displayArea{
				monitor: info.Monitor,
				work:    info.Work,
				primary: info.Flags&monitorInfoPrimary != 0,
			})
		}
		return 1
	})
	ret, _, _ := procEnumDisplayMonitors.Call(0, 0, callback, 0)
	if ret == 0 || len(areas) == 0 {
		return nil, false
	}
	return areas, true
}

// currentWorkArea 返回窗口当前所在显示器的工作区。
func currentWorkArea(hwnd uintptr) (rectValue, bool) {
	if hwnd == 0 {
		return rectValue{}, false
	}
	monitor, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if monitor == 0 {
		return rectValue{}, false
	}
	var info monitorInfoStruct
	info.Size = uint32(unsafe.Sizeof(info))
	if ret, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ret == 0 {
		return rectValue{}, false
	}
	return info.Work, true
}

// windowDPIScale 返回窗口当前的缩放比例（96 DPI = 1.0），拿不到时按 1.0 处理。
func windowDPIScale(hwnd uintptr) float64 {
	if hwnd == 0 {
		return 1
	}
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		return 1
	}
	return float64(uint32(dpi)) / 96
}
