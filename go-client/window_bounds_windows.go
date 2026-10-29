//go:build windows

package main

// GetSystemMetrics 索引：虚拟桌面边界（所有显示器的并集矩形）。
// 副屏可以位于主屏左侧/上方，坐标为负，只有这个并集能正确判断"窗口是否可见"。
const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

var procGetSystemMetrics = user32.NewProc("GetSystemMetrics")

// virtualScreenBounds 返回虚拟桌面边界；known=false 表示拿不到（走保守回退）。
func virtualScreenBounds() (x, y, w, h int, known bool) {
	x32, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y32, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	cx32, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	cy32, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	w, h = int(int32(cx32)), int(int32(cy32))
	if w <= 0 || h <= 0 {
		return 0, 0, 0, 0, false
	}
	return int(int32(x32)), int(int32(y32)), w, h, true
}
