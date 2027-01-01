package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 鼠标边角触发（v1.7.0）：鼠标停到屏幕的角上满一小会儿，就触发一件事——唤出 GGDesk、显示桌面、锁屏……
// 四个角各配一个动作，默认全是「不做任何事」：这功能会动用户的桌面，必须由用户自己打开。
// 这个文件是不碰系统的那一半：设置的读写、动作清单、「在角里停了多久」的判定；看鼠标、执行动作在各平台的文件里。

// hotCorner 是屏幕的四个角。
type hotCorner string

const (
	cornerTopLeft     hotCorner = "tl"
	cornerTopRight    hotCorner = "tr"
	cornerBottomLeft  hotCorner = "bl"
	cornerBottomRight hotCorner = "br"
)

// hotCorners 是四个角，顺序就是设置页上的顺序。
var hotCorners = []hotCorner{cornerTopLeft, cornerTopRight, cornerBottomLeft, cornerBottomRight}

var hotCornerTitles = map[hotCorner]string{
	cornerTopLeft:     "左上角",
	cornerTopRight:    "右上角",
	cornerBottomLeft:  "左下角",
	cornerBottomRight: "右下角",
}

func hotCornerTitle(corner hotCorner) string {
	return hotCornerTitles[corner]
}

// cornerAction 是鼠标停在角上满一会儿之后做的事。
type cornerAction string

const (
	cornerActionNone     cornerAction = "none"
	cornerActionSummon   cornerAction = "summon"
	cornerActionToggle   cornerAction = "toggle"
	cornerActionSettings cornerAction = "settings"
	cornerActionDesktop  cornerAction = "desktop"
	cornerActionLock     cornerAction = "lock"
)

// cornerActions 是能选的动作，顺序就是下拉里的顺序。Hint 是设置页上的一句话说明。
var cornerActions = []struct {
	Action cornerAction
	Title  string
	Hint   string
}{
	{cornerActionNone, "不做任何事", ""},
	{cornerActionSummon, "唤出 GGDesk", "把 GGDesk 叫到前台；它已经在前台时就没什么变化"},
	{cornerActionToggle, "显示 / 隐藏 GGDesk", "GGDesk 在前台就收起它，否则叫出来：鼠标往角上一甩就能开关"},
	{cornerActionSettings, "打开设置", "叫出 GGDesk 并直接进设置页"},
	{cornerActionDesktop, "显示 / 还原桌面", "和 Win+D 一样：先最小化所有窗口，再触发一次全部还原"},
	{cornerActionLock, "锁定电脑", "立刻锁屏，回到电脑前要重新登录"},
}

func isCornerAction(action cornerAction) bool {
	for _, candidate := range cornerActions {
		if candidate.Action == action {
			return true
		}
	}
	return false
}

func cornerActionTitle(action cornerAction) string {
	for _, candidate := range cornerActions {
		if candidate.Action == action {
			return candidate.Title
		}
	}
	return string(action)
}

const (
	settingCornerEnabled = "corner_enabled"
	settingCornerDelay   = "corner_delay_ms"
	settingCornerPrefix  = "corner_"

	defaultCornerEnabled = "false"
	defaultCornerDelayMs = 300

	cornerDelayMinMs = 0
	cornerDelayMaxMs = 3000
	// cornerZonePX 是「角」有多大：鼠标离屏幕的角横向、纵向都不超过这么多像素，就算停在角上。
	cornerZonePX = 4
	// cornerPollInterval 是看一眼鼠标位置的间隔。
	cornerPollInterval = 50 * time.Millisecond

	cornerTriggeredEvent = "corner:triggered"
)

func settingCornerKey(corner hotCorner) string {
	return settingCornerPrefix + string(corner)
}

// HotCornerSettings 是设置页上看和改的鼠标边角设置。
type HotCornerSettings struct {
	Enabled bool              `json:"enabled"`
	DelayMs int               `json:"delayMs"` // 鼠标在角里停多久（毫秒）才算触发
	Actions map[string]string `json:"actions"` // 四个角（tl / tr / bl / br）各自的动作
}

// cornerTriggered 是触发之后推给界面的一条通知（界面上给个提示）。
type cornerTriggered struct {
	Corner string `json:"corner"`
	Action string `json:"action"`
}

func defaultCornerSettings() HotCornerSettings {
	actions := map[string]string{}
	for _, corner := range hotCorners {
		actions[string(corner)] = string(cornerActionNone)
	}
	return HotCornerSettings{Enabled: defaultCornerEnabled == "true", DelayMs: defaultCornerDelayMs, Actions: actions}
}

// normalizeCornerSettings 把设置收成规范的样子：停留时长限制在范围内，缺的角补上「不做任何事」，不认识的动作也当成它。
func normalizeCornerSettings(settings HotCornerSettings) HotCornerSettings {
	normalized := defaultCornerSettings()
	normalized.Enabled = settings.Enabled
	normalized.DelayMs = clampCornerDelay(settings.DelayMs)
	for _, corner := range hotCorners {
		action := cornerAction(settings.Actions[string(corner)])
		if isCornerAction(action) {
			normalized.Actions[string(corner)] = string(action)
		}
	}
	return normalized
}

func clampCornerDelay(ms int) int {
	if ms < cornerDelayMinMs {
		return defaultCornerDelayMs
	}
	if ms > cornerDelayMaxMs {
		return cornerDelayMaxMs
	}
	return ms
}

// parseCornerSettings 把 config.ini 里的几项读成设置；缺的、写坏的都回到默认。
func parseCornerSettings(values map[string]string) HotCornerSettings {
	settings := defaultCornerSettings()
	settings.Enabled = values[settingCornerEnabled] == "true"
	if ms, err := strconv.Atoi(strings.TrimSpace(values[settingCornerDelay])); err == nil {
		settings.DelayMs = ms
	}
	for _, corner := range hotCorners {
		settings.Actions[string(corner)] = values[settingCornerKey(corner)]
	}
	return normalizeCornerSettings(settings)
}

// values 把设置变回 config.ini 里的那几项。
func (s HotCornerSettings) values() map[string]string {
	values := map[string]string{
		settingCornerEnabled: boolText(s.Enabled),
		settingCornerDelay:   strconv.Itoa(s.DelayMs),
	}
	for _, corner := range hotCorners {
		values[settingCornerKey(corner)] = s.action(corner).String()
	}
	return values
}

func (s HotCornerSettings) delay() time.Duration {
	return time.Duration(s.DelayMs) * time.Millisecond
}

func (s HotCornerSettings) action(corner hotCorner) cornerAction {
	action := cornerAction(s.Actions[string(corner)])
	if !isCornerAction(action) {
		return cornerActionNone
	}
	return action
}

func (action cornerAction) String() string {
	return string(action)
}

// cornerDistance 是两个数的差的绝对值。
func cornerDistance(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// 读和写 config.ini 的 [Settings]。包级变量是为了测试能换成不碰真实配置的实现（测试跑在仓库里，
// configFilePath() 指的就是用户真正的那份 config.ini）。
var loadSettingsSection = func() (map[string]string, error) {
	configMu.Lock()
	defer configMu.Unlock()
	ini, err := loadINI(configFilePath())
	if err != nil {
		return nil, err
	}
	return ini["Settings"], nil
}

var storeSettingsSection = func(values map[string]string) error {
	configMu.Lock()
	defer configMu.Unlock()
	ini, err := loadINI(configFilePath())
	if err == nil {
		if ini["Settings"] == nil {
			ini["Settings"] = map[string]string{}
		}
		for key, value := range values {
			ini["Settings"][key] = value
		}
		if err = os.MkdirAll(configDir(), 0755); err == nil {
			err = saveINI(configFilePath(), ini)
		}
	}
	return err
}

// GetHotCornerSettings 读鼠标边角的设置。
func (a *App) GetHotCornerSettings() HotCornerSettings {
	if !a.pluginActive("ggdesk.corners") {
		return defaultCornerSettings()
	}
	values, err := loadSettingsSection()
	if err != nil {
		return defaultCornerSettings()
	}
	return parseCornerSettings(values)
}

// SaveHotCornerSettings 存鼠标边角的设置，并让它马上生效（开关、停留时长、各个角的动作都是立刻生效）。
func (a *App) SaveHotCornerSettings(settings HotCornerSettings) error {
	if !a.pluginActive("ggdesk.corners") {
		return errPluginInactive
	}
	settings = normalizeCornerSettings(settings)
	if err := storeSettingsSection(settings.values()); err != nil {
		return err
	}
	if a.corners != nil {
		a.corners.apply(settings)
	}
	return nil
}

// runCornerAction 执行角上配的动作，并告诉界面刚才是哪个角触发了什么（界面在前台时给个提示）。
func (a *App) runCornerAction(corner hotCorner, action cornerAction) {
	if !a.pluginActive("ggdesk.corners") {
		return
	}
	switch action {
	case cornerActionSummon:
		showMainWindow(a.ctx, a.popupPositionSetting())
	case cornerActionToggle:
		if a.windowInForeground() {
			wailsruntime.WindowHide(a.ctx)
		} else {
			showMainWindow(a.ctx, a.popupPositionSetting())
		}
	case cornerActionSettings:
		a.openSettingsFromTray()
	case cornerActionDesktop:
		if err := toggleDesktop(); err != nil {
			log.Println("corner: toggle desktop failed:", err)
		}
	case cornerActionLock:
		if err := runSystemCommand(SystemCommand{Action: "lock"}); err != nil {
			log.Println("corner: lock failed:", err)
		}
	}
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, cornerTriggeredEvent, cornerTriggered{Corner: hotCornerTitle(corner), Action: cornerActionTitle(action)})
	}
}

// cornerTracker 把一串鼠标位置变成「哪个角刚刚被触发」。鼠标进了某个角就开始计时，停满 dwell 触发一次；
// 离开那个角之后才重新计时、才能再触发。拖动东西的时候（鼠标键按着）鼠标也会经过角，那不算「停在角上」。
type cornerTracker struct {
	zone   int
	dwell  time.Duration
	points map[hotCorner][2]int
	// entered 是鼠标几时进的这个角；blocked 的角要等鼠标离开过才可能触发。
	entered map[hotCorner]time.Duration
	blocked map[hotCorner]bool
	seen    bool
}

func newCornerTracker(points map[hotCorner][2]int, zone int, dwell time.Duration) *cornerTracker {
	return &cornerTracker{zone: zone, dwell: dwell, points: points, entered: map[hotCorner]time.Duration{}, blocked: map[hotCorner]bool{}}
}

// cornerAt 报告 (x,y) 停在哪个被盯着的角里；都不在时返回空。
func (t *cornerTracker) cornerAt(x, y int) (hotCorner, bool) {
	for _, corner := range hotCorners {
		point, tracked := t.points[corner]
		if tracked && cornerDistance(x, point[0]) <= t.zone && cornerDistance(y, point[1]) <= t.zone {
			return corner, true
		}
	}
	return "", false
}

// update 喂进 t 时刻的鼠标位置（now 只会往前走），返回这一刻触发的角。鼠标不可能同时在两个角里，所以最多返回一个。
func (t *cornerTracker) update(x, y int, now time.Duration, dragging bool) (hotCorner, bool) {
	corner, inside := t.cornerAt(x, y)
	if !inside {
		// 离开了：所有角重新计时、重新武装。
		t.entered = map[hotCorner]time.Duration{}
		t.blocked = map[hotCorner]bool{}
		t.seen = true
		return "", false
	}
	if _, timing := t.entered[corner]; !timing {
		t.entered[corner] = now
		// 一开始鼠标就停在这个角里（比如刚启动、刚从睡眠醒来），或者它是被拖进来的：要等它离开过才算。
		t.blocked[corner] = !t.seen || dragging
		return "", false
	}
	if dragging {
		t.blocked[corner] = true
		return "", false
	}
	if t.blocked[corner] || now-t.entered[corner] < t.dwell {
		return "", false
	}
	// 触发过了：鼠标离开之前不再触发。
	t.blocked[corner] = true
	return corner, true
}
