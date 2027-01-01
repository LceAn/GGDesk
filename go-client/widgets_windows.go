//go:build windows

package main

import (
	"time"
)

// ---------- 桌面格子服务里的小组件（Windows 专属部分） ----------

// widgetsSettings 读回小组件设置（从配置里）。
func (s *desktopFenceService) widgetsSettings() DesktopWidgetSettings {
	s.mu.Lock()
	settings := s.widgets
	s.mu.Unlock()
	return settings.normalize()
}

// setWidgets 存下小组件设置：改完马上把桌面重画一遍（格子 + 小组件）。开了任意一样就把图层起起来。
func (s *desktopFenceService) setWidgets(settings DesktopWidgetSettings) error {
	if s.saveSetting == nil {
		return errFenceUnsupported
	}
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	s.mu.Lock()
	registry := s.panels.registry
	unavailable := s.closed || registry != nil && !registry.widgets
	s.mu.Unlock()
	if unavailable {
		return errFenceUnsupported
	}
	widgets := registry.allowWidgets(settings.normalize())
	// 先写配置再换内存里的那份（不拿着 mu 调 saveSetting）。
	s.saveSetting(settingWidgets, encodeWidgetSettings(widgets))
	s.saveSetting(settingWidgetsPos, widgets.Position)
	s.mu.Lock()
	s.widgets = widgets
	if !widgets.Bluetooth {
		s.bluetooth = nil
	}
	on := len(widgets.enabledKinds()) > 0
	enabled := s.enabled && len(s.specs) > 0 || len(s.panels.kinds()) > 0
	hadLayer := s.lastKey != ""
	s.mu.Unlock()
	if widgets.Weather {
		s.startWeatherLoop()
	} else {
		s.stopWeatherLoop()
	}
	if on || enabled {
		s.startLayer()
		s.startPolling()
		go s.refresh()
	} else {
		s.stopPolling()
		if hadLayer {
			go s.refresh()
		}
	}
	return nil
}

// refreshWeather 立刻联网取一次天气（界面上的「刷新天气」按钮），取完把桌面重画一遍。
func (s *desktopFenceService) refreshWeather() (*WeatherSnapshot, error) {
	snapshot, err := s.refreshWeatherCommon(s.widgetsSettings(), s.now())
	settings := s.widgetsSettings()
	if s.openView != nil && (s.isEnabled() || len(settings.enabledKinds()) > 0) {
		_ = s.refresh()
	}
	return snapshot, err
}

// widgetWeatherLoop 隔 5 分钟看一眼：开着天气且数据旧了，就联网重取一次。
func (s *desktopFenceService) widgetWeatherLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		s.refreshWeatherIfStale()
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

// refreshWeatherIfStale 在需要时取一次天气（后台）：取到了就把图层重画一遍（refreshWeather 里已经重画）。
// 后台的定时器（天气循环、启动时那一次）每次都看一眼：数据没有或者旧了就取。
// 取失败的时候手里还有旧数据，就把它标成「旧」交给界面，图层也重画一遍（时钟上的「旧数据」字样跟着出来）。
func (s *desktopFenceService) refreshWeatherIfStale() {
	settings := s.widgetsSettings()
	if !settings.Weather || !weatherCache.shouldRefresh(settings, s.now()) {
		return
	}
	if _, err := s.refreshWeather(); err != nil {
		if old := weatherCache.current(settings); old != nil {
			weatherCache.markStale()
			old.Stale = true
			if s.onWeather != nil {
				s.onWeather(*old)
			}
		}
	}
}

// parseWidgetSettings 是小组件设置从配置里读出来的样子（启动时读一次）。
func (s *desktopFenceService) parseWidgetSettings() DesktopWidgetSettings {
	settings, _ := parseWidgetSettings(s.loadSetting(settingWidgets))
	return settings
}
