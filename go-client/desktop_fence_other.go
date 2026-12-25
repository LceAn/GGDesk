//go:build !windows

package main

import "errors"

// 非 Windows 上没有桌面格子。四个入口都在，一律回答「这个系统上没有」，界面照常能开。
var errFenceUnsupported = errors.New("这个系统上没有桌面格子")

// saveSetting 只是为了让 App 的接线在各平台上长得一样；这里没有人调用它。
type desktopFenceService struct {
	saveSetting func(key, value string)
	progress    func(stage string, done, total int)
}

func newDesktopFenceService() *desktopFenceService { return &desktopFenceService{} }

func (s *desktopFenceService) start()    {}
func (s *desktopFenceService) shutdown() {}

func (s *desktopFenceService) state() DesktopFenceState {
	return DesktopFenceState{Kinds: map[string]int{}, Boxes: []FenceBox{}, Icons: []DesktopIcon{}, Plan: []FenceBox{}}
}

func (s *desktopFenceService) setEnabled(bool) error { return errFenceUnsupported }

func (s *desktopFenceService) setColumns(int) error { return errFenceUnsupported }

func (s *desktopFenceService) organize() (DesktopFenceReport, error) {
	return DesktopFenceReport{}, errFenceUnsupported
}

func (s *desktopFenceService) restore() (int, error) { return 0, errFenceUnsupported }
