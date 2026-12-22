package main

import wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

// GetDesktopFenceState 报告桌面格子的现状：开没开、桌面上有多少图标、各类几个、格子在哪儿。
func (a *App) GetDesktopFenceState() DesktopFenceState {
	if a.fence == nil {
		return DesktopFenceState{Kinds: map[string]int{}, Boxes: []FenceBox{}}
	}
	return a.fence.state()
}

// SetDesktopFenceEnabled 开关桌面格子。开着「自动排列图标」时系统管着图标的位置，格子照画，但整理不了。
func (a *App) SetDesktopFenceEnabled(enabled bool) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.setEnabled(enabled)
}

// SetDesktopFenceColumns 设每个格子最多排几列图标，下次整理时生效。
func (a *App) SetDesktopFenceColumns(columns int) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.setColumns(columns)
}

// OrganizeDesktopIcons 整理桌面图标：把每个图标现在的位置记下来（可以撤销），再按类型归进格子。
// 真的会挪动桌面上的图标，界面上要先让用户确认。
func (a *App) OrganizeDesktopIcons() (DesktopFenceReport, error) {
	if a.fence == nil {
		return DesktopFenceReport{}, errFenceUnsupported
	}
	return a.fence.organize()
}

// RestoreDesktopIconLayout 把桌面图标放回上一次整理之前的位置，格子随之撤掉。返回放回去的个数。
func (a *App) RestoreDesktopIconLayout() (int, error) {
	if a.fence == nil {
		return 0, errFenceUnsupported
	}
	return a.fence.restore()
}

// emitFenceProgress 把整理 / 恢复的进度推给界面（几百毫秒一个事件，界面上好显示「正在挪 60 / 132」）。
func (a *App) emitFenceProgress(stage string, done, total int) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, fenceProgressEvent, fenceProgress{Stage: stage, Done: done, Total: total})
	}
}
