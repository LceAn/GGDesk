package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// geometryPattern 匹配 "1120x760+100+50" 这类窗口几何写法，偏移可为负。
var geometryPattern = regexp.MustCompile(`^(\d+)x(\d+)([+-]\d+)([+-]\d+)$`)

const (
	minWindowWidth  = 760
	minWindowHeight = 560
	minPanelWidth   = 360
	minPanelHeight  = 240
)

func geometryProfile(compact bool) (key string, minWidth, minHeight int) {
	if compact {
		return "minimal_geometry", minPanelWidth, minPanelHeight
	}
	return "window_geometry", minWindowWidth, minWindowHeight
}

// 只在首页进入或离开极简模式时切换尺寸。设置和普通首页共用正常窗口。
func (a *App) SetCompactPanel(compact bool) {
	if a.ctx == nil {
		return
	}
	a.windowModeMu.Lock()
	defer a.windowModeMu.Unlock()
	if a.compactPanel == compact {
		return
	}
	a.rememberWindowBounds(a.ctx)
	a.compactPanel = compact
	bundle, _ := a.currentSettings()
	a.applyWindowBounds(bundle.Settings, true)
}

func (a *App) rememberWindowBounds(ctx context.Context) {
	if wailsruntime.WindowIsMinimised(ctx) || wailsruntime.WindowIsMaximised(ctx) {
		return
	}
	key, minWidth, minHeight := geometryProfile(a.compactPanel)
	width, height := wailsruntime.WindowGetSize(ctx)
	if width >= minWidth && height >= minHeight {
		x, y := wailsruntime.WindowGetPosition(ctx)
		a.saveSettingValue(key, formatGeometry(width, height, x, y))
	}
}

func parseGeometry(value string) (width, height, x, y int, ok bool) {
	match := geometryPattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0, 0, 0, 0, false
	}
	numbers := make([]int, 4)
	for i := 0; i < 4; i++ {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return 0, 0, 0, 0, false
		}
		numbers[i] = n
	}
	return numbers[0], numbers[1], numbers[2], numbers[3], true
}

func formatGeometry(width, height, x, y int) string {
	return fmt.Sprintf("%dx%d%+d%+d", width, height, x, y)
}

// displayArea 是一台显示器：monitor 是整块屏幕，work 是去掉任务栏后的工作区。
// 坐标是虚拟桌面上的物理像素；副屏可以位于主屏左侧 / 上方，坐标为负。
type displayArea struct {
	monitor rectValue
	work    rectValue
	primary bool
}

// rectValue 是 Win32 的 RECT（right / bottom 不含在矩形内）。
type rectValue struct {
	left, top, right, bottom int32
}

func (r rectValue) width() int  { return int(r.right - r.left) }
func (r rectValue) height() int { return int(r.bottom - r.top) }

// restoreWindowGeometry 恢复上次退出时的窗口大小与位置。
// 保存的是绝对坐标；几何数据可能来自已拔掉的外接屏，也可能压在任务栏上，
// 所以先挑一块显示器，把窗口完整夹进它的工作区再恢复。
func (a *App) restoreWindowGeometry() {
	if a.ctx == nil {
		return
	}
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return
	}
	a.windowModeMu.Lock()
	defer a.windowModeMu.Unlock()
	a.compactPanel = bundle.Settings["launcher_layout"] == "minimal"
	a.applyWindowBounds(bundle.Settings, false)
}

func (a *App) applyWindowBounds(settings map[string]string, switching bool) {
	key, minWidth, minHeight := geometryProfile(a.compactPanel)
	wailsruntime.WindowSetMinSize(a.ctx, minWidth, minHeight)
	if wailsruntime.WindowIsMaximised(a.ctx) {
		return
	}
	width, height, x, y, ok := parseGeometry(settings[key])
	if !ok || width < minWidth || height < minHeight || width > 10000 || height > 10000 {
		if !switching && !a.compactPanel {
			return
		}
		width, height = 960, 680
		if a.compactPanel {
			width, height = 620, 408
		}
		x, y = wailsruntime.WindowGetPosition(a.ctx)
	}
	hwnd := findGGDeskWindow()
	// 尺寸按 96 DPI 基准保存，位置是物理像素：夹取前先换算到同一单位。
	scale := windowDPIScale(hwnd)
	physWidth, physHeight := int(float64(width)*scale+0.5), int(float64(height)*scale+0.5)
	if displays, known := displayAreas(); known {
		x, y, physWidth, physHeight = fitWindowToDisplays(x, y, physWidth, physHeight, displays)
		width, height = int(float64(physWidth)/scale+0.5), int(float64(physHeight)/scale+0.5)
	}
	wailsruntime.WindowSetSize(a.ctx, width, height)
	// WindowSetPosition 的坐标相对"窗口当前所在显示器的工作区"原点，而保存的是绝对坐标。
	if work, ok := currentWorkArea(hwnd); ok {
		x -= int(work.left)
		y -= int(work.top)
	}
	wailsruntime.WindowSetPosition(a.ctx, x, y)
}

// fitWindowToDisplays 为窗口挑一块显示器，并把窗口完整夹进该屏的工作区（不含任务栏）。
// 优先选与原位置重叠面积最大的屏幕——窗口大部分在哪块屏上就还落在哪块屏上；
// 完全落在所有屏幕之外（几何数据来自已拔掉的显示器）时退回主屏。
func fitWindowToDisplays(x, y, width, height int, displays []displayArea) (int, int, int, int) {
	if len(displays) == 0 {
		return x, y, width, height
	}
	target := displays[0]
	for _, candidate := range displays {
		if candidate.primary {
			target = candidate
			break
		}
	}
	best := 0
	for _, candidate := range displays {
		if overlap := rectOverlap(x, y, width, height, candidate.monitor); overlap > best {
			best, target = overlap, candidate
		}
	}
	work := target.work
	if width > work.width() {
		width = work.width()
	}
	if height > work.height() {
		height = work.height()
	}
	return clampInt(x, int(work.left), int(work.right)-width),
		clampInt(y, int(work.top), int(work.bottom)-height), width, height
}

// rectOverlap 返回窗口矩形与显示器矩形的重叠面积，不相交时为 0。
func rectOverlap(x, y, width, height int, r rectValue) int {
	overlapX := min(x+width, int(r.right)) - max(x, int(r.left))
	overlapY := min(y+height, int(r.bottom)) - max(y, int(r.top))
	if overlapX <= 0 || overlapY <= 0 {
		return 0
	}
	return overlapX * overlapY
}

// clampInt 把 value 夹进 [low, high]；区间为空（窗口比工作区还大）时贴 low。
func clampInt(value, low, high int) int {
	if high < low {
		return low
	}
	return min(max(value, low), high)
}

// beforeClose 在窗口还活着时把当前几何写回配置；返回 false 表示允许关闭。
// Wails 的 OnShutdown 是在窗口销毁之后才调用的，那时再问窗口尺寸会得到 0 DPI，
// 直接整数除零崩溃——所以几何必须在这里保存。
//
// 系统发来的关闭请求（Alt+F4、Alt+空格里的「关闭」、任务栏缩略图的「关闭窗口」、不带 /F 的 taskkill）
// 也走到这里。选了「最小化到托盘」时它们照标题栏的 × 一样收进托盘，而不是把程序退掉——
// 否则托盘图标和热键跟着一起没了，像是程序自己不见了。托盘菜单的「退出 GGDesk」明确要退出，它事先立了记号。
func (a *App) beforeClose(ctx context.Context) bool {
	if ctx != nil && a.systemCloseHides() {
		wailsruntime.WindowHide(ctx)
		return true
	}
	if ctx == nil {
		return false
	}
	a.windowModeMu.Lock()
	defer a.windowModeMu.Unlock()
	a.rememberWindowBounds(ctx)
	return false
}

// 唤出位置的三种取值（设置项 hotkey_position）：
//   - remember：窗口留在上次的位置（默认，和从前一样）
//   - cursor：落在鼠标所在那块屏的正中（多显示器时不用去找窗口）
//   - center：落在主屏正中
const (
	popupRemember = "remember"
	popupCursor   = "cursor"
	popupCenter   = "center"
)

// normalizePopupPosition 把设置值收成三种之一，别的写法（老配置、空）都按记住位置处理。
func normalizePopupPosition(value string) string {
	switch value {
	case popupCursor, popupCenter:
		return value
	}
	return popupRemember
}

// popupPositionSetting 读「唤出位置」；读不到按默认。
func (a *App) popupPositionSetting() string {
	bundle, err := a.currentSettings()
	if err != nil {
		return popupRemember
	}
	return normalizePopupPosition(bundle.Settings["hotkey_position"])
}

// popupWindowPosition 算出窗口（width × height）该放到的左上角：cursor 是鼠标所在屏的工作区正中，
// center 是主屏工作区正中。窗口比工作区还大时先缩到工作区大小。displays 为空时返回 false。
func popupWindowPosition(position string, cursorX, cursorY, width, height int, displays []displayArea) (int, int, bool) {
	if len(displays) == 0 {
		return 0, 0, false
	}
	target := displays[0]
	for _, candidate := range displays {
		if candidate.primary {
			target = candidate
			break
		}
	}
	if position == popupCursor {
		target = displayAt(displays, cursorX, cursorY, target)
	}
	work := target.work
	if width > work.width() {
		width = work.width()
	}
	if height > work.height() {
		height = work.height()
	}
	return clampInt(int(work.left)+(work.width()-width)/2, int(work.left), int(work.right)-width),
		clampInt(int(work.top)+(work.height()-height)/2, int(work.top), int(work.bottom)-height), true
}

// displayAt 返回包含 (x, y) 的显示器；点落在所有屏幕之外时取离它最近的，没有则用 fallback。
func displayAt(displays []displayArea, x, y int, fallback displayArea) displayArea {
	best, bestDistance := fallback, -1
	for _, candidate := range displays {
		monitor := candidate.monitor
		if x >= int(monitor.left) && x < int(monitor.right) && y >= int(monitor.top) && y < int(monitor.bottom) {
			return candidate
		}
		dx, dy := 0, 0
		if x < int(monitor.left) {
			dx = int(monitor.left) - x
		} else if x >= int(monitor.right) {
			dx = x - int(monitor.right)
		}
		if y < int(monitor.top) {
			dy = int(monitor.top) - y
		} else if y >= int(monitor.bottom) {
			dy = y - int(monitor.bottom)
		}
		if bestDistance < 0 || dx*dx+dy*dy < bestDistance {
			best, bestDistance = candidate, dx*dx+dy*dy
		}
	}
	return best
}

// focusRunning 报告「已运行则切到窗口」是否打开（默认关）。设置读不到按关。
func (a *App) focusRunning() bool {
	bundle, err := a.currentSettings()
	return err == nil && bundle.Settings["focus_running"] == "true"
}

// openViewFromTray 托盘菜单的「设置」「插件」：叫出主窗口并直接进那一页。
func (a *App) openViewFromTray(view string) {
	if a.ctx == nil {
		return
	}
	showMainWindow(a.ctx, a.popupPositionSetting())
	wailsruntime.EventsEmit(a.ctx, navigateEvent, view)
}

func (a *App) openSettingsFromTray() {
	a.openViewFromTray("settings")
}

// openDesktopFromTray opens the catalog even when no desktop plugins are installed.
func (a *App) openDesktopFromTray() {
	a.openViewFromTray("plugins")
}

// systemCloseHides 报告一次不是明确要求退出的关闭该不该改成收进托盘：只看「关闭按钮行为」这一项设置。
// 设置读不到时按退出处理，和从前一样。
func (a *App) systemCloseHides() bool {
	if a.exitRequested.Load() {
		return false
	}
	bundle, err := a.currentSettings()
	return err == nil && bundle.Settings["close_action"] == "hide"
}

// quitFromTray 托盘菜单的「退出 GGDesk」：明确要退出，立了记号再走关闭流程。
func (a *App) quitFromTray() {
	a.exitRequested.Store(true)
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// shutdown 在窗口销毁后优雅注销热键并关闭数据库连接。
// 这里不能再碰窗口相关的 Wails 运行时接口：窗口已经不存在了。
func (a *App) shutdown(ctx context.Context) {
	a.syncUpdateChecks(true)
	a.stopEdgeBar()
	// 托盘图标要趁进程还在的时候删掉（进程随后就被直接结束，不走窗口销毁）；stop 会等托盘线程做完。
	if a.tray != nil {
		a.tray.stop()
	}
	if a.hotkey != nil {
		a.hotkey.stop()
	}
	if a.fence != nil {
		a.fence.shutdown()
	}
	if a.corners != nil {
		a.corners.shutdown()
	}
	a.mu.Lock()
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
	a.mu.Unlock()
}

func (a *App) saveSettingValue(key, value string) {
	configMu.Lock()
	defer configMu.Unlock()
	ini, err := loadINI(configFilePath())
	if err != nil || ini == nil {
		ini = map[string]map[string]string{}
	}
	if ini["Settings"] == nil {
		ini["Settings"] = map[string]string{}
	}
	ini["Settings"][key] = value
	if err := os.MkdirAll(configDir(), 0755); err != nil {
		return
	}
	_ = saveINI(configFilePath(), ini)
}
