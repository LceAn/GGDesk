package main

import (
	"strings"
	"testing"
)

// settingsWith 造一份设置包（补上默认值），只改给出的几项。
func settingsWith(overrides map[string]string) map[string]string {
	return mergeDefaults(overrides, defaultSettings)
}

// TestSetShortcutHotkeyStoresCanonicalAndRejectsConflicts 不带热键线程，只走校验与存盘：
// 写法规范化、同一组合键不能给两条、不能和全局热键相同、无效写法不存、取消与不存在的条目。
func TestSetShortcutHotkeyStoresCanonicalAndRejectsConflicts(t *testing.T) {
	app := newShortcutFixture(t)
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey": "Ctrl+Alt+Shift+F23", "hotkey_enabled": "true"})}, nil
	}
	for id := int64(1); id <= 3; id++ {
		insertShortcut(t, app, id, "程序"+string(rune('0'+id)), "app.exe", "custom", int(id))
	}

	if err := app.SetShortcutHotkey(1, "  ctrl + alt + q "); err != nil {
		t.Fatalf("SetShortcutHotkey: %v", err)
	}
	if got := mustShortcut(t, app, 1).Hotkey; got != "Ctrl+Alt+Q" {
		t.Fatalf("stored hotkey = %q, want the canonical form", got)
	}
	// 列表查询也要把热键带出来，界面上显示的就是它。
	listed, err := app.ListShortcuts(ShortcutFilter{SortBy: "name"})
	if err != nil || len(listed) != 3 || listed[0].Hotkey != "Ctrl+Alt+Q" {
		t.Fatalf("ListShortcuts = %+v, %v", listed, err)
	}

	if err := app.SetShortcutHotkey(2, "Ctrl+Alt+Q"); err == nil || !strings.Contains(err.Error(), "程序1") {
		t.Fatalf("the same combo on another shortcut must name its owner, got %v", err)
	}
	if err := app.SetShortcutHotkey(2, "Ctrl+Alt+Shift+F23"); err == nil || !strings.Contains(err.Error(), "全局热键") {
		t.Fatalf("the global hotkey must not be handed out, got %v", err)
	}
	if err := app.SetShortcutHotkey(2, "Q"); err == nil {
		t.Fatal("a combo without a modifier must be rejected")
	}
	if got := mustShortcut(t, app, 2).Hotkey; got != "" {
		t.Fatalf("a rejected hotkey must not be stored, got %q", got)
	}

	// 全局热键停用时，它那个组合键就可以分给快捷方式。
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"hotkey": "Ctrl+Alt+Shift+F23", "hotkey_enabled": "false"})}, nil
	}
	if err := app.SetShortcutHotkey(2, "Ctrl+Alt+Shift+F23"); err != nil {
		t.Fatalf("with the global hotkey disabled its combo is free: %v", err)
	}

	// 取消：留空。再对同一条重复设置同样的值不算改动。
	if err := app.SetShortcutHotkey(1, ""); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	if got := mustShortcut(t, app, 1).Hotkey; got != "" {
		t.Fatalf("cleared hotkey = %q", got)
	}
	if err := app.SetShortcutHotkey(2, "Ctrl+Alt+Shift+F23"); err != nil {
		t.Fatalf("setting the same value again: %v", err)
	}

	if err := app.SetShortcutHotkey(99, "Ctrl+Alt+Q"); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("a missing shortcut must be reported, got %v", err)
	}
	// 已移除（软删除）的条目不能再设。
	if err := app.DeleteShortcut(3); err != nil {
		t.Fatal(err)
	}
	if err := app.SetShortcutHotkey(3, "Ctrl+Alt+Q"); err == nil {
		t.Fatal("a removed shortcut must not accept a hotkey")
	}
}

// TestApplyHotkeySettingRejectsInvalidCombos 写法不对的新组合键不存，退回原来那一个；
// 什么都没改时不报错，即使存着的组合键本来就不规范（手改过配置）。
func TestApplyHotkeySettingRejectsInvalidCombos(t *testing.T) {
	app := newShortcutFixture(t)
	stored := settingsWith(map[string]string{"hotkey": "Ctrl+Alt+G", "hotkey_enabled": "false"})

	next := settingsWith(map[string]string{"hotkey": "Ctrl+Alt+", "hotkey_enabled": "true"})
	if err := app.applyHotkeySetting(next, stored); err == nil {
		t.Fatal("an invalid combo must be rejected")
	}
	if next["hotkey"] != "Ctrl+Alt+G" {
		t.Fatalf("an invalid combo must not be stored, got %q", next["hotkey"])
	}
	unchanged := settingsWith(map[string]string{"hotkey": "Ctrl+Alt+", "hotkey_enabled": "true"})
	if err := app.applyHotkeySetting(unchanged, unchanged); err != nil {
		t.Fatalf("nothing changed, nothing to report: %v", err)
	}
}

// mustShortcut 读一条快捷方式（测试辅助）。
func mustShortcut(t *testing.T, app *App, id int64) Shortcut {
	t.Helper()
	shortcut, err := app.getShortcut(id)
	if err != nil {
		t.Fatalf("getShortcut(%d): %v", id, err)
	}
	return shortcut
}

// TestPauseHotkeysIsHarmlessWithoutTheService 热键服务没起来时暂停 / 恢复什么都不做，也不报错。
func TestPauseHotkeysIsHarmlessWithoutTheService(t *testing.T) {
	for _, app := range []*App{{}, {hotkey: &hotkeyService{}}} {
		if err := app.PauseHotkeys(true); err != nil {
			t.Fatalf("pause: %v", err)
		}
		if err := app.PauseHotkeys(false); err != nil {
			t.Fatalf("resume: %v", err)
		}
	}
}
