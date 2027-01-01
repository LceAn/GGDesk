//go:build windows

package main

import (
	"errors"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

var (
	clipboardCombase    = windows.NewLazySystemDLL("combase.dll")
	clipboardUninit     = clipboardCombase.NewProc("RoUninitialize")
	clipboardStringLen  = clipboardCombase.NewProc("WindowsGetStringLen")
	clipboardStringNUL  = clipboardCombase.NewProc("WindowsStringHasEmbeddedNull")
	clipboardStatics    = ole.NewGUID("c627e291-34e2-4963-8eed-93cbb0ea3d70")
	clipboardStatics2   = ole.NewGUID("d2ac1b6a-d29f-554b-b303-f0452345fe02")
	clipboardAsyncInfo  = ole.NewGUID("00000036-0000-0000-c000-000000000046")
	errClipboardTimeout = errors.New("剪贴板读取超时")
	errClipboardWinRT   = errors.New("Windows 剪贴板不可用")
)

// Windows.ApplicationModel.DataTransfer.h, asyncinfo.h. Slots 0-5 are
// IInspectable. Only the read side of the two Clipboard interfaces is used.
const (
	clipGetContent = 6  // IClipboardStatics
	clipGetHistory = 6  // IClipboardStatics2
	clipIsEnabled  = 10 // IClipboardStatics2
	clipStatus     = 6  // IClipboardHistoryItemsResult
	clipItems      = 7
	clipGetAt      = 6 // IVectorView<ClipboardHistoryItem>
	clipSize       = 7
	clipTimestamp  = 7 // IClipboardHistoryItem
	clipContent    = 8
	clipContains   = 10 // IDataPackageView
	clipGetText    = 12
	clipAsyncState = 7 // IAsyncInfo
	clipCancel     = 9
	clipResults    = 8 // IAsyncOperation<T>
)

type clipboardObject struct{ table *[13]uintptr }

func clipboardHR(hr uintptr) error {
	if int32(hr) < 0 {
		return ole.NewError(uintptr(uint32(hr)))
	}
	return nil
}

func (o *clipboardObject) release() {
	syscall.SyscallN(o.table[2], uintptr(unsafe.Pointer(o)))
}

func (o *clipboardObject) get(slot int, out unsafe.Pointer) error {
	hr, _, _ := syscall.SyscallN(o.table[slot], uintptr(unsafe.Pointer(o)), uintptr(out))
	return clipboardHR(hr)
}

func (o *clipboardObject) object(slot int) (*clipboardObject, error) {
	var next *clipboardObject
	if err := o.get(slot, unsafe.Pointer(&next)); err != nil {
		return nil, err
	}
	if next == nil {
		return nil, errClipboardWinRT
	}
	return next, nil
}

// The caller is on an MTA thread. Poll only this operation, never subscribe
// to clipboard events. All items share the same deadline.
func (o *clipboardObject) await(slot int, deadline time.Time, out unsafe.Pointer) error {
	if !time.Now().Before(deadline) {
		return errClipboardTimeout
	}
	op, err := o.object(slot)
	if err != nil {
		return err
	}
	defer op.release()
	var info *clipboardObject
	hr, _, _ := syscall.SyscallN(op.table[0], uintptr(unsafe.Pointer(op)),
		uintptr(unsafe.Pointer(clipboardAsyncInfo)), uintptr(unsafe.Pointer(&info)))
	if err := clipboardHR(hr); err != nil {
		return err
	}
	if info == nil {
		return errClipboardWinRT
	}
	defer info.release()
	for {
		var state int32
		if err := info.get(clipAsyncState, unsafe.Pointer(&state)); err != nil {
			return err
		}
		if state != 0 { // GetResults propagates the HRESULT for failed operations.
			return op.get(clipResults, out)
		}
		if !time.Now().Before(deadline) {
			syscall.SyscallN(info.table[clipCancel], uintptr(unsafe.Pointer(info)))
			return errClipboardTimeout
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (view *clipboardObject) plainText(format ole.HString, deadline time.Time) (string, error) {
	var contains byte
	hr, _, _ := syscall.SyscallN(view.table[clipContains], uintptr(unsafe.Pointer(view)),
		uintptr(format), uintptr(unsafe.Pointer(&contains)))
	if err := clipboardHR(hr); err != nil || contains == 0 {
		return "", err
	}
	var value ole.HString
	if err := view.await(clipGetText, deadline, unsafe.Pointer(&value)); err != nil {
		return "", err
	}
	defer ole.DeleteHString(value)
	n, _, _ := clipboardStringLen.Call(uintptr(value))
	if n == 0 || n > clipboardMaxText {
		return "", errClipboardText
	}
	var embedded int32
	hr, _, _ = clipboardStringNUL.Call(uintptr(value), uintptr(unsafe.Pointer(&embedded)))
	if int32(hr) < 0 || embedded != 0 {
		return "", errClipboardText
	}
	text := value.String()
	if !clipboardValidText(text) {
		return "", errClipboardText
	}
	return text, nil
}

func (items *clipboardObject) entry(i uint32, format ole.HString, deadline time.Time) (ClipboardEntry, error) {
	var item *clipboardObject
	hr, _, _ := syscall.SyscallN(items.table[clipGetAt], uintptr(unsafe.Pointer(items)),
		uintptr(i), uintptr(unsafe.Pointer(&item)))
	if err := clipboardHR(hr); err != nil {
		return ClipboardEntry{}, err
	}
	if item == nil {
		return ClipboardEntry{}, errClipboardWinRT
	}
	defer item.release()
	var ticks int64
	_ = item.get(clipTimestamp, unsafe.Pointer(&ticks))
	view, err := item.object(clipContent)
	if err != nil {
		return ClipboardEntry{}, err
	}
	defer view.release()
	text, err := view.plainText(format, deadline)
	// WinRT DateTime is in 100 ns units since 1601, not Unix milliseconds.
	ms := max(int64(0), ticks/10000-11644473600000)
	return ClipboardEntry{Text: text, TimeMS: ms}, err
}

func (factory *clipboardObject) history(format ole.HString, deadline time.Time) (ClipboardSnapshot, error) {
	result := ClipboardSnapshot{Status: "ok", Items: []ClipboardEntry{}}
	var enabled byte
	if err := factory.get(clipIsEnabled, unsafe.Pointer(&enabled)); err != nil {
		return result, err
	}
	if enabled == 0 {
		result.Status = "disabled"
		return result, nil
	}
	var history *clipboardObject
	if err := factory.await(clipGetHistory, deadline, unsafe.Pointer(&history)); err != nil {
		return result, err
	}
	if history == nil {
		return result, errClipboardWinRT
	}
	defer history.release()
	var status int32
	if err := history.get(clipStatus, unsafe.Pointer(&status)); err != nil {
		return result, err
	}
	switch status {
	case 1:
		result.Status = "denied"
		return result, nil
	case 2:
		result.Status = "disabled"
		return result, nil
	case 0:
	default:
		return result, errClipboardWinRT
	}
	items, err := history.object(clipItems)
	if err != nil {
		return result, err
	}
	defer items.release()
	var size uint32
	if err := items.get(clipSize, unsafe.Pointer(&size)); err != nil {
		return result, err
	}
	total := 0
	for i := uint32(0); i < min(size, clipboardMaxItems); i++ {
		entry, err := items.entry(i, format, deadline)
		if err != nil {
			if clipboardFailure(err) == "denied" || errors.Is(err, errClipboardTimeout) {
				return ClipboardSnapshot{}, err
			}
			result.Skipped++
			continue
		}
		if entry.Text == "" { // No Text representation. Do not request other formats.
			continue
		}
		if total+len(entry.Text) > clipboardMaxTotal {
			result.Skipped++
			continue
		}
		total += len(entry.Text)
		result.Items = append(result.Items, entry)
	}
	if size > clipboardMaxItems {
		result.Skipped += int(size - clipboardMaxItems)
	}
	return result, nil
}

func clipboardFailure(err error) string {
	var failure *ole.OleError
	switch {
	case errors.Is(err, errClipboardTimeout):
		return "timeout"
	case errors.As(err, &failure) && uint32(failure.Code()) == 0x80070005:
		return "denied"
	default:
		return "unavailable"
	}
}

func clipboardReadWindows(current bool) ClipboardSnapshot {
	snapshot, err := clipboardWinRT(current)
	if err != nil {
		return ClipboardSnapshot{Status: clipboardFailure(err), Items: []ClipboardEntry{}}
	}
	return snapshot
}

func clipboardWinRT(current bool) (ClipboardSnapshot, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if clipboardUninit.Find() != nil || clipboardStringLen.Find() != nil || clipboardStringNUL.Find() != nil {
		return ClipboardSnapshot{}, errClipboardWinRT
	}
	if err := ole.RoInitialize(1); err != nil { // RO_INIT_MULTITHREADED
		var code *ole.OleError
		if !errors.As(err, &code) || code.Code() != 1 { // S_FALSE also needs RoUninitialize.
			return ClipboardSnapshot{}, err
		}
	}
	defer clipboardUninit.Call()
	iid := clipboardStatics2
	if current {
		iid = clipboardStatics
	}
	obj, err := ole.RoGetActivationFactory("Windows.ApplicationModel.DataTransfer.Clipboard", iid)
	if err != nil {
		return ClipboardSnapshot{}, err
	}
	if obj == nil {
		return ClipboardSnapshot{}, errClipboardWinRT
	}
	factory := (*clipboardObject)(unsafe.Pointer(obj))
	defer factory.release()
	format, err := ole.NewHString("Text")
	if err != nil {
		return ClipboardSnapshot{}, err
	}
	defer ole.DeleteHString(format)
	deadline := time.Now().Add(4 * time.Second)
	if !current {
		return factory.history(format, deadline)
	}
	view, err := factory.object(clipGetContent)
	if err != nil {
		return ClipboardSnapshot{}, err
	}
	defer view.release()
	text, err := view.plainText(format, deadline)
	if err != nil || text == "" {
		return ClipboardSnapshot{}, err
	}
	return ClipboardSnapshot{Status: "ok", Items: []ClipboardEntry{{Text: text}}}, nil
}
