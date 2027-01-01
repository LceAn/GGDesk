//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
)

// AppRecord 在非 Windows 平台仅作占位，保证跨平台编译。
type AppRecord struct {
	Name  string `json:"name"`
	AppID string `json:"appId"`
}

// resolveShortcutsBatch 在非 Windows 平台返回空结果。
func resolveShortcutsBatch(lnkPaths []string) []string {
	return make([]string, len(lnkPaths))
}

func scanLinkTargets(paths []string) ([]string, []string) {
	return resolveShortcutsBatch(paths), make([]string, len(paths))
}

func desktopDirs() []string { return nil }

func createShortcutFilesBatch([]lnkJob) (map[int]string, error) {
	return nil, errors.New("当前只支持在 Windows 生成 .lnk 快捷方式")
}

// enumerateUWPApps 在非 Windows 平台不可用。
func enumerateUWPApps() ([]AppRecord, error) {
	return nil, errors.New("UWP 应用扫描仅在 Windows 上支持")
}

// expandStartMenuRoots 在非 Windows 平台返回空列表。
func expandStartMenuRoots() []string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return []string{filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")}
	}
	return nil
}

// shortcutIconSource 在非 Windows 平台无法解析 .lnk，返回空。
func shortcutIconSource(_ string) (string, int) {
	return "", 0
}

// appsFolderItemIDs 非 Windows 平台没有应用列表，known=false 表示无从校验。
func appsFolderItemIDs() (map[string]bool, bool) {
	return nil, false
}
