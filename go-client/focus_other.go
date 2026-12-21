//go:build !windows

package main

import "context"

// domReady 在 Windows 上负责把键盘焦点交给 WebView2，其它平台没有 WebView2。
func (a *App) domReady(ctx context.Context) {}

// 「已运行则切到窗口」靠 Win32 的窗口枚举：别的平台一律照常启动。
func focusExistingWindow(Shortcut) bool { return false }

// positionSummonedWindow 同理，非 Windows 平台不挪窗口。
func positionSummonedWindow(uintptr, string) {}
