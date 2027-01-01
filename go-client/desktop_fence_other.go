//go:build !windows

package main

import (
	"errors"
	"sync"
	"time"
)

// 非 Windows 上没有桌面格子。四个入口都在，一律回答「这个系统上没有」，界面照常能开。
var errFenceUnsupported = errors.New("这个系统上没有桌面格子")

// saveSetting 只是为了让 App 的接线在各平台上长得一样；这里没有人调用它。
type desktopFenceService struct {
	mu          sync.Mutex
	saveSetting func(key, value string)
	progress    func(stage string, done, total int)
	widgets     DesktopWidgetSettings
	now         func() time.Time
	onWeather   func(WeatherSnapshot)
	// onSystemTheme 在系统切换深浅色时被叫一声（非 Windows 上没有人叫它）。
	onSystemTheme func()
}

func newDesktopFenceService() *desktopFenceService {
	return &desktopFenceService{widgets: defaultDesktopWidgetSettings(), now: time.Now}
}

func (s *desktopFenceService) start()                         {}
func (s *desktopFenceService) shutdown()                      {}
func (a *App) connectDesktopPanels()                          {}
func (a *App) notesChanged()                                  {}
func (s *desktopFenceService) setRegistry(r *desktopRegistry) {}
func (s *desktopFenceService) setTileScale(kind string, percent int) error {
	return errFenceUnsupported
}
func (s *desktopFenceService) setTileStyle(kind, style string) error { return errFenceUnsupported }
func (s *desktopFenceService) updatePanel(kind, action string, value bool) error {
	return errFenceUnsupported
}
func (s *desktopFenceService) changePanelSource(path string) error      { return errFenceUnsupported }
func (s *desktopFenceService) placeTile(kind string, x, y int) error    { return errFenceUnsupported }
func (s *desktopFenceService) changePluginSource(id, path string) error { return errFenceUnsupported }

func (s *desktopFenceService) state() DesktopFenceState {
	return DesktopFenceState{Kinds: map[string]int{}, Boxes: []FenceBox{}, Icons: []DesktopIcon{}, Plan: []FenceBox{}}
}

func (s *desktopFenceService) setEnabled(bool) error { return errFenceUnsupported }

func (s *desktopFenceService) setColumns(int) error { return errFenceUnsupported }

func (s *desktopFenceService) organize() (DesktopFenceReport, error) {
	return DesktopFenceReport{}, errFenceUnsupported
}

func (s *desktopFenceService) restore() (int, error) { return 0, errFenceUnsupported }

// 非 Windows 上没有桌面小组件：设置照样读写、天气照样能取（单测在 Linux 上也跑），只是不会画到桌面上。
func (s *desktopFenceService) widgetsSettings() DesktopWidgetSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.widgets.normalize()
}

func (s *desktopFenceService) widgetNow() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// setWidgets 在非 Windows 上只存设置（不重画：没有桌面可画）。
func (s *desktopFenceService) setWidgets(settings DesktopWidgetSettings) error {
	if s.saveSetting == nil {
		return errFenceUnsupported
	}
	saved := s.saveWidgetsSetting(settings, s.saveSetting)
	s.widgets = saved
	return nil
}

// refreshWeather 在非 Windows 上照样能取天气（测试、界面都能用）。
func (s *desktopFenceService) refreshWeather() (*WeatherSnapshot, error) {
	return s.refreshWeatherCommon(s.widgetsSettings(), s.widgetNow())
}

// refreshWeatherIfStale 在非 Windows 上只在开着天气时取一次。
func (s *desktopFenceService) refreshWeatherIfStale() {
	settings := s.widgetsSettings()
	if !settings.Weather || !weatherCache.shouldRefresh(settings, s.widgetNow()) {
		return
	}
	_, _ = s.refreshWeather()
}
