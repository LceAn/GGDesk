//go:build !windows

package main

// platformSystemIsDark 在非 Windows 上按浅色算。
func platformSystemIsDark() bool {
	return false
}
