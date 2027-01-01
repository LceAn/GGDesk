package main

import "errors"

// 固定到任务栏（v1.7.0）：每条 GGDesk 快捷方式都能固定到任务栏上、再从任务栏上取消固定。
// 接口在这个文件里，各平台的实现在 taskbar_pin_windows.go / taskbar_pin_other.go。

var errTaskbarPinUnsupported = errors.New("这个系统上没有任务栏")

// TaskbarPinState 是一条快捷方式「固定到任务栏」的现状。
type TaskbarPinState struct {
	Supported bool   `json:"supported"` // 这个系统上有没有任务栏固定这回事
	Pinned    bool   `json:"pinned"`    // 现在固定在任务栏上没有
	CanPin    bool   `json:"canPin"`    // 这条快捷方式能不能固定
	Reason    string `json:"reason"`    // 不能固定时，为什么
}

// GetTaskbarPinState 报告一条快捷方式现在固定到任务栏上没有、能不能固定。
func (a *App) GetTaskbarPinState(id int64) (TaskbarPinState, error) {
	if !a.pluginActive("ggdesk.taskbar") {
		return TaskbarPinState{}, errPluginInactive
	}
	state := TaskbarPinState{Supported: taskbarPinSupported()}
	if !state.Supported {
		return state, errTaskbarPinUnsupported
	}
	shortcut, err := a.shortcutForTaskbar(id)
	if err != nil {
		return state, err
	}
	return taskbarPinStateFor(shortcut)
}

// SetTaskbarPinned 把一条快捷方式固定到任务栏上（pinned 为真），或者从任务栏上取消固定。
// 固定不了的那些（系统命令、网页、协议地址、已经不在了的程序）原样报告原因，不动任务栏。
func (a *App) SetTaskbarPinned(id int64, pinned bool) (TaskbarPinState, error) {
	if !a.pluginActive("ggdesk.taskbar") {
		return TaskbarPinState{}, errPluginInactive
	}
	state := TaskbarPinState{Supported: taskbarPinSupported()}
	if !state.Supported {
		return state, errTaskbarPinUnsupported
	}
	shortcut, err := a.shortcutForTaskbar(id)
	if err != nil {
		return state, err
	}
	target, err := taskbarPinTargetFor(shortcut)
	if err != nil {
		return TaskbarPinState{Supported: true, Reason: err.Error()}, nil
	}
	applyErr := taskbarPinApply(target, pinned)
	// 不管成没成，都把做完之后的现状报回去。
	state, stateErr := taskbarPinStateFor(shortcut)
	if stateErr != nil {
		state = TaskbarPinState{Supported: true, CanPin: true}
	}
	return state, applyErr
}

func (a *App) shortcutForTaskbar(id int64) (Shortcut, error) {
	if err := a.ensureDB(); err != nil {
		return Shortcut{}, err
	}
	return a.getShortcut(id)
}
