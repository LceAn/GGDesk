//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath 是当前用户的登录自启项；HKCU 不需要管理员权限。
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// autostartValueName 写进注册表的值名，改 app 文件名时这里要跟着改。
const autostartValueName = "GGDesk"

// GetAutoStart 读取开机自启状态：值存在且指向当前 exe 即视为已启用。
func (a *App) GetAutoStart() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue(autostartValueName)
	if err != nil {
		return false, nil // 值不存在 = 未启用，不算错误。
	}
	exe, err := os.Executable()
	if err != nil {
		return value != "", nil
	}
	return value == `"`+exe+`"` || value == exe, nil
}

// SetAutoStart 开启/关闭开机自启。带引号写入，兼容路径里的空格。
func (a *App) SetAutoStart(enabled bool) error {
	if enabled {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetStringValue(autostartValueName, `"`+exe+`"`)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	err = key.DeleteValue(autostartValueName)
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}
