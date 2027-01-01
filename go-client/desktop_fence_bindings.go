package main

import (
	"errors"
	"fmt"

	"GGDeskGo/internal/plugin"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

var errPluginInactive = errors.New("请先在「插件」中安装并启用该功能")

func (a *App) pluginActive(id string) bool {
	if a.plugins == nil {
		return true
	}
	if snapshot := a.plugins.active.Load(); snapshot != nil {
		return (*snapshot)[id]
	}
	a.plugins.mu.Lock()
	defer a.plugins.mu.Unlock()
	p, ok := a.plugins.installed[id]
	return ok && p.enabled && p.issue == ""
}

func (a *App) SetDesktopTileScale(kind string, percent int) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	if percent != 75 && percent != 100 && percent != 125 {
		return errors.New("请选择 75%、100% 或 125%")
	}
	return a.fence.setTileScale(kind, percent)
}

func (a *App) SetDesktopTileStyle(kind, style string) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.setTileStyle(kind, style)
}

func (a *App) PlaceDesktopTile(kind string, x, y int) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	if x < 0 || y < 0 || x > 131072 || y > 131072 {
		return errors.New("桌面坐标超出范围")
	}
	return a.fence.placeTile(kind, x, y)
}

// revealDesktop 在测试里换成记录器：测试里不能真的去显示桌面（列窗口的 listOpenWindows 本来就是可以替换的）。
var revealDesktop = toggleDesktop

func (a *App) confirmPanelCommand(item Shortcut) error {
	if a.ctx == nil {
		return errFenceUnsupported
	}
	showMainWindow(a.ctx, a.popupPositionSetting())
	wailsruntime.EventsEmit(a.ctx, "desktop:confirm", item)
	return nil
}

// 每次只改一个属性，避免设置页的旧坐标覆盖刚在桌面拖过的位置。
func (a *App) SetDesktopTile(kind, action string, value bool) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.updatePanel(kind, action, value)
}

func (a *App) SetDesktopPanelSource(path string) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.changePanelSource(path)
}

func (a *App) SetPluginSource(id, path string) error {
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.changePluginSource(id, path)
}

// GetDesktopFenceState 报告桌面格子的现状：开没开、桌面上有多少图标、各类几个、格子在哪儿。
func (a *App) GetDesktopFenceState() DesktopFenceState {
	if a.fence == nil {
		return DesktopFenceState{Kinds: map[string]int{}, Boxes: []FenceBox{}}
	}
	return a.fence.state()
}

// SetDesktopFenceEnabled 开关桌面格子。开着「自动排列图标」时系统管着图标的位置，格子照画，但整理不了。
func (a *App) SetDesktopFenceEnabled(enabled bool) error {
	if !a.pluginActive(plugin.Panels) {
		return errPluginInactive
	}
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.setEnabled(enabled)
}

// SetDesktopFenceColumns 设每个格子最多排几列图标，下次整理时生效。
func (a *App) SetDesktopFenceColumns(columns int) error {
	if !a.pluginActive(plugin.Panels) {
		return errPluginInactive
	}
	if a.fence == nil {
		return errFenceUnsupported
	}
	return a.fence.setColumns(columns)
}

// OrganizeDesktopIcons 整理桌面图标：把每个图标现在的位置记下来（可以撤销），再按类型归进格子。
// 真的会挪动桌面上的图标，界面上要先让用户确认。
func (a *App) OrganizeDesktopIcons() (DesktopFenceReport, error) {
	if !a.pluginActive(plugin.Panels) {
		return DesktopFenceReport{}, errPluginInactive
	}
	if a.fence == nil {
		return DesktopFenceReport{}, errFenceUnsupported
	}
	return a.fence.organize()
}

// RestoreDesktopIconLayout 把桌面图标放回上一次整理之前的位置，格子随之撤掉。返回放回去的个数。
func (a *App) RestoreDesktopIconLayout() (int, error) {
	if !a.pluginActive(plugin.Panels) {
		return 0, errPluginInactive
	}
	if a.fence == nil {
		return 0, errFenceUnsupported
	}
	return a.fence.restore()
}

// PeekDesktop 收起 GGDesk 的窗口、显示桌面：整理完图标，总得看一眼桌面上的效果。
// 桌面上已经没有别的窗口时不再按「显示桌面」——那会把刚收起的窗口全放回来。
func (a *App) PeekDesktop() error {
	othersOpen := len(listOpenWindows()) > 0
	if a.ctx != nil {
		wailsruntime.WindowHide(a.ctx)
	}
	if !othersOpen {
		return nil
	}
	if err := revealDesktop(); err != nil {
		return fmt.Errorf("没有显示出桌面：%w", err)
	}
	return nil
}

// emitFenceProgress 把整理 / 恢复的进度推给界面（几百毫秒一个事件，界面上好显示「正在挪 60 / 132」）。
func (a *App) emitFenceProgress(stage string, done, total int) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, fenceProgressEvent, fenceProgress{Stage: stage, Done: done, Total: total})
	}
}

// GetDesktopWidgetSettings 读回桌面小组件的设置（显示开关、位置、城市）。
func (a *App) GetDesktopWidgetSettings() DesktopWidgetSettings {
	if a.fence == nil {
		return defaultDesktopWidgetSettings()
	}
	return a.fence.widgetsSettings()
}

// SaveDesktopWidgetSettings 存下桌面小组件的设置；开着格子或小组件时马上重画。
// 开着天气且数据旧了会顺手在后台取一次（不等着它），取完发 weatherEvent 给界面。
func (a *App) SaveDesktopWidgetSettings(settings DesktopWidgetSettings) DesktopWidgetSettings {
	if a.fence == nil {
		return defaultDesktopWidgetSettings()
	}
	if err := a.fence.setWidgets(settings); err != nil {
		return a.fence.widgetsSettings()
	}
	saved := a.fence.widgetsSettings()
	go a.refreshWidgetWeatherQuietly()
	return saved
}

// refreshWidgetWeatherQuietly 后台取天气：取到了把天气数据交给界面（refreshWeatherCommon 会发 weatherEvent）。
func (a *App) refreshWidgetWeatherQuietly() {
	if a.fence == nil {
		return
	}
	settings := a.fence.widgetsSettings()
	if !settings.Weather || !weatherCache.shouldRefresh(settings, a.fence.now()) {
		return
	}
	_, _ = a.fence.refreshWeather()
}

// emitWeather 是取完天气时发给界面的通知；启动时由 App 接上。
func (a *App) emitWeather(snapshot WeatherSnapshot) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, weatherEvent, snapshot)
	}
}

// SearchWeatherCity 按名字查城市（天气小组件的城市选择）：返回前几个候选。
func (a *App) SearchWeatherCity(name string) ([]weatherCity, error) {
	if !a.pluginActive(plugin.Widgets) {
		return nil, errPluginInactive
	}
	return searchWeatherCities(name, 6)
}

// RefreshWidgetWeather 立刻联网重取一次天气，返回到手的天气数据（失败时给出原因）。
func (a *App) RefreshWidgetWeather() (*WeatherSnapshot, error) {
	if !a.pluginActive(plugin.Widgets) {
		return nil, errPluginInactive
	}
	if a.fence == nil {
		return nil, errFenceUnsupported
	}
	return a.fence.refreshWeather()
}
