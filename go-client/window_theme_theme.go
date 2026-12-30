package main

// systemIsDark 默认问平台（Windows 读注册表）；测试里换成假的。
var systemIsDark = platformSystemIsDark

// GetSystemTheme 报告系统（Windows）现在是浅色还是深色："light" / "dark"。
// 桌面图层跟着系统配色；界面上的小组件预览也照它画，才和真正桌面上的样子一致（应用里可以单独切浅色 / 深色）。
func (a *App) GetSystemTheme() string {
	if systemIsDark() {
		return "dark"
	}
	return "light"
}

// onWindowThemeApplied 在 SetWindowTheme 之后调用：记下系统此刻的深浅色，变了就让桌面图层重画一遍。
func (a *App) onWindowThemeApplied() {
	next := a.GetSystemTheme()
	previous := a.systemTheme
	a.systemTheme = next
	if previous != "" && previous != next && a.fence != nil && a.fence.onSystemTheme != nil {
		a.fence.onSystemTheme()
	}
}
