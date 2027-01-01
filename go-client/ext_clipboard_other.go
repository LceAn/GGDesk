//go:build !windows

package main

import "errors"

// Never fall back to storing clipboard data unprotected on another platform.
func clipboardLocalStore() clipboardStore { return clipboardStore{} }

func clipboardReadWindows(current bool) ClipboardSnapshot {
	return ClipboardSnapshot{Status: "unavailable", Items: []ClipboardEntry{}}
}

func clipboardOpenSettings() error { return errors.New("仅 Windows 支持剪贴板设置") }
