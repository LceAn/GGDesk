package main

import "errors"

// 切换窗口：搜索框里输入 @ 列出当前开着的窗口（和 Alt+Tab 列出来的一致），接着输入标题或程序名筛选，
// 回车切过去（Raycast 的 Window Switcher、uTools 的切换窗口都是这个用法）。
// GGDesk 自己的窗口不在列表里。

// OpenWindow 是可以切过去的一扇窗口。
type OpenWindow struct {
	Title string `json:"title"`
	Exe   string `json:"exe"` // 进程的可执行文件完整路径（取图标用）；拿不到时为空
	Hwnd  int64  `json:"hwnd"`
}

var (
	// listOpenWindows 列出可以切过去的窗口，按 Z 序（最靠前的在前）。
	listOpenWindows = func() []OpenWindow { return nil }
	// activateOpenWindow 把一扇窗口叫到前台。
	activateOpenWindow = func(hwnd int64) error { return errors.New("这个平台不支持切换窗口") }
)

// ListOpenWindows 列出当前开着的、可以切过去的窗口（和 Alt+Tab 一致）。
func (a *App) ListOpenWindows() []OpenWindow {
	if !a.pluginActive("ggdesk.switcher") {
		return nil
	}
	return listOpenWindows()
}

// ActivateWindow 把列表里的某一扇窗口叫到前台（最小化着的先还原）。
func (a *App) ActivateWindow(hwnd int64) error {
	if !a.pluginActive("ggdesk.switcher") {
		return errPluginInactive
	}
	if hwnd <= 0 {
		return errors.New("没有指定要切换到的窗口")
	}
	return activateOpenWindow(hwnd)
}
