//go:build !windows

package main

import "errors"

func launchElevated(_, _ string) error {
	return errors.New("当前系统不支持管理员启动")
}
