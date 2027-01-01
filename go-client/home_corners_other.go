//go:build !windows

package main

func (a *App) SetLauncherCorners(mode string) bool { return false }
