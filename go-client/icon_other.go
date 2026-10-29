//go:build !windows

package main

// GetIconBase64 在非 Windows 平台返回空串（无图标）。
func (a *App) GetIconBase64(exePath, lnkPath, sourceType string) string {
	return ""
}

// invalidateIconCache 非 Windows 无图标缓存，空实现。
func (a *App) invalidateIconCache(targets []string) {}
