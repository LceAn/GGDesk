//go:build !windows

package main

// 非 Windows 拿不到显示器信息，restoreWindowGeometry 走"直接恢复"的保守回退。

func displayAreas() ([]displayArea, bool) { return nil, false }

func currentWorkArea(uintptr) (rectValue, bool) { return rectValue{}, false }

func windowDPIScale(uintptr) float64 { return 1 }
