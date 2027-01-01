//go:build !windows

package main

import "errors"

func launchInDirectory(string, string, string, bool) error {
	return errors.New("此平台不支持自定义启动目录")
}

func (a *App) refreshStyledTiles() {}

func readShortcutArtwork(string) (string, error) {
	return "", errors.New("此平台不支持替换快捷方式图标")
}
