//go:build !windows

package main

import "errors"

type unsupportedDesktop struct{}

func platformDesktop() migrationDesktop { return unsupportedDesktop{} }
func (unsupportedDesktop) hidden() (bool, error) {
	return false, errors.New("桌面图标仅支持 Windows")
}
func (unsupportedDesktop) capture() (desktopCapture, error) {
	return desktopCapture{}, errors.New("桌面迁移仅支持 Windows")
}
func (unsupportedDesktop) setHidden(bool) error { return errors.New("桌面迁移仅支持 Windows") }
