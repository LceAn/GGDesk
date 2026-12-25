//go:build !windows

package main

import "context"

// trayService 在非 Windows 平台是个空实现：Shell_NotifyIconW 是 Win32 API，
// 这里只需要保证接口存在，好让 app.go 无需分平台编译。
type trayService struct {
	// onExit 与 Windows 版一致（菜单里「退出 GGDesk」的动作）；这里没有菜单，只是让 app.go 不必分平台。
	onExit         func()
	onSettings     func()
	onDesktop      func()
	paused         func() bool
	togglePause    func()
	summonPosition func() string
}

func (t *trayService) start(context.Context) {}

func (t *trayService) stop() {}

func (t *trayService) exit() {}
