//go:build windows

package main

import (
	"errors"
	"testing"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Fake COM objects exercise the actual WinRT ABI adapters. No activation
// factory, Windows clipboard, DPAPI profile or settings page is accessed.
func TestClipboardWinRTSnapshot(t *testing.T) {
	format, err := ole.NewHString("Text")
	if err != nil {
		t.Fatal(err)
	}
	defer ole.DeleteHString(format)
	live, reads, textReads := 0, 0, 0
	release := windows.NewCallback(func(_ *clipboardObject) uintptr {
		live--
		return 0
	})
	object := func() *clipboardObject {
		return &clipboardObject{table: &[13]uintptr{2: release}}
	}
	give := func(next *clipboardObject) uintptr {
		return windows.NewCallback(func(_ *clipboardObject, out **clipboardObject) uintptr {
			*out = next
			live++
			return 0
		})
	}
	info := object()
	info.table[7] = windows.NewCallback(func(_ *clipboardObject, state *int32) uintptr {
		*state = 1
		return 0
	})
	query := windows.NewCallback(func(_ *clipboardObject, iid *ole.GUID, out **clipboardObject) uintptr {
		if *iid != *clipboardAsyncInfo {
			return 0x80004002
		}
		*out = info
		live++
		return 0
	})
	historyOp, textOp := object(), object()
	historyOp.table[0], textOp.table[0] = query, query
	factory, history, items, item, view := object(), object(), object(), object(), object()
	var enabled byte
	var status int32
	var index uint32
	factory.table[10] = windows.NewCallback(func(_ *clipboardObject, out *byte) uintptr {
		*out = enabled
		return 0
	})
	factory.table[6] = windows.NewCallback(func(_ *clipboardObject, out **clipboardObject) uintptr {
		reads++
		live++
		*out = historyOp
		return 0
	})
	historyOp.table[8] = give(history)
	history.table[6] = windows.NewCallback(func(_ *clipboardObject, out *int32) uintptr {
		*out = status
		return 0
	})
	history.table[7] = give(items)
	items.table[7] = windows.NewCallback(func(_ *clipboardObject, out *uint32) uintptr {
		*out = 3
		return 0
	})
	items.table[6] = windows.NewCallback(func(_ *clipboardObject, i uint32, out **clipboardObject) uintptr {
		index = i
		*out = item
		live++
		return 0
	})
	item.table[7] = windows.NewCallback(func(_ *clipboardObject, out *int64) uintptr {
		*out = 116444736010000000
		return 0
	})
	item.table[8] = give(view)
	view.table[10] = windows.NewCallback(func(_ *clipboardObject, requested ole.HString, out *byte) uintptr {
		if requested != format {
			return 0x80070057
		}
		if index != 1 { // synthetic bitmap only at index 1
			*out = 1
		}
		return 0
	})
	view.table[12] = give(textOp)
	textOp.table[8] = windows.NewCallback(func(_ *clipboardObject, out *ole.HString) uintptr {
		textReads++
		if index == 2 {
			return 0x80004005
		}
		*out, err = ole.NewHString("  合成\r\n<text>  ")
		return 0
	})
	run := func(expected string) ClipboardSnapshot {
		t.Helper()
		got, readErr := factory.history(format, time.Now().Add(time.Second))
		if readErr != nil || got.Status != expected || live != 0 || err != nil {
			t.Fatalf("status=%q refs=%d errors=%v/%v", got.Status, live, readErr, err)
		}
		return got
	}
	run("disabled")
	if reads != 0 {
		t.Fatal("queried disabled clipboard")
	}
	enabled, status = 1, 1
	run("denied")
	status = 2
	run("disabled")
	if textReads != 0 {
		t.Fatal("read content without permission")
	}
	status = 0
	got := run("ok")
	if len(got.Items) != 1 || got.Items[0].TimeMS != 1000 || got.Items[0].Text != "  合成\r\n<text>  " ||
		got.Skipped != 1 || textReads != 2 {
		t.Fatalf("unexpected snapshot: %+v, text reads=%d", got, textReads)
	}
}

func TestClipboardWinRTTimeout(t *testing.T) {
	var cancelled, released int
	obj := &clipboardObject{table: new([13]uintptr)}
	obj.table[0] = windows.NewCallback(func(self *clipboardObject, _ *ole.GUID, out **clipboardObject) uintptr {
		*out = self
		return 0
	})
	obj.table[2] = windows.NewCallback(func(_ *clipboardObject) uintptr {
		released++
		return 0
	})
	obj.table[6] = windows.NewCallback(func(self *clipboardObject, out **clipboardObject) uintptr {
		*out = self
		return 0
	})
	obj.table[7] = windows.NewCallback(func(_ *clipboardObject, out *int32) uintptr {
		*out = 0
		return 0
	})
	obj.table[9] = windows.NewCallback(func(_ *clipboardObject) uintptr {
		cancelled++
		return 0
	})
	var result *clipboardObject
	err := obj.await(6, time.Now().Add(20*time.Millisecond), unsafe.Pointer(&result))
	if !errors.Is(err, errClipboardTimeout) || cancelled != 1 || released != 2 || result != nil {
		t.Fatalf("timeout: %v, cancelled=%d, released=%d", err, cancelled, released)
	}
	if clipboardFailure(err) != "timeout" || clipboardFailure(clipboardHR(0x80070005)) != "denied" ||
		clipboardFailure(clipboardHR(0x80004005)) != "unavailable" {
		t.Fatal("incorrect error mapping")
	}
}
