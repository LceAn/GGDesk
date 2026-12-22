//go:build !windows

package main

// 非 Windows 上没有任务栏：接口都在，一律回答「这个系统上没有任务栏」。

func taskbarPinSupported() bool { return false }

func taskbarPinStateFor(Shortcut) (TaskbarPinState, error) {
	return TaskbarPinState{}, errTaskbarPinUnsupported
}

func taskbarPinTargetFor(Shortcut) (taskbarPinTarget, error) {
	return taskbarPinTarget{}, errTaskbarPinUnsupported
}

type taskbarPinTarget struct {
	name                  string
	link                  string
	target, args, workDir string
	check                 []string
	appID                 string
}

func taskbarPinApply(taskbarPinTarget, bool) error { return errTaskbarPinUnsupported }
