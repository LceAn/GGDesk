//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// desktopFenceService 把桌面的图标和图层连起来，给设置页提供四件事：看现状、开关格子、整理图标、
// 恢复整理前的位置。读和挪图标走 desktop_icons_windows.go，画格子走 desktop_fence_layer_windows.go。

var procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")

const spiGetWorkArea = 0x0030

const (
	desktopLayoutBackup     = "desktop-layout-before.json"
	fencePollInterval       = 3 * time.Second
	settingFenceEnabled     = "desktop_fence_enabled"
	settingFenceColumns     = "desktop_fence_columns"
	settingFenceBoxes       = "desktop_fence_boxes"
	fenceDesktopKnownFolder = "{B4BFCC3A-DB2C-424C-B029-7FE99A87C641}"
)

var errFenceUnsupported = errors.New("这个系统上没有桌面格子")

// errFenceRestoreHint 接在整理 / 恢复失败的错误后面，告诉用户还能怎么办。
var errFenceRestoreHint = errors.New("；可以点「恢复整理前的位置」把图标放回去")

// fenceLayers 是进程里唯一的一扇图层。
var fenceLayers fenceLayerService

// desktopIconView 是桌面图标视图能做的事。真实的实现是 desktopView；测试里换成假的。
type desktopIconView interface {
	Close()
	Spacing() (int, int)
	AutoArrange() bool
	Icons() ([]DesktopIcon, error)
	Move(index, x, y int) error
}

type desktopFenceService struct {
	mu            sync.Mutex
	refreshMu     sync.Mutex
	panelMu       sync.Mutex
	panels        DesktopPanelSettings
	displayed     []FenceWidget
	closed        bool
	listShortcuts func(string) ([]panelItem, error)
	loadTileIcon  func(panelItem) string
	openItem      func(panelItem)
	onPosition    func(string, int, int)
	enabled       bool
	columns       int
	specs         []FenceBoxSpec
	counts        []int
	lastError     string
	stopPoll      chan struct{}
	lastKey       string

	// widgets 是桌面小组件的设置（显示开关、位置、城市）。weatherLoop 是在跑天气刷新时的停止通道。
	widgets       DesktopWidgetSettings
	weatherLoop   chan struct{}
	bluetooth     *BluetoothSnapshot
	bluetoothAt   time.Time
	bluetoothMu   sync.Mutex
	readBluetooth func() ([]BluetoothDevice, error)
	onBluetooth   func(BluetoothSnapshot)
	// onWeather 取到新天气（或取失败但有旧数据）时通知界面；启动时由 App 接上事件。
	onWeather func(WeatherSnapshot)
	// layerShown 报告图层此刻是不是显示着（测试里可以省掉）。
	layerShown func() bool
	// onSystemTheme 在系统切换深浅色的时候被叫一声（App 调完 SetWindowTheme 来叫它）。
	onSystemTheme func()

	// 下面几个在测试里换成不碰真实桌面、真实配置的实现。
	openView    func() (desktopIconView, error)
	showLayer   func(fenceLayerRequest) error
	startLayer  func()
	stopLayer   func()
	loadSetting func(key string) string
	saveSetting func(key, value string)
	backupFile  string
	isDark      func() bool
	now         func() time.Time
	// progress 在整理 / 恢复的过程中报告进度（走到第几步 / 一共几步），启动时由 App 接上事件。
	progress func(stage string, done, total int)
}

func newDesktopFenceService() *desktopFenceService {
	s := &desktopFenceService{
		columns:  defaultFenceColumnsInt,
		openView: func() (desktopIconView, error) { return openDesktopView() },
		showLayer: func(request fenceLayerRequest) error {
			return fenceLayers.show(request)
		},
		startLayer: fenceLayers.start,
		stopLayer:  fenceLayers.stop,
		layerShown: fenceLayers.isShown,
		loadSetting: func(key string) string {
			configMu.Lock()
			defer configMu.Unlock()
			ini, err := loadINI(configFilePath())
			if err != nil {
				return ""
			}
			return ini["Settings"][key]
		},
		saveSetting:   nil, // 启动时由 App 接上（saveSettingValue 是 App 的方法）
		backupFile:    filepath.Join(dataDir(), desktopLayoutBackup),
		isDark:        func() bool { value, err := readThemeValue(themeAppsValue); return err == nil && value == 0 },
		now:           time.Now,
		widgets:       defaultDesktopWidgetSettings(),
		readBluetooth: readBluetoothDevices,
	}
	// 系统切换了深浅色：图层可能还画着旧颜色；把 lastKey 清掉，下一次刷新照着新颜色重画。图层没开着也没关系。
	s.onSystemTheme = func() {
		s.mu.Lock()
		s.lastKey = ""
		s.mu.Unlock()
		fenceLayers.markStale()
	}
	return s
}

// start 读配置；上次开着格子的话把图层起起来并照上次排好的格子画上。
func (s *desktopFenceService) start() {
	s.mu.Lock()
	registry := s.panels.registry
	s.enabled = (registry == nil || registry.panels) && s.loadSetting(settingFenceEnabled) == "true"
	s.columns = normalizeFenceColumns(parseFenceColumns(s.loadSetting(settingFenceColumns), defaultFenceColumnsInt))
	s.specs = parseFenceBoxSpecs(s.loadSetting(settingFenceBoxes))
	if registry != nil && !registry.panels {
		s.specs = nil
	}
	s.widgets = registry.allowWidgets(s.parseWidgetSettings())
	s.bluetooth = nil
	s.panels = parseDesktopPanels(s.loadSetting(settingDesktopPanels))
	s.panels.registry = registry
	weather := s.widgets.Weather
	hasLayout := s.enabled && len(s.specs) > 0
	s.lastKey = ""
	s.lastError = ""
	s.displayed = nil
	s.mu.Unlock()
	if weather {
		s.startWeatherLoop()
	} else {
		s.stopWeatherLoop()
	}
	if !hasLayout && !s.hasTiles() {
		s.stopPolling()
		s.stopLayer()
		return
	}
	s.startLayer()
	s.startPolling()
	go s.refresh()
}

// startWeatherLoop 起后台的天气刷新（隔 5 分钟看一眼）；起了就不重复起。
func (s *desktopFenceService) startWeatherLoop() {
	s.mu.Lock()
	if s.weatherLoop != nil {
		s.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	s.weatherLoop = stop
	s.mu.Unlock()
	go func() {
		s.refreshWeatherIfStale()
		s.widgetWeatherLoop(stop)
	}()
}

// stopWeatherLoop 停后台的天气刷新。
func (s *desktopFenceService) stopWeatherLoop() {
	s.mu.Lock()
	stop := s.weatherLoop
	s.weatherLoop = nil
	s.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}

// shutdown 收图层、停轮询。
func (s *desktopFenceService) shutdown() {
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	s.mu.Lock()
	s.closed = true
	s.bluetooth = nil
	s.mu.Unlock()
	s.stopPolling()
	s.stopWeatherLoop()
	s.stopLayer()
}

func (s *desktopFenceService) stopPolling() {
	s.mu.Lock()
	if s.stopPoll != nil {
		close(s.stopPoll)
		s.stopPoll = nil
	}
	s.mu.Unlock()
}

func parseFenceColumns(text string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return fallback
	}
	return value
}

func (s *desktopFenceService) isEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled
}

// 先登记停止通道，再启动定时刷新，避免快速开关时留下重复轮询。首次绘制由调用方负责。
func (s *desktopFenceService) startPolling() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopPoll != nil {
		return
	}
	stop := make(chan struct{})
	s.stopPoll = stop
	go func() {
		ticker := time.NewTicker(fencePollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.refresh()
			}
		}
	}()
}

// refresh 读一遍桌面，按记下的格子位置把格子画上；和上次画的一样就不动。
func (s *desktopFenceService) refresh() error {
	view, err := s.openView()
	if err != nil {
		s.setLastError(err)
		return err
	}
	defer view.Close()
	if err := s.refreshWith(view); err != nil {
		s.setLastError(err)
		return err
	}
	return nil
}

// setLastError 记下最近一次出错的原因，设置页下次读现状时能看到。
func (s *desktopFenceService) setLastError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastError = err.Error()
}

func (s *desktopFenceService) refreshWith(view desktopIconView) error {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	enabled, specs, settings := s.enabled, s.specs, s.widgets
	panels := s.panels
	s.mu.Unlock()
	settings = settings.normalize()
	layoutWanted := enabled && len(specs) > 0
	if !layoutWanted && len(settings.enabledKinds()) == 0 && len(panels.kinds()) == 0 {
		// 格子和小组件都没开：让图层藏起来（图层本来就没显示着就不必发）。
		s.mu.Lock()
		changed := s.lastKey != ""
		s.lastKey = ""
		shownCheck := s.layerShown
		s.mu.Unlock()
		if !changed || (shownCheck != nil && !shownCheck()) {
			return nil
		}
		return s.showLayer(fenceLayerRequest{})
	}
	icons, err := view.Icons()
	if err != nil {
		return err
	}
	grid := fenceGridFor(icons, view)
	var boxes []FenceBox
	if layoutWanted {
		counts := countFenceIcons(specs, icons, grid)
		boxes = fenceBoxesFor(specs, grid, counts)
		s.mu.Lock()
		s.counts = counts
		s.mu.Unlock()
	}
	widgets := panels.arrange(settings, grid, icons, boxes)
	items, issues := s.panelContents(panels)
	compactPanelTiles(widgets, items, panels, grid)
	var weather *WeatherSnapshot
	if settings.Weather {
		weather = weatherCache.current(settings)
	}
	dark := s.isDark()
	now := s.now()
	var bluetooth *BluetoothSnapshot
	if settings.Bluetooth {
		bluetooth = s.currentBluetooth()
	}
	// 内容键不含时刻，只在格子或小组件内容改变时给图层发请求。
	key := fmt.Sprintf("%v|%v|%v|%v|%v|%#v|%v|%v", boxes, widgets, dark, grid, weather, bluetooth, items, issues)
	if len(boxes) == 0 && len(widgets) == 0 {
		key = ""
	}
	s.mu.Lock()
	unchanged := key == s.lastKey
	shownCheck := s.layerShown
	s.mu.Unlock()
	if unchanged && (key == "" || shownCheck == nil || shownCheck()) {
		return nil
	}
	if key == "" {
		// 都关了 / 都没有：让图层藏起来。图层本来就没在桌上画着就不必发。
		if shownCheck == nil || !shownCheck() {
			s.mu.Lock()
			s.lastKey = ""
			s.mu.Unlock()
			return nil
		}
	}
	err = s.showLayer(fenceLayerRequest{boxes: boxes, widgets: widgets, dark: dark, scale: fenceScale(grid), weather: weather, bluetooth: bluetooth, now: now,
		grid: grid, items: items, issues: issues, open: s.openItem, move: s.rememberTile, icon: s.loadTileIcon})
	if err == nil {
		s.mu.Lock()
		s.lastKey = key
		s.displayed = widgets
		s.mu.Unlock()
	}
	return err
}

// fenceGridFor 量出桌面的网格：格子大小、第一个格子的位置、可以摆放的范围（底边要给任务栏让出来）。
func fenceGridFor(icons []DesktopIcon, view desktopIconView) FenceGrid {
	spacingX, spacingY := view.Spacing()
	width, height := viewSize(view)
	if spacingX <= 0 {
		spacingX = fenceBaseCell
	}
	if spacingY <= 0 {
		spacingY = fenceBaseCell
	}
	originX, originY := fenceGridOrigin(icons, spacingX, spacingY)
	if bottom := workAreaBottom(); bottom > 0 && bottom < height {
		height = bottom
	}
	return FenceGrid{SpacingX: spacingX, SpacingY: spacingY, OriginX: originX, OriginY: originY, Width: width, Height: height}
}

// viewSize 是视图的大小；测试里的假视图不提供，按主屏幕算。
func viewSize(view desktopIconView) (int, int) {
	if sized, ok := view.(interface{ ClientSize() (int, int) }); ok {
		return sized.ClientSize()
	}
	width, _, _ := procGetSystemMetrics.Call(0)
	height, _, _ := procGetSystemMetrics.Call(1)
	return int(width), int(height)
}

// workAreaBottom 是主屏幕上任务栏上方那一条的 y 坐标；取不到时是 0。
func workAreaBottom() int {
	var rect rectValue
	if ret, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rect)), 0); ret == 0 {
		return 0
	}
	return int(rect.bottom)
}

func fenceBoxesFor(specs []FenceBoxSpec, grid FenceGrid, counts []int) []FenceBox {
	boxes := make([]FenceBox, len(specs))
	for i, spec := range specs {
		boxes[i] = spec.Box(grid, counts[i])
	}
	return boxes
}

// desktopKindsOverride 在测试里换成指向临时目录的桌面目录，分类那一步就不去碰用户的桌面。
var desktopKindsOverride func() []string

// desktopDirs 是桌面对应的两个目录：用户的桌面和公共桌面。
func desktopDirs() []string {
	if desktopKindsOverride != nil {
		return desktopKindsOverride()
	}
	dirs := []string{}
	if desktop := expandKnownFolderPrefix(fenceDesktopKnownFolder); desktop != fenceDesktopKnownFolder && desktop != "" {
		dirs = append(dirs, desktop)
	}
	if public, err := expandTargetPath(`%PUBLIC%\Desktop`); err == nil && public != "" {
		dirs = append(dirs, public)
	}
	return dirs
}

// state 汇总设置页要看的现状。
func (s *desktopFenceService) state() DesktopFenceState {
	s.mu.Lock()
	state := DesktopFenceState{Supported: true, Enabled: s.enabled, Columns: s.columns, HasLayout: len(s.specs) > 0,
		Kinds: map[string]int{}, Boxes: []FenceBox{}, Icons: []DesktopIcon{}, Plan: []FenceBox{}, Error: s.lastError}
	state.Panels = s.panels
	state.WidgetSettings = s.widgets.normalize()
	s.lastError = ""
	s.mu.Unlock()
	items, issues := s.panelContents(state.Panels)
	state.PanelCounts, state.PanelErrors = map[string]int{}, issues
	for _, kind := range state.Panels.kinds() {
		state.PanelCounts[kind] = len(items[kind])
	}
	if savedAt, ok := readDesktopLayoutBackupTime(s.backupFile); ok {
		state.HasBackup, state.BackupAt = true, savedAt
	}
	view, err := s.openView()
	if err != nil {
		state.Error = err.Error()
		return state
	}
	defer view.Close()
	state.AutoArrange = view.AutoArrange()
	icons, err := view.Icons()
	if err != nil {
		state.Error = err.Error()
		return state
	}
	state.IconCount = len(icons)
	if state.Panels.registry == nil || state.Panels.registry.panels {
		classifyDesktopIcons(icons, desktopIconKinds(desktopDirs()))
	}
	for _, icon := range icons {
		state.Kinds[icon.Kind] += 1
	}
	// 桌面的量法和每个图标的位置一并交给界面：它照着画缩略的桌面，不用用户收起窗口去看。
	state.Grid = fenceGridFor(icons, view)
	state.Icons = icons
	s.mu.Lock()
	specs, columns := s.specs, s.columns
	s.mu.Unlock()
	var visibleBoxes []FenceBox
	if len(specs) > 0 {
		state.Boxes = fenceBoxesFor(specs, state.Grid, countFenceIcons(specs, icons, state.Grid))
		state.Stray = countFenceStrays(specs, icons, state.Grid)
		if state.Enabled {
			visibleBoxes = state.Boxes
		}
	}
	state.Widgets = state.Panels.arrange(state.WidgetSettings, state.Grid, icons, visibleBoxes)
	compactPanelTiles(state.Widgets, items, state.Panels, state.Grid)
	if state.WidgetSettings.Bluetooth {
		state.WidgetBluetooth = s.currentBluetooth()
	}
	if state.WidgetSettings.Weather {
		state.WidgetWeather = weatherCache.current(state.WidgetSettings)
	}
	if (state.Panels.registry == nil || state.Panels.registry.panels) && len(specs) == 0 && state.IconCount > 0 && !state.AutoArrange {
		// 预览复用整理时的目标坐标，保留真实坐标用于对照。
		layout := layoutDesktopFences(icons, state.Grid, columns)
		state.Plan = layout.Boxes
		targets := make(map[int]FenceMove, len(layout.Moves))
		for _, move := range layout.Moves {
			targets[move.Index] = move
		}
		state.PlanIcons = append([]DesktopIcon(nil), icons...)
		for i, icon := range state.PlanIcons {
			if move, ok := targets[icon.Index]; ok {
				state.PlanIcons[i].X, state.PlanIcons[i].Y = move.X, move.Y
			}
		}
		settings := state.WidgetSettings
		state.PlanWidgets = state.Panels.arrange(settings, state.Grid, state.PlanIcons, state.Plan)
		compactPanelTiles(state.PlanWidgets, items, state.Panels, state.Grid)
	}
	return state
}

// setEnabled 开关格子。开了但没有排过版时什么都不画（要先整理一次）。
func (s *desktopFenceService) setEnabled(enabled bool) error {
	if s.saveSetting == nil {
		return errFenceUnsupported
	}
	s.saveSetting(settingFenceEnabled, strconv.FormatBool(enabled))
	s.mu.Lock()
	s.enabled = enabled
	s.mu.Unlock()
	// 即使隐藏格子，也要跟踪桌面图标和系统主题的变化，让组件继续避让。
	if enabled || s.hasTiles() {
		s.startLayer()
		s.startPolling()
		return s.refresh()
	}
	s.stopPolling()
	s.mu.Lock()
	s.lastKey = ""
	s.mu.Unlock()
	s.stopLayer()
	return nil
}

// setColumns 改「每个格子最多几列」，下次整理时生效。
func (s *desktopFenceService) setColumns(columns int) error {
	if s.saveSetting == nil {
		return errFenceUnsupported
	}
	columns = normalizeFenceColumns(columns)
	s.saveSetting(settingFenceColumns, strconv.Itoa(columns))
	s.mu.Lock()
	s.columns = columns
	s.mu.Unlock()
	return nil
}

// organize 整理桌面图标：先记下每个图标现在的位置（可以撤销），再按类型归进格子，把格子画上。
func (s *desktopFenceService) organize() (report DesktopFenceReport, err error) {
	view, err := s.openView()
	if err != nil {
		return report, err
	}
	defer view.Close()
	if view.AutoArrange() {
		return report, errDesktopAutoArrange
	}
	icons, err := view.Icons()
	if err != nil {
		return report, err
	}
	if len(icons) == 0 {
		return report, errors.New("桌面上没有图标")
	}
	classifyDesktopIcons(icons, desktopIconKinds(desktopDirs()))
	s.mu.Lock()
	columns := s.columns
	s.mu.Unlock()
	grid := fenceGridFor(icons, view)
	layout := layoutDesktopFences(icons, grid, columns)
	// 第一次整理才记下「整理前的位置」，先记再动：中途失败了也还能照它恢复回去。
	// 之后在格子里再整理（归位新图标、换了列数重排）不动这份备份：它留着的始终是最初整理之前的样子，
	// 「恢复整理前的位置」才能一路退回去。
	if !s.keepsOriginalBackup() {
		if err := writeDesktopLayoutBackup(s.backupFile, icons, s.now()); err != nil {
			return report, fmt.Errorf("记不下图标原来的位置，没有整理：%w", err)
		}
	}
	// 一步一步挪，每一步都落在当时空着的位置上（见 planFenceMoves）。
	plan := planFenceMoves(icons, layout.Moves, grid)
	moved := 0
	for i, move := range plan.Moves {
		if s.progress != nil {
			s.progress("organize", i, len(plan.Moves))
		}
		err := view.Move(move.Index, move.X, move.Y)
		if err == nil {
			for _, goal := range layout.Moves {
				if goal.Index == move.Index && goal.X == move.X && goal.Y == move.Y {
					moved += 1
				}
			}
			continue
		}
		// 顺序是排好的：这一步没成，后面的目标位置就不一定还空着，不能再往下挪。
		// 原来的位置已经备份，恢复回去就行。
		return DesktopFenceReport{Moved: moved, Columns: columns}, fmt.Errorf("整理到一半出错，已经有 %d 个图标到位：%w%w", moved, err, errFenceRestoreHint)
	}
	if s.progress != nil {
		s.progress("organize", len(plan.Moves), len(plan.Moves))
	}
	s.mu.Lock()
	s.specs = layout.Specs
	s.lastKey = ""
	// 整理就是把图标归进格子，所以整理同时也把桌面格子打开。
	s.enabled = true
	s.mu.Unlock()
	if s.saveSetting != nil {
		s.saveSetting(settingFenceBoxes, encodeFenceBoxSpecs(layout.Specs))
		s.saveSetting(settingFenceEnabled, "true")
	}
	counts := make(map[string]int, len(fenceKinds))
	for _, icon := range icons {
		counts[icon.Kind] += 1
	}
	report = DesktopFenceReport{Moved: moved, Boxes: len(layout.Specs), Counts: counts, Columns: columns}
	s.startLayer()
	s.startPolling()
	if err := s.refreshWith(view); err != nil {
		s.setLastError(err)
	}
	return report, nil
}

// keepsOriginalBackup 报告这次整理要不要留着已有的备份不动：桌面上已经排着格子、并且最初那份备份还在时为真。
func (s *desktopFenceService) keepsOriginalBackup() bool {
	s.mu.Lock()
	laidOut := len(s.specs) > 0
	s.mu.Unlock()
	if !laidOut {
		return false
	}
	_, err := readDesktopLayoutBackup(s.backupFile)
	return err == nil
}

// restore 把图标放回上一次整理之前的位置，格子随之撤掉。
func (s *desktopFenceService) restore() (int, error) {
	backup, err := readDesktopLayoutBackup(s.backupFile)
	if err != nil {
		return 0, err
	}
	view, err := s.openView()
	if err != nil {
		return 0, err
	}
	defer view.Close()
	if view.AutoArrange() {
		return 0, errDesktopAutoArrange
	}
	icons, err := view.Icons()
	if err != nil {
		return 0, err
	}
	moves := []FenceMove{}
	for _, icon := range icons {
		if target, ok := backup.take(icon.Name); ok {
			moves = append(moves, FenceMove{Index: icon.Index, X: target.X, Y: target.Y})
		}
	}
	// 回去也一样：每一步都落在当时空着的位置上。整理之后才存到桌面上的图标不在备份里，
	// 它要是正好占着谁原来的位置，先挪到旁边的空位上去（见 parkFenceBlockers）。
	grid := fenceGridFor(icons, view)
	plan := planFenceMoves(icons, append(moves, parkFenceBlockers(icons, moves, grid)...), grid)
	restored := 0
	for i, move := range plan.Moves {
		if s.progress != nil {
			s.progress("restore", i, len(plan.Moves))
		}
		err := view.Move(move.Index, move.X, move.Y)
		if err == nil {
			for _, goal := range moves {
				if goal.Index == move.Index && goal.X == move.X && goal.Y == move.Y {
					restored += 1
				}
			}
			continue
		}
		return restored, fmt.Errorf("恢复到一半出错，已经有 %d 个图标回到原位：%w%w", restored, err, errFenceRestoreHint)
	}
	if s.progress != nil {
		s.progress("restore", len(plan.Moves), len(plan.Moves))
	}
	// 图标回到了原来的地方，格子不再框着它们。
	s.mu.Lock()
	s.specs = nil
	s.lastKey = ""
	s.mu.Unlock()
	if s.saveSetting != nil {
		s.saveSetting(settingFenceBoxes, "")
	}
	if s.hasTiles() {
		// 格子撤了，但小组件还开着：图层留着，把格子去掉、小组件重新找空位画上。
		return restored, s.refresh()
	}
	s.stopPolling()
	s.stopLayer()
	return restored, nil
}

// writeDesktopLayoutBackup 把图标现在的位置写成备份文件。
func writeDesktopLayoutBackup(path string, icons []DesktopIcon, now time.Time) error {
	layout := DesktopIconLayout{SavedAt: now.Format("2006-01-02 15:04:05"), Icons: make([]DesktopIcon, 0, len(icons))}
	for _, icon := range icons {
		layout.Icons = append(layout.Icons, DesktopIcon{Name: icon.Name, X: icon.X, Y: icon.Y})
	}
	data, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// desktopLayoutBackup 是读回来的备份；take 按名称取一个位置，同名的那几个按顺序一一对应。
type desktopLayoutPositions struct {
	savedAt string
	icons   []DesktopIcon
}

func readDesktopLayoutBackup(path string) (*desktopLayoutPositions, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, errors.New("没有整理前的位置记录")
	}
	if err != nil {
		return nil, err
	}
	var layout DesktopIconLayout
	if err := json.Unmarshal(data, &layout); err != nil || len(layout.Icons) == 0 {
		return nil, errors.New("整理前的位置记录坏了，恢复不了")
	}
	return &desktopLayoutPositions{savedAt: layout.SavedAt, icons: layout.Icons}, nil
}

func readDesktopLayoutBackupTime(path string) (string, bool) {
	backup, err := readDesktopLayoutBackup(path)
	if err != nil {
		return "", false
	}
	return backup.savedAt, true
}

// take 取出下一个叫这个名字的图标原来的位置；没有了返回 false。
func (b *desktopLayoutPositions) take(name string) (DesktopIcon, bool) {
	for i, icon := range b.icons {
		if icon.Name == name && icon.Index != -1 {
			b.icons[i].Index = -1 // 用掉了
			return icon, true
		}
	}
	return DesktopIcon{}, false
}
