//go:build windows

package main

import (
	"strings"
	"testing"
	"time"
)

// TestApplyHotkeySettingRefusesAComboOwnedByAShortcut 全局热键不能和某条快捷方式的热键相同，
// 被拒绝时两项设置原样不动。
func TestApplyHotkeySettingRefusesAComboOwnedByAShortcut(t *testing.T) {
	app := newShortcutFixture(t)
	app.hotkey = startHotkeyService(t, nil)
	insertShortcut(t, app, 5, "QQ", "QQ.exe", "custom", 5)
	if _, err := app.db.Exec(`UPDATE shortcuts SET hotkey = 'Ctrl+Alt+Q' WHERE id = 5`); err != nil {
		t.Fatal(err)
	}

	stored := settingsWith(map[string]string{"hotkey": "Ctrl+Alt+G", "hotkey_enabled": "false"})
	next := settingsWith(map[string]string{"hotkey": "ctrl+alt+q", "hotkey_enabled": "true"})
	err := app.applyHotkeySetting(next, stored)
	if err == nil || !strings.Contains(err.Error(), "QQ") {
		t.Fatalf("the global hotkey must not take a shortcut's combo, got %v", err)
	}
	if next["hotkey"] != "Ctrl+Alt+G" || next["hotkey_enabled"] != "false" || app.hotkey.current() != "" {
		t.Fatalf("settings must roll back and nothing be registered: hotkey = %q, enabled = %q, current = %q",
			next["hotkey"], next["hotkey_enabled"], app.hotkey.current())
	}
}

// TestSetShortcutHotkeyRegistersAndFollowsDeleteUndo 带真实的热键线程：设置即注册，移除即注销（行上的热键留着），
// 撤销移除时装回，取消后注销并清空。
func TestSetShortcutHotkeyRegistersAndFollowsDeleteUndo(t *testing.T) {
	service := startHotkeyService(t, nil)
	combo := claimHotkeyCombos(t, service, 0)[0]
	if failures, _ := service.apply(hotkeyState{Shortcuts: map[int64]string{}}); failures.failed() {
		t.Fatalf("releasing = %+v", failures)
	}
	app := newShortcutFixture(t)
	app.hotkey = service
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey_enabled": "false"})}, nil
	}
	insertShortcut(t, app, 1, "记事本", "notepad.exe", "custom", 1)
	insertShortcut(t, app, 2, "计算器", "calc.exe", "custom", 2)

	if err := app.SetShortcutHotkey(1, combo); err != nil {
		t.Fatalf("SetShortcutHotkey: %v", err)
	}
	if got := service.registeredShortcuts(); len(got) != 1 || got[1] != combo {
		t.Fatalf("registered = %v, want shortcut 1 on %s", got, combo)
	}
	// 同一个组合键给另一条：数据库和注册状态都不变。
	if err := app.SetShortcutHotkey(2, combo); err == nil || !strings.Contains(err.Error(), "记事本") {
		t.Fatalf("a taken combo must be refused naming its owner, got %v", err)
	}
	if len(service.registeredShortcuts()) != 1 || mustShortcut(t, app, 2).Hotkey != "" {
		t.Fatalf("a refused hotkey must change nothing: registered = %v", service.registeredShortcuts())
	}

	// 移除：热键随即注销，行上还留着，撤销时装回。
	if err := app.DeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	if len(service.registeredShortcuts()) != 0 || mustShortcutRaw(t, app, 1) != combo {
		t.Fatalf("after removing: registered = %v", service.registeredShortcuts())
	}
	if err := app.UndoDeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	if got := service.registeredShortcuts(); len(got) != 1 || got[1] != combo {
		t.Fatalf("after undo: registered = %v", got)
	}

	// 取消：注销并清空。
	if err := app.SetShortcutHotkey(1, ""); err != nil {
		t.Fatal(err)
	}
	if len(service.registeredShortcuts()) != 0 || mustShortcut(t, app, 1).Hotkey != "" {
		t.Fatalf("after clearing: registered = %v", service.registeredShortcuts())
	}
}

// mustShortcutRaw 读一行上存着的热键，不管这行是不是已经软删除。
func mustShortcutRaw(t *testing.T, app *App, id int64) string {
	t.Helper()
	var hotkey string
	if err := app.db.QueryRow(`SELECT COALESCE(hotkey, '') FROM shortcuts WHERE id = ?`, id).Scan(&hotkey); err != nil {
		t.Fatal(err)
	}
	return hotkey
}

// TestApplyHotkeySettingRegistersAndRollsBack 带真实的热键线程：启用即注册、停用即注销；
// 要启用的组合键被别的程序占着时回滚成停用，改组合键失败时退回原来的组合键；新写法存成规范形式。
func TestApplyHotkeySettingRegistersAndRollsBack(t *testing.T) {
	occupant := startHotkeyService(t, nil)
	taken, free := "", ""
	if claimed := claimHotkeyCombos(t, occupant, 90, 91); len(claimed) == 2 {
		taken, free = claimed[0], claimed[1]
	}
	// occupant 继续占着 taken，把 free 还出去。
	if failures, _ := occupant.apply(hotkeyState{Shortcuts: map[int64]string{90: taken}}); failures.failed() {
		t.Fatalf("releasing = %+v", failures)
	}
	app := &App{hotkey: startHotkeyService(t, nil)}

	disabled := settingsWith(map[string]string{"hotkey_enabled": "false", "hotkey": free})
	enabled := settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": free})
	if err := app.applyHotkeySetting(enabled, disabled); err != nil {
		t.Fatalf("enabling: %v", err)
	}
	if app.hotkey.current() != free {
		t.Fatalf("after enabling current = %q, want %q", app.hotkey.current(), free)
	}
	// 停用：注销，组合键留着。
	if err := app.applyHotkeySetting(disabled, enabled); err != nil {
		t.Fatalf("disabling: %v", err)
	}
	if app.hotkey.current() != "" || disabled["hotkey"] != free {
		t.Fatalf("after disabling: current = %q, hotkey = %q", app.hotkey.current(), disabled["hotkey"])
	}
	// 启用一个被占用的组合键：失败，回滚成停用、组合键还是原来那个。
	want := settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": taken})
	err := app.applyHotkeySetting(want, disabled)
	if err == nil || !strings.Contains(err.Error(), taken) {
		t.Fatalf("a taken combo must be reported, got %v", err)
	}
	if want["hotkey_enabled"] != "false" || want["hotkey"] != free || app.hotkey.current() != "" {
		t.Fatalf("settings must roll back: enabled = %q hotkey = %q current = %q", want["hotkey_enabled"], want["hotkey"], app.hotkey.current())
	}
	// 启用 free 之后改成被占用的 taken：失败，组合键退回 free，注册状态不变。
	if err := app.applyHotkeySetting(settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": free}), disabled); err != nil {
		t.Fatal(err)
	}
	change := settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": taken})
	if err := app.applyHotkeySetting(change, enabled); err == nil {
		t.Fatal("switching to a taken combo must fail")
	}
	if change["hotkey"] != free || app.hotkey.current() != free {
		t.Fatalf("after a failed change: hotkey = %q current = %q", change["hotkey"], app.hotkey.current())
	}
	// 同一个组合键换个写法：存成规范形式，注册状态不动，也不报错。
	relabelled := settingsWith(map[string]string{"hotkey_enabled": "true", "hotkey": strings.ToLower(strings.ReplaceAll(free, "+", " + "))})
	if err := app.applyHotkeySetting(relabelled, enabled); err != nil {
		t.Fatalf("relabelled combo: %v", err)
	}
	if relabelled["hotkey"] != free || app.hotkey.current() != free {
		t.Fatalf("relabelled = %q, current = %q", relabelled["hotkey"], app.hotkey.current())
	}
}

// TestPauseHotkeysFollowsLaterChangesAndExpires 绑定层：暂停后热键线程上什么都没注册；暂停期间给快捷方式设的
// 热键到恢复时才注册上，被别的线程占着的组合键照旧当场拒绝；暂停后没人续期，租约到期自动恢复，续了期就保持暂停。
func TestPauseHotkeysFollowsLaterChangesAndExpires(t *testing.T) {
	previous := hotkeyPauseLease
	hotkeyPauseLease = 400 * time.Millisecond
	t.Cleanup(func() { hotkeyPauseLease = previous })

	service := startHotkeyService(t, nil)
	combos := claimHotkeyCombos(t, service, 70, 71, 72)
	if len(combos) != 3 {
		t.Skipf("候选组合键都被占用了，跳过（已拿到 %d/3）", len(combos))
	}
	global, combo, taken := combos[0], combos[1], combos[2]
	app := newShortcutFixture(t)
	app.hotkey = service
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey": global, "hotkey_enabled": "true"})}, nil
	}
	insertShortcut(t, app, 1, "记事本", "notepad.exe", "custom", 1)
	insertShortcut(t, app, 2, "计算器", "calc.exe", "custom", 2)
	// 没暂停时恢复：无害，顺手把设置里的全局热键装上。
	if err := app.PauseHotkeys(false); err != nil {
		t.Fatal(err)
	}
	if service.current() != global {
		t.Fatalf("global = %q, want %q", service.current(), global)
	}

	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	if service.current() != "" {
		t.Fatalf("the global hotkey must be released while paused, got %q", service.current())
	}
	// 暂停期间设的热键：存库成功，恢复后才注册。
	if err := app.SetShortcutHotkey(1, combo); err != nil {
		t.Fatalf("setting a hotkey while paused: %v", err)
	}
	if got := service.registeredShortcuts(); len(got) != 0 {
		t.Fatalf("nothing may be registered while paused: %v", got)
	}
	// 被别的线程占着的组合键照旧当场拒绝，库里不留。
	occupant := startHotkeyService(t, nil)
	if failures, err := occupant.apply(hotkeyState{Shortcuts: map[int64]string{90: taken}}); err != nil || failures.failed() {
		t.Fatalf("occupant: %+v, %v", failures, err)
	}
	if err := app.SetShortcutHotkey(2, taken); err == nil {
		t.Fatal("a combo held by another program must be refused even while paused")
	}
	if stored := mustShortcut(t, app, 2).Hotkey; stored != "" {
		t.Fatalf("a refused hotkey must not be stored, got %q", stored)
	}

	if err := app.PauseHotkeys(false); err != nil {
		t.Fatal(err)
	}
	if service.current() != global {
		t.Fatalf("after resuming global = %q, want %q", service.current(), global)
	}
	if got := service.registeredShortcuts(); len(got) != 1 || got[1] != combo {
		t.Fatalf("after resuming shortcuts = %v, want {1: %s}", got, combo)
	}

	// 租约：暂停后不再续期，到期自己恢复。
	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && service.current() != global {
		time.Sleep(20 * time.Millisecond)
	}
	if service.current() != global || len(service.registeredShortcuts()) != 1 {
		t.Fatalf("the lease must restore the hotkeys by itself: global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}
	// 续了期就保持暂停：到期时间往后挪。
	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(hotkeyPauseLease / 2)
	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(hotkeyPauseLease / 2)
	if service.current() != "" {
		t.Fatalf("a renewed lease must keep the hotkeys paused, got %q", service.current())
	}
	if err := app.PauseHotkeys(false); err != nil {
		t.Fatal(err)
	}
	if service.current() != global {
		t.Fatalf("after the final resume global = %q, want %q", service.current(), global)
	}
}

// TestManualHotkeyPauseOutlivesRecorderPause 托盘菜单的「暂停全部热键」一直停到用户自己恢复：
// 录制组合键的临时暂停开始、结束都不改变它，租约到期也不会把热键装回去；恢复之后按最新的状态注册。
func TestManualHotkeyPauseOutlivesRecorderPause(t *testing.T) {
	service := startHotkeyService(t, nil)
	combos := claimHotkeyCombos(t, service, 0, 80)
	global, combo := combos[0], combos[1]
	if failures, _ := service.apply(hotkeyState{Shortcuts: map[int64]string{80: combo}}); failures.failed() {
		t.Fatalf("keeping 80 = %+v", failures)
	}
	app := newShortcutFixture(t)
	app.hotkey = service
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey": global, "hotkey_enabled": "true"})}, nil
	}
	insertShortcut(t, app, 1, "记事本", "notepad.exe", "custom", 1)
	if err := app.SetShortcutHotkey(1, combo); err != nil {
		t.Fatal(err)
	}
	app.syncHotkeys()
	if service.current() != global || len(service.registeredShortcuts()) != 1 {
		t.Fatalf("global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}

	// 手动暂停：全局的和每条快捷方式自己的全部注销。
	if err := app.SetHotkeysPaused(true); err != nil {
		t.Fatal(err)
	}
	if !app.HotkeysPaused() || service.current() != "" || len(service.registeredShortcuts()) != 0 {
		t.Fatalf("paused = %v, global = %q, shortcuts = %v", app.HotkeysPaused(), service.current(), service.registeredShortcuts())
	}
	// 录制组合键的暂停 / 恢复走一轮：仍然停着。
	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	if err := app.PauseHotkeys(false); err != nil {
		t.Fatal(err)
	}
	if !app.HotkeysPaused() || service.current() != "" {
		t.Fatalf("结束录制不该恢复手动停掉的热键：paused = %v, global = %q", app.HotkeysPaused(), service.current())
	}
	// 暂停期间改设置：存库成功，恢复后才注册。
	if err := app.SetShortcutHotkey(1, ""); err != nil {
		t.Fatal(err)
	}
	// 恢复：按最新的设置和数据库对一遍。
	if err := app.SetHotkeysPaused(false); err != nil {
		t.Fatal(err)
	}
	if app.HotkeysPaused() || service.current() != global || len(service.registeredShortcuts()) != 0 {
		t.Fatalf("paused = %v, global = %q, shortcuts = %v", app.HotkeysPaused(), service.current(), service.registeredShortcuts())
	}
	// 热键服务没起来时也只是记下状态，不报错。
	bare := &App{hotkey: &hotkeyService{}}
	if err := bare.SetHotkeysPaused(true); err != nil || !bare.HotkeysPaused() {
		t.Fatalf("err = %v, paused = %v", err, bare.HotkeysPaused())
	}
	bare.toggleHotkeysFromTray()
	if bare.HotkeysPaused() {
		t.Fatal("托盘菜单再点一次应当恢复")
	}
}

// TestTrayResumeDuringRecordingWaitsForTheRecorder 录制组合键进行中从托盘恢复热键：
// 只清掉手动标记，热键要等录制结束才装回来，否则录到一半会被自己的热键打断。
func TestTrayResumeDuringRecordingWaitsForTheRecorder(t *testing.T) {
	service := startHotkeyService(t, nil)
	global := claimHotkeyCombos(t, service, 0, 80)[0]
	app := newShortcutFixture(t)
	app.hotkey = service
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey": global, "hotkey_enabled": "true"})}, nil
	}
	app.syncHotkeys()
	if service.current() != global {
		t.Fatalf("global = %q, want %q", service.current(), global)
	}
	if err := app.SetHotkeysPaused(true); err != nil {
		t.Fatal(err)
	}
	if app.recorderPauseActive() {
		t.Fatal("没有录制时不该有临时暂停")
	}
	// 录制界面打开（临时暂停 + 租约），这时用户从托盘点了「恢复」。
	if err := app.PauseHotkeys(true); err != nil {
		t.Fatal(err)
	}
	if !app.recorderPauseActive() {
		t.Fatal("录制期间应当有临时暂停")
	}
	if err := app.SetHotkeysPaused(false); err != nil {
		t.Fatal(err)
	}
	if app.HotkeysPaused() {
		t.Fatal("托盘恢复之后手动标记应当清掉")
	}
	if service.current() != "" {
		t.Fatalf("录制进行中不该把热键装回去：global = %q", service.current())
	}
	// 录制结束：这时才装回去。
	if err := app.PauseHotkeys(false); err != nil {
		t.Fatal(err)
	}
	if app.recorderPauseActive() || service.current() != global {
		t.Fatalf("录制结束后热键应当恢复：recorder pause = %v, global = %q", app.recorderPauseActive(), service.current())
	}
}
