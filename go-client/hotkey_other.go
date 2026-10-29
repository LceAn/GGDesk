//go:build !windows

package main

import (
	"context"
	"errors"
)

// hotkeyService 在非 Windows 平台是个空实现：RegisterHotKey 是 Win32 API，
// 这里只需要保证接口存在，好让 app.go 无需分平台编译。
type hotkeyService struct {
	active string
}

func (s *hotkeyService) start(ctx context.Context, initial string) {
	s.active = initial
}

func (s *hotkeyService) set(combo string) error {
	s.active = combo
	return nil
}

func (s *hotkeyService) current() string {
	return s.active
}

func (s *hotkeyService) toggleWindow() {}
