//go:build !windows

package main

import "errors"

// runSystemCommand 在非 Windows 平台没有可执行的实现：系统命令全部依赖 Win32 / Shell。
var runSystemCommand = func(cmd SystemCommand) error {
	return errors.New("系统命令只在 Windows 上可用")
}

func systemCommandIconToBase64(SystemCommand) string { return "" }
