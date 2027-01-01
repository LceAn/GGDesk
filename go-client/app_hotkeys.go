package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// launchErrorEvent 是「某条快捷方式自己的热键按下了，但没启动成」的事件，前端据此弹一句提示。
const launchErrorEvent = "shortcut:launch-failed"

// navigateEvent 让后端指定前端切到哪一页（托盘菜单的「设置」）。
const navigateEvent = "app:navigate"

// hotkeyPauseLease 是一次「暂停热键」的有效期，前端录制期间隔几秒续一次期。录制界面意外消失时
// （页面重画、重载）没有人来恢复，到期后自动装回，热键不至于一直失灵。
var hotkeyPauseLease = 15 * time.Second

// hotkeyLease 记着当前这次暂停的到期计时器。
type hotkeyLease struct {
	mu    sync.Mutex
	timer *time.Timer
}

// PauseHotkeys 录制组合键期间暂停自己的全部热键；再次传 true 是续期，传 false 立即恢复。
//
// 不暂停的话，按下已经被自己占用的组合键会被系统直接当成全局热键触发——启动那一条快捷方式，或者把窗口
// 藏起来——输入框里什么都录不到，想把一条的热键改给另一条就必须先取消再设。暂停期间设置照常保存
// （数据库和配置都是新的），恢复时按最新的设置和数据库重新注册。
func (a *App) PauseHotkeys(paused bool) error {
	if a.hotkey == nil || !a.hotkey.isStarted() {
		return nil
	}
	a.hotkeyPause.mu.Lock()
	if a.hotkeyPause.timer != nil {
		a.hotkeyPause.timer.Stop()
		a.hotkeyPause.timer = nil
	}
	a.hotkeyPause.mu.Unlock()
	if !paused {
		// 托盘菜单里手动停着的热键不因录制结束而恢复：那是用户明确要停的，停到他自己打开为止。
		if a.hotkeysManuallyPaused.Load() {
			return nil
		}
		_, err := a.hotkey.pause(false)
		// 再按数据库和设置对一遍：暂停期间改过的热键也走这里注册失败的话，日志里才有名字。
		a.syncHotkeys()
		return err
	}
	if _, err := a.hotkey.pause(true); err != nil {
		return err
	}
	a.hotkeyPause.mu.Lock()
	if a.hotkeyPause.timer == nil {
		var timer *time.Timer
		timer = time.AfterFunc(hotkeyPauseLease, func() { a.expireHotkeyPause(timer) })
		a.hotkeyPause.timer = timer
	}
	a.hotkeyPause.mu.Unlock()
	return nil
}

// expireHotkeyPause 租约到期：没有人续期，把热键装回来。续过期的计时器作废（回调可能已经在等锁）。
func (a *App) expireHotkeyPause(timer *time.Timer) {
	a.hotkeyPause.mu.Lock()
	if a.hotkeyPause.timer != timer {
		a.hotkeyPause.mu.Unlock()
		return
	}
	a.hotkeyPause.timer = nil
	a.hotkeyPause.mu.Unlock()
	if err := a.PauseHotkeys(false); err != nil {
		log.Println("hotkey:", err)
	}
}

// HotkeysPaused 报告全部热键此刻是不是被用户在托盘菜单里手动停着。
func (a *App) HotkeysPaused() bool {
	return a.hotkeysManuallyPaused.Load()
}

// SetHotkeysPaused 手动暂停（paused=true）或恢复全部热键：呼出 GGDesk 的和每条快捷方式自己的都算，
// 比如玩游戏、用别的软件的快捷键期间。状态只在本次运行里有效，重启后热键照常注册。
// 和录制组合键时的临时暂停互不影响：手动停着的时候，录制结束不会顺手把热键恢复掉；
// 录制进行中从托盘恢复，也只清掉手动标记，热键等录制结束再装回来。
func (a *App) SetHotkeysPaused(paused bool) error {
	a.hotkeysManuallyPaused.Store(paused)
	if a.hotkey == nil || !a.hotkey.isStarted() {
		return nil
	}
	if paused {
		_, err := a.hotkey.pause(true)
		return err
	}
	// 录制界面还开着：这时候把热键装回去，录到一半就会被自己的热键打断。
	if a.recorderPauseActive() {
		return nil
	}
	_, err := a.hotkey.pause(false)
	// 暂停期间改过设置的话，按最新的设置和数据库重新对一遍。
	a.syncHotkeys()
	return err
}

// recorderPauseActive 判断「录制组合键」的临时暂停是否还在：录制界面开着并且一直在续期。
func (a *App) recorderPauseActive() bool {
	a.hotkeyPause.mu.Lock()
	defer a.hotkeyPause.mu.Unlock()
	return a.hotkeyPause.timer != nil
}

// toggleHotkeysFromTray 托盘菜单的「暂停全部热键」：在暂停 / 恢复之间切换。
func (a *App) toggleHotkeysFromTray() {
	_ = a.SetHotkeysPaused(!a.hotkeysManuallyPaused.Load())
}

// desiredGlobalHotkey 从设置里得出「现在应该注册的全局热键」：停用时是空串。
// 没有开关这一项按启用算：老配置升级之后行为不变。
func desiredGlobalHotkey(settings map[string]string) string {
	if enabled, present := settings["hotkey_enabled"]; present && enabled != "true" {
		return ""
	}
	combo := strings.TrimSpace(settings["hotkey"])
	if combo == "" {
		combo = defaultSettings["hotkey"]
	}
	return combo
}

// currentSettings 读设置包；测试里换成不碰真实 config.ini 的实现。
func (a *App) currentSettings() (SettingsBundle, error) {
	if a.readSettings != nil {
		return a.readSettings()
	}
	return a.GetSettingsBundle()
}

// 旧版本只有一个面板快捷键。升级时仅补充未配置的默认值，不抢占已有应用和用户自选的键位。
func (a *App) availablePanelDefaults(raw map[string]string) map[string]string {
	added := map[string]string{}
	used := map[string]bool{}
	for _, key := range panelKeySettings {
		if combo, err := normalizeHotkey(raw[key]); err == nil {
			used[combo] = true
		}
	}
	for _, key := range panelKeySettings[1:] {
		if _, ok := raw[key]; ok {
			continue
		}
		combo := defaultSettings[key]
		if _, taken := a.shortcutHotkeyOwner(combo, 0); taken || used[combo] {
			added[key] = ""
		}
	}
	return added
}

func (a *App) reservePanelDefaults() {
	configMu.Lock()
	ini, err := loadINI(configFilePath())
	configMu.Unlock()
	if err != nil {
		return
	}
	for key, value := range a.availablePanelDefaults(ini["Settings"]) {
		a.saveSettingValue(key, value)
	}
}

// hotkeySetting 读配置里的全局热键；配置读不到时按默认值、启用。
func (a *App) hotkeySetting() string {
	bundle, err := a.currentSettings()
	if err != nil {
		return defaultSettings["hotkey"]
	}
	return desiredGlobalHotkey(bundle.Settings)
}

// desiredHotkeyState 汇总「现在应该生效的全部热键」：设置里的全局热键，加上库里每条没被移除的快捷方式的热键。
func (a *App) desiredHotkeyState() (hotkeyState, error) {
	bundle, err := a.currentSettings()
	if err != nil {
		return hotkeyState{}, err
	}
	state := desiredPanelKeys(bundle.Settings)
	state.Shortcuts = map[int64]string{}
	db := a.currentDB()
	if db == nil {
		return state, nil
	}
	rows, err := db.Query(`SELECT id, COALESCE(hotkey, '') FROM shortcuts
		WHERE deleted_at IS NULL AND TRIM(COALESCE(hotkey, '')) != ''`)
	if err != nil {
		return hotkeyState{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var combo string
		if err := rows.Scan(&id, &combo); err != nil {
			return hotkeyState{}, err
		}
		// 写法不规范（手改过数据库）的热键照样原样交给热键线程，由它报错，这里不替用户猜。
		if combo = strings.TrimSpace(combo); combo != "" {
			state.Shortcuts[id] = combo
		}
	}
	return state, rows.Err()
}

// syncHotkeys 让注册状态和「应该生效的热键」对齐：启动时、移除 / 恢复快捷方式、重置或还原数据库之后调用。
// 单个热键注册不上（被别的程序占了）只记日志，其余的照常生效；设置里存着的热键不动，下次启动再试。
func (a *App) syncHotkeys() {
	if a.hotkey == nil || !a.hotkey.isStarted() {
		return
	}
	state, err := a.desiredHotkeyState()
	if err != nil {
		log.Println("hotkey:", err)
		return
	}
	failures, err := a.hotkey.apply(state)
	if err != nil {
		log.Println("hotkey:", err)
		return
	}
	logHotkeyFailures(state, failures)
}

func logHotkeyFailures(state hotkeyState, failures hotkeyFailures) {
	if failures.Global != nil {
		log.Printf("hotkey: 全局热键 %s：%v", strings.TrimSpace(state.Global), failures.Global)
	}
	for id, err := range failures.Shortcuts {
		log.Printf("hotkey: 快捷方式 #%d 的热键 %s：%v", id, state.Shortcuts[id], err)
	}
}

// shortcutHotkeyOwner 查组合键 combo 是不是别的快捷方式（exceptID 以外）的热键，是就返回那一条的名字。
// 按规范形式比较，"ctrl + alt + q" 和 "Ctrl+Alt+Q" 算同一个。
func (a *App) shortcutHotkeyOwner(combo string, exceptID int64) (string, bool) {
	db := a.currentDB()
	if db == nil {
		return "", false
	}
	rows, err := db.Query(`SELECT name, COALESCE(hotkey, '') FROM shortcuts
		WHERE deleted_at IS NULL AND TRIM(COALESCE(hotkey, '')) != '' AND id != ?`, exceptID)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	for rows.Next() {
		var name, hotkey string
		if err := rows.Scan(&name, &hotkey); err != nil {
			continue
		}
		if other, err := normalizeHotkey(hotkey); err == nil && other == combo {
			return name, true
		}
	}
	return "", false
}

// SetShortcutHotkey 给一条快捷方式设全局热键；combo 留空表示取消。
// 一个组合键只能给一条快捷方式，也不能和呼出 GGDesk 的全局热键相同。
// 先注册、后写库：注册不上（被别的程序占了）时报错，原来的一切都不变。
func (a *App) SetShortcutHotkey(id int64, combo string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	shortcut, err := a.getShortcut(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("快捷方式不存在")
		}
		return err
	}
	combo = strings.TrimSpace(combo)
	if combo != "" {
		if combo, err = normalizeHotkey(combo); err != nil {
			return err
		}
	}
	if combo == strings.TrimSpace(shortcut.Hotkey) {
		return nil // 没变
	}

	next, err := a.desiredHotkeyState()
	if err != nil {
		return err
	}
	if combo != "" {
		for i, key := range next.panel() {
			if global, err := normalizeHotkey(key); err == nil && global == combo {
				return fmt.Errorf("热键 %s 和「%s」的全局热键相同，请换一个组合", combo, panelKeyLabels[i])
			}
		}
		if name, taken := a.shortcutHotkeyOwner(combo, id); taken {
			return fmt.Errorf("热键 %s 已经分给了“%s”，请换一个组合", combo, name)
		}
	}
	if combo == "" {
		delete(next.Shortcuts, id)
	} else {
		next.Shortcuts[id] = combo
	}
	if a.hotkey != nil && a.hotkey.isStarted() {
		failures, err := a.hotkey.apply(next)
		if err != nil {
			return err
		}
		if err := failures.Shortcuts[id]; err != nil {
			return err
		}
		logHotkeyFailures(next, failures)
	}

	db := a.currentDB()
	if db == nil {
		return errors.New("数据库尚未打开")
	}
	result, err := db.Exec(`UPDATE shortcuts SET hotkey = ? WHERE id = ?`, combo, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// launchFromHotkey 某条快捷方式自己的热键被按下：直接启动。启动不了（目标已丢失等）就把窗口叫到前台说明原因，
// 否则用户按了热键却什么都没发生。
func (a *App) launchFromHotkey(id int64) {
	if err := a.LaunchShortcut(id); err != nil {
		log.Printf("hotkey: 启动快捷方式 #%d 失败：%v", id, err)
		showMainWindow(a.ctx, "")
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, launchErrorEvent, err.Error())
		}
	}
}
