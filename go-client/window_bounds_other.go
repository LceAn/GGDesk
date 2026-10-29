//go:build !windows

package main

// 非 Windows 拿不到虚拟桌面边界，restoreWindowGeometry 走"直接恢复"的回退。
func virtualScreenBounds() (x, y, w, h int, known bool) {
	return 0, 0, 0, 0, false
}
