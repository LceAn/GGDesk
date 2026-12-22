//go:build !windows

package main

import "errors"

// 非 Windows 上没有鼠标边角触发：设置的读写照常（配置文件是通用的），只是没有人去看鼠标。
var errCornerUnsupported = errors.New("这个系统上没有鼠标边角触发")

// hotCornerService 只是为了让 App 的接线在各平台上长得一样。
// run 只是为了让 App 的接线在各平台上长得一样；这里没有人调用它。
type hotCornerService struct {
	run func(corner hotCorner, action cornerAction)
}

func newHotCornerService() *hotCornerService { return &hotCornerService{} }

func (s *hotCornerService) start(HotCornerSettings) {}

func (s *hotCornerService) apply(HotCornerSettings) {}

func (s *hotCornerService) shutdown() {}

func (a *App) windowInForeground() bool { return false }

func toggleDesktop() error { return errCornerUnsupported }
