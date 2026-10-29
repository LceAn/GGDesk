//go:build !windows

package main

import "errors"

// 非 Windows 平台没有注册表 Run 项，保持接口存在即可。
func (a *App) GetAutoStart() (bool, error) { return false, nil }

func (a *App) SetAutoStart(enabled bool) error {
	if enabled {
		return errors.New("当前平台不支持开机自启")
	}
	return nil
}
