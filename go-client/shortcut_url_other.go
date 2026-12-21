//go:build !windows

package main

// internetShortcutIconSource 在非 Windows 平台不解析 .url，返回空。
func internetShortcutIconSource(_ string) (string, int) {
	return "", 0
}
