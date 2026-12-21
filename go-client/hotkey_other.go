//go:build !windows

package main

import (
	"context"
	"strings"
)

// hotkeyService 在非 Windows 平台是个空实现：RegisterHotKey 是 Win32 API，这里注册不了任何东西，
// 只把「现在该是什么状态」记下来，好让 app.go 无需分平台编译、设置页的逻辑在各平台一致。
type hotkeyService struct {
	started        bool
	summonPosition func() string
	global         string
	bindings       map[int64]string
	onLaunch       func(id int64)
}

func (s *hotkeyService) start(ctx context.Context, initial string) {
	s.started = true
	s.global = strings.TrimSpace(initial)
}

func (s *hotkeyService) apply(state hotkeyState) (hotkeyFailures, error) {
	if !s.started {
		return hotkeyFailures{}, errHotkeyNotRunning
	}
	s.global = strings.TrimSpace(state.Global)
	if state.Shortcuts != nil {
		s.bindings = map[int64]string{}
		for id, combo := range state.Shortcuts {
			if combo = strings.TrimSpace(combo); combo != "" {
				s.bindings[id] = combo
			}
		}
	}
	return hotkeyFailures{}, nil
}

func (s *hotkeyService) set(combo string) error {
	s.global = strings.TrimSpace(combo)
	return nil
}

// pause 非 Windows 平台没有真的热键，暂停与恢复都只是答应一声。
func (s *hotkeyService) pause(bool) (hotkeyFailures, error) {
	return hotkeyFailures{}, nil
}

func (s *hotkeyService) current() string {
	return s.global
}

func (s *hotkeyService) isStarted() bool {
	return s.started
}

func (s *hotkeyService) stop() {
	s.started = false
}

func (s *hotkeyService) toggleWindow() {}

// findGGDeskWindow 非 Windows 平台没有 Wails 主窗口句柄可查。
func findGGDeskWindow() uintptr { return 0 }

// showMainWindow 非 Windows 平台没有可用的窗口句柄，唤出交给 Wails 自己的显示路径。
func showMainWindow(ctx context.Context, _ string) {}
