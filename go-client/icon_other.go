//go:build !windows

package main

// GetIconBase64 在非 Windows 平台返回空串（无图标）。
func (a *App) GetIconBase64(exePath, lnkPath, sourceType, name string) string {
	return ""
}

// warmIconSources 非 Windows 没有开始菜单索引可预热，空实现。
func warmIconSources() {}

// invalidateIconCache 非 Windows 无图标缓存，空实现。
func (a *App) invalidateIconCache(targets []string) error { return nil }

// clearIconMemoryCache 非 Windows 无图标缓存，空实现。
func clearIconMemoryCache() {}

// expandEnvStrings 非 Windows 没有 %变量% 写法，原样返回。
func expandEnvStrings(value string) (string, error) {
	return value, nil
}

// expandKnownFolderPrefix 非 Windows 没有已知文件夹 GUID 写法，原样返回。
func expandKnownFolderPrefix(target string) string {
	return target
}
