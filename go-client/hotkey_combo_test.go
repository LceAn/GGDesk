package main

import (
	"errors"
	"strings"
	"testing"
)

// TestNormalizeHotkeyWritesTheCanonicalForm 覆盖组合键的规范化：修饰键大小写、顺序、多余空格都归一，
// 存盘和查冲突都靠它——否则同一个热键换个写法就查不出重复。
func TestNormalizeHotkeyWritesTheCanonicalForm(t *testing.T) {
	cases := map[string]string{
		"Ctrl+Alt+G":        "Ctrl+Alt+G",
		"  ctrl + alt + g ": "Ctrl+Alt+G",
		"Win+Ctrl+9":        "Ctrl+Win+9",
		"shift+ctrl+F1":     "Ctrl+Shift+F1",
		"Meta+Alt+Space":    "Alt+Win+Space",
		"Alt+Esc":           "Alt+Esc",
		"Ctrl+Enter":        "Ctrl+Enter",
		"Shift+Tab":         "Shift+Tab",
		"Ctrl+F24":          "Ctrl+F24",
	}
	for input, want := range cases {
		got, err := normalizeHotkey(input)
		if err != nil || got != want {
			t.Errorf("normalizeHotkey(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, bad := range []string{"", "G", "Ctrl+", "Alt", "Ctrl+Alt+F25", "Ctrl+Alt+QQ", strings.Repeat("Ctrl+Alt+G+", 12) + "K"} {
		if got, err := normalizeHotkey(bad); err == nil {
			t.Errorf("normalizeHotkey(%q) = %q, want an error", bad, got)
		}
	}
}

// TestDesiredGlobalHotkeyHonoursTheSwitch 覆盖「现在该注册的全局热键」：停用是空串；
// 老配置里没有开关这一项时按启用算，升级后行为不变。
func TestDesiredGlobalHotkeyHonoursTheSwitch(t *testing.T) {
	cases := []struct {
		settings map[string]string
		want     string
	}{
		{map[string]string{"hotkey": "Ctrl+Alt+Q", "hotkey_enabled": "true"}, "Ctrl+Alt+Q"},
		{map[string]string{"hotkey": "Ctrl+Alt+Q"}, "Ctrl+Alt+Q"},
		{map[string]string{"hotkey": "Ctrl+Alt+Q", "hotkey_enabled": "false"}, ""},
		{map[string]string{"hotkey_enabled": "False"}, ""},
		{map[string]string{}, defaultSettings["hotkey"]},
		{map[string]string{"hotkey_enabled": "true", "hotkey": " "}, defaultSettings["hotkey"]},
	}
	for _, tc := range cases {
		if got := desiredGlobalHotkey(tc.settings); got != tc.want {
			t.Errorf("desiredGlobalHotkey(%v) = %q, want %q", tc.settings, got, tc.want)
		}
	}
	if _, ok := defaultSettings["minimize_action"]; !ok || defaultSettings["minimize_action"] != "taskbar" {
		t.Fatalf("minimize_action must default to the taskbar, got %q", defaultSettings["minimize_action"])
	}
}

func TestHotkeyFailuresFailed(t *testing.T) {
	nothing := hotkeyFailures{}
	if nothing.failed() {
		t.Fatal("an empty result is not a failure")
	}
	for _, failures := range []hotkeyFailures{
		{Err: errors.New("gone")},
		{Global: errors.New("taken")},
		{Shortcuts: map[int64]error{7: errors.New("taken")}},
	} {
		if !failures.failed() {
			t.Errorf("%+v should count as a failure", failures)
		}
	}
}
