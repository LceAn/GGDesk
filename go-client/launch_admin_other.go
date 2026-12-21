//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

// ErrLaunchCancelled 与 Windows 实现保持同一语义，便于前端按文案区分「取消」与「失败」。
var ErrLaunchCancelled = errors.New("已取消管理员授权")

func launchNormal(target, _ string) error {
	return exec.Command("open", target).Start()
}

func launchElevated(_, _ string) error {
	return errors.New("当前系统不支持管理员启动")
}

// launchAppListEntry 非 Windows 平台没有应用列表，目标能落到文件就打开文件。
func launchAppListEntry(target, _ string) error {
	if file, ok := appListFileTarget(target); ok {
		return launchNormal(file, "")
	}
	return errors.New("当前系统不支持启动应用列表条目")
}

func hideCmdWindow(_ *exec.Cmd) {}
