//go:build windows

package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestSingleInstanceMutexIsExclusive 验证同名互斥量只能被创建一次，
// 这正是「第二个实例退出」的判定依据。
func TestSingleInstanceMutexIsExclusive(t *testing.T) {
	name, err := windows.UTF16PtrFromString(`Local\GGDeskSingleInstanceTest`)
	if err != nil {
		t.Fatal(err)
	}
	first, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		t.Fatalf("first CreateMutex: %v", err)
	}
	defer windows.CloseHandle(first)

	if _, err := windows.CreateMutex(nil, false, name); err != windows.ERROR_ALREADY_EXISTS {
		t.Fatalf("second CreateMutex = %v, want ERROR_ALREADY_EXISTS", err)
	}
}
