//go:build windows

package main

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDesktopShellFileInfoConcurrent(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := shellFileInfo("bad\x00path", shellGetIcon); ok {
		t.Fatal("invalid input reached Shell")
	}
	dir := t.TempDir()
	var group sync.WaitGroup
	for _, path := range []string{exe, dir, exe, dir} {
		group.Go(func() {
			for i := 0; i < 5; i++ {
				if name := shellDisplayName(path); name == "" {
					t.Errorf("missing display name for %s on iteration %d", path, i)
					return
				}
				icon := extractHIcon(path)
				if icon == 0 {
					t.Errorf("missing Shell icon for %s on iteration %d", path, i)
					return
				}
				procDestroyIcon.Call(icon)
			}
		})
	}
	group.Wait()
}

func TestDesktopShellNestedInitialization(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Observe the actual apartment before entering and after leaving both scopes.
	check := ole32.NewProc("CoGetApartmentType")
	state := func() uintptr {
		var apartment, qualifier int32
		hr, _, _ := check.Call(uintptr(unsafe.Pointer(&apartment)), uintptr(unsafe.Pointer(&qualifier)))
		return hr
	}
	before := state()
	called := false
	withComShell(func() {
		id := windows.GetCurrentThreadId()
		withComShell(func() {
			called = true
			if windows.GetCurrentThreadId() != id || state() != 0 {
				t.Error("nested Shell lookup left its COM apartment")
			}
		})
		if state() != 0 {
			t.Error("nested release uninitialized the outer scope")
		}
	})
	if !called || state() != before {
		t.Fatal("COM state changed across nested lookups")
	}
}
