//go:build !windows

package main

import "time"

// 非 Windows 上没有自动更新的安装这一步：检查、下载、校验的逻辑是通用的，换程序文件只有 Windows 有。
func launchUpdateInstaller(string, int) error { return errUpdateUnsupported }

func waitForProcessExit(int, time.Duration) bool { return false }
