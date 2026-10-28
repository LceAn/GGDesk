//go:build windows

package main

import (
	"testing"
	"time"
)

func TestParseHotkeyAcceptsCommonCombos(t *testing.T) {
	cases := []struct {
		value string
		mods  uint32
		vk    uint32
	}{
		{"Ctrl+Alt+G", hotkeyModControl | hotkeyModAlt | hotkeyNoRepeat, 'G'},
		{"ctrl+shift+f1", hotkeyModControl | hotkeyModShift | hotkeyNoRepeat, 0x70},
		{"Alt+Space", hotkeyModAlt | hotkeyNoRepeat, 0x20},
		{"Win+Ctrl+9", hotkeyModWin | hotkeyModControl | hotkeyNoRepeat, '9'},
		{"  ctrl + alt + k  ", hotkeyModControl | hotkeyModAlt | hotkeyNoRepeat, 'K'},
	}
	for _, tc := range cases {
		mods, vk, err := parseHotkey(tc.value)
		if err != nil {
			t.Fatalf("parseHotkey(%q) returned %v", tc.value, err)
		}
		if mods != tc.mods || vk != tc.vk {
			t.Fatalf("parseHotkey(%q) = mods %#x vk %#x, want mods %#x vk %#x", tc.value, mods, vk, tc.mods, tc.vk)
		}
	}
}

func TestParseHotkeyRejectsIncompleteCombos(t *testing.T) {
	for _, value := range []string{"", "G", "Ctrl+Alt", "Ctrl+", "Ctrl+Alt+NotAKey", "Ctrl+Alt+F99"} {
		if _, _, err := parseHotkey(value); err == nil {
			t.Fatalf("parseHotkey(%q) should fail", value)
		}
	}
}

// TestRegisterHotkeySmoke 真正走一遍 RegisterHotKey，确认解析出来的
// 修饰符/键码能被系统接受。组合键被别的程序占用时跳过，不当成失败。
func TestRegisterHotkeySmoke(t *testing.T) {
	service := &hotkeyService{}
	if err := service.register("Ctrl+Alt+Shift+F12"); err != nil {
		t.Skipf("组合键不可用，跳过：%v", err)
	}
	procUnregisterHotKey.Call(0, hotkeyID)
}

// TestHotkeyLoopDeliversTrigger 验证独立线程上的 GetMessage 循环能收到
// WM_HOTKEY 并触发回调——这是热键真正生效的那一段。
func TestHotkeyLoopDeliversTrigger(t *testing.T) {
	triggered := make(chan struct{}, 1)
	service := &hotkeyService{onTrigger: func() {
		select {
		case triggered <- struct{}{}:
		default:
		}
	}}
	// ctx 传 nil：回调已被替换，不会走到 Wails 的窗口操作。
	service.start(nil, "Ctrl+Alt+Shift+F12")

	deadline := time.Now().Add(2 * time.Second)
	for {
		service.mu.Lock()
		tid := service.threadID
		service.mu.Unlock()
		if tid != 0 {
			procPostThreadMessageW.Call(uintptr(tid), wmHotkey, hotkeyID, 0)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("热键线程没有启动")
		}
		time.Sleep(10 * time.Millisecond)
	}

	select {
	case <-triggered:
	case <-time.After(2 * time.Second):
		t.Fatal("消息循环没有收到 WM_HOTKEY")
	}
	procUnregisterHotKey.Call(0, hotkeyID)
}
