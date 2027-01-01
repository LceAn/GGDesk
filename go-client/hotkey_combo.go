package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// 热键组合键的解析与规范化，以及热键服务的输入输出类型。
// 和平台无关：校验用户填的组合键、比较两个组合键是不是同一个，在哪个平台上都要做。

const (
	hotkeyModAlt      = 0x0001
	hotkeyModControl  = 0x0002
	hotkeyModShift    = 0x0004
	hotkeyModWin      = 0x0008
	hotkeyNoRepeat    = 0x4000 // MOD_NOREPEAT：按住不放只触发一次
	hotkeyMaxComboLen = 40
)

// errHotkeyNotRunning 表示热键线程还没起来（或已经停了），这次切换没有执行。
var errHotkeyNotRunning = errors.New("热键服务尚未启动")

// hotkeyState 是「现在应该生效的热键」：Global 为空表示全局热键不注册（停用）；
// Shortcuts 是各个快捷方式自己的启动热键（快捷方式 id → 组合键），值为空或不在表里表示没有。
type hotkeyState struct {
	Global    string
	Hide      string
	Search    string
	Shortcuts map[int64]string
}

// 三个动作与快捷方式共用同一条注册线程和暂停租约。
var panelKeySettings = [...]string{"hotkey", "hotkey_hide", "hotkey_search"}
var panelKeyLabels = [...]string{"唤出 / 收起面板", "收起面板", "唤出搜索"}

func (h hotkeyState) panel() [3]string {
	return [3]string{h.Global, h.Hide, h.Search}
}

func desiredPanelKeys(settings map[string]string) hotkeyState {
	h := hotkeyState{Global: desiredGlobalHotkey(settings)}
	if h.Global != "" {
		h.Hide = strings.TrimSpace(settings["hotkey_hide"])
		h.Search = strings.TrimSpace(settings["hotkey_search"])
	}
	return h
}

// hotkeyFailures 是一次切换里没切成的项：没列在表里的项都已经切好。
// Global 为 nil 表示全局热键已是想要的状态。Err 非空表示这次切换根本没执行（服务没起来）。
type hotkeyFailures struct {
	Global    error
	Shortcuts map[int64]error
	Err       error
}

// failed 报告这次切换有没有哪一项没成。
func (f hotkeyFailures) failed() bool {
	return f.Err != nil || f.Global != nil || len(f.Shortcuts) > 0
}

// failShortcut 记下某条快捷方式的热键没切成。
func (f *hotkeyFailures) failShortcut(id int64, err error) {
	if f.Shortcuts == nil {
		f.Shortcuts = map[int64]error{}
	}
	f.Shortcuts[id] = err
}

// parseHotkey 把 "Ctrl+Alt+G" 之类的写法解析成 Win32 的修饰符与虚拟键码。
func parseHotkey(value string) (uint32, uint32, error) {
	clean := strings.TrimSpace(value)
	if clean == "" {
		return 0, 0, errors.New("热键不能为空")
	}
	if len(clean) > hotkeyMaxComboLen {
		return 0, 0, errors.New("热键写得太长了，例如 Ctrl+Alt+G")
	}
	var mods uint32
	var vk uint32
	for _, token := range strings.Split(clean, "+") {
		part := strings.ToLower(strings.TrimSpace(token))
		switch part {
		case "ctrl", "control":
			mods |= hotkeyModControl
			continue
		case "alt":
			mods |= hotkeyModAlt
			continue
		case "shift":
			mods |= hotkeyModShift
			continue
		case "win", "meta", "super":
			mods |= hotkeyModWin
			continue
		}
		if vk != 0 {
			return 0, 0, errors.New("热键只能包含一个主键")
		}
		switch part {
		case "space":
			vk = 0x20
		case "enter", "return":
			vk = 0x0D
		case "esc", "escape":
			vk = 0x1B
		case "tab":
			vk = 0x09
		case "":
			return 0, 0, errors.New("热键里有空的按键，检查是否多写了 +")
		default:
			switch {
			case len(part) == 1 && part[0] >= 'a' && part[0] <= 'z':
				vk = uint32(part[0] - 'a' + 'A')
			case len(part) == 1 && part[0] >= '0' && part[0] <= '9':
				vk = uint32(part[0])
			case strings.HasPrefix(part, "f"):
				n, err := strconv.Atoi(part[1:])
				if err != nil || n < 1 || n > 24 {
					return 0, 0, fmt.Errorf("无法识别按键 %q", token)
				}
				vk = uint32(0x70 + n - 1)
			default:
				return 0, 0, fmt.Errorf("无法识别按键 %q", token)
			}
		}
	}
	if vk == 0 {
		return 0, 0, errors.New("热键需要一个主键，例如 Ctrl+Alt+G")
	}
	if mods == 0 {
		return 0, 0, errors.New("热键至少需要一个修饰键（Ctrl / Alt / Shift / Win）")
	}
	return mods | hotkeyNoRepeat, vk, nil
}

// formatHotkey 把修饰符与虚拟键码写回 "Ctrl+Alt+G" 的样子，修饰键固定按 Ctrl、Alt、Shift、Win 排。
func formatHotkey(mods, vk uint32) string {
	parts := []string{}
	for _, entry := range []struct {
		flag uint32
		name string
	}{
		{hotkeyModControl, "Ctrl"},
		{hotkeyModAlt, "Alt"},
		{hotkeyModShift, "Shift"},
		{hotkeyModWin, "Win"},
	} {
		if mods&entry.flag != 0 {
			parts = append(parts, entry.name)
		}
	}
	return strings.Join(append(parts, hotkeyKeyName(vk)), "+")
}

// hotkeyKeyName 是虚拟键码在组合键里的写法。
func hotkeyKeyName(vk uint32) string {
	switch vk {
	case 0x20:
		return "Space"
	case 0x0D:
		return "Enter"
	case 0x1B:
		return "Esc"
	case 0x09:
		return "Tab"
	}
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		return string(rune(vk))
	case vk >= 0x70 && vk <= 0x70+23:
		return "F" + strconv.Itoa(int(vk-0x70)+1)
	}
	return strconv.FormatUint(uint64(vk), 10)
}

// normalizeHotkey 校验组合键并写成规范形式："win + ctrl + 9"、"Win+Ctrl+9" 都变成 "Ctrl+Win+9"。
// 存盘和比较冲突都用规范形式，否则同一个热键换个写法就查不出重复。
func normalizeHotkey(value string) (string, error) {
	mods, vk, err := parseHotkey(value)
	if err != nil {
		return "", err
	}
	return formatHotkey(mods, vk), nil
}
