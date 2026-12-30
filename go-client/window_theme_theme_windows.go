//go:build windows

package main

// platformSystemIsDark 报告 Windows 是不是深色：Applications 的 AppsUseLightTheme 是 0。
// 读不到注册表时按浅色算（和桌面图层 isDark 的判断一致）。
func platformSystemIsDark() bool {
	value, err := readThemeValue(themeAppsValue)
	return err == nil && value == 0
}
