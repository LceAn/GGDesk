//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Use the Explorer desktop's own shell view. It includes namespace icons
// (Recycle Bin, This PC), public items and redirected user desktops.
type explorerDesktop struct{}

func platformDesktop() migrationDesktop { return explorerDesktop{} }

const (
	desktopNoIcons = 0x1000 // FWF_NOICONS
	viewItem       = 6
	viewItemCount  = 7
	viewPosition   = 11
	viewSetFlags   = 24
	viewGetFlags   = 25
	viewGetItem    = 29
)

var (
	shellWindowsClass  = ole.NewGUID("{9BA05972-F6A8-11CF-A442-00A0C90A8F39}")
	shellWindowsIID    = ole.NewGUID("{85CB6900-4D95-11CF-960C-0080C7F4EE85}")
	serviceProviderIID = ole.NewGUID("{6D5140C1-7436-11CE-8034-00AA006009FA}")
	topLevelBrowserSID = ole.NewGUID("{4C96BE40-915C-11CF-99D3-00AA004AE837}")
	shellBrowserIID    = ole.NewGUID("{000214E2-0000-0000-C000-000000000046}")
	folderView2IID     = ole.NewGUID("{1AF3A467-214F-4298-908E-06B03E0B39F9}")
	desktopItemIID     = ole.NewGUID("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
)

func desktopInterface(obj unsafe.Pointer, iid *ole.GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	hr, _, _ := syscall.SyscallN(iunknownVtable(obj, 0), uintptr(obj), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hr != 0 || out == nil {
		return nil, fmt.Errorf("桌面接口不可用 (0x%08x)", uint32(hr))
	}
	return out, nil
}

func withDesktopFolder(fn func(unsafe.Pointer) error) error {
	result := errors.New("Windows 桌面服务尚未就绪")
	withComShell(func() { result = withDesktopFolderSTA(fn) })
	return result
}

func withDesktopFolderSTA(fn func(unsafe.Pointer) error) error {
	var collection, desktop, browser, view unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(shellWindowsClass)), 0, 4, uintptr(unsafe.Pointer(shellWindowsIID)), uintptr(unsafe.Pointer(&collection)))
	if hr != 0 || collection == nil {
		return fmt.Errorf("连接资源管理器失败 (0x%08x)", uint32(hr))
	}
	defer iunknownRelease(collection)

	// IShellWindows::FindWindowSW(CSIDL_DESKTOP, SWC_DESKTOP, SWFO_NEEDDISPATCH).
	location, empty := ole.NewVariant(ole.VT_I4, 0), ole.NewVariant(ole.VT_EMPTY, 0)
	var hwnd int32
	hr, _, _ = syscall.SyscallN(iunknownVtable(collection, 15), uintptr(collection), uintptr(unsafe.Pointer(&location)), uintptr(unsafe.Pointer(&empty)), 8, uintptr(unsafe.Pointer(&hwnd)), 1, uintptr(unsafe.Pointer(&desktop)))
	if hr != 0 || desktop == nil {
		return fmt.Errorf("找不到 Windows 桌面 (0x%08x)", uint32(hr))
	}
	defer iunknownRelease(desktop)

	provider, err := desktopInterface(desktop, serviceProviderIID)
	if err != nil {
		return err
	}
	defer iunknownRelease(provider)
	hr, _, _ = syscall.SyscallN(iunknownVtable(provider, 3), uintptr(provider), uintptr(unsafe.Pointer(topLevelBrowserSID)), uintptr(unsafe.Pointer(shellBrowserIID)), uintptr(unsafe.Pointer(&browser)))
	if hr != 0 || browser == nil {
		return fmt.Errorf("读取桌面浏览器失败 (0x%08x)", uint32(hr))
	}
	defer iunknownRelease(browser)
	hr, _, _ = syscall.SyscallN(iunknownVtable(browser, 15), uintptr(browser), uintptr(unsafe.Pointer(&view)))
	if hr != 0 || view == nil {
		return fmt.Errorf("读取桌面视图失败 (0x%08x)", uint32(hr))
	}
	defer iunknownRelease(view)
	folder, err := desktopInterface(view, folderView2IID)
	if err != nil {
		return err
	}
	defer iunknownRelease(folder)
	return fn(folder)
}

func desktopIconsHidden(folder unsafe.Pointer) (bool, error) {
	var flags uint32
	hr, _, _ := syscall.SyscallN(iunknownVtable(folder, viewGetFlags), uintptr(folder), uintptr(unsafe.Pointer(&flags)))
	if hr != 0 {
		return false, fmt.Errorf("读取桌面图标显示状态失败 (0x%08x)", uint32(hr))
	}
	return flags&desktopNoIcons != 0, nil
}

func (explorerDesktop) hidden() (bool, error) {
	var hidden bool
	err := withDesktopFolder(func(folder unsafe.Pointer) error {
		var err error
		hidden, err = desktopIconsHidden(folder)
		return err
	})
	return hidden, err
}

func (explorerDesktop) setHidden(hidden bool) error {
	return withDesktopFolder(func(folder unsafe.Pointer) error {
		original, err := desktopIconsHidden(folder)
		if err != nil || original == hidden {
			return err
		}
		var flag uintptr
		if hidden {
			flag = desktopNoIcons
		}
		// Only change FWF_NOICONS. Leave auto-arrange, grid and icon sizes alone.
		hr, _, _ := syscall.SyscallN(iunknownVtable(folder, viewSetFlags), uintptr(folder), desktopNoIcons, flag)
		if hr != 0 {
			return fmt.Errorf("修改桌面图标显示状态失败 (0x%08x)", uint32(hr))
		}
		now, err := desktopIconsHidden(folder)
		if err != nil {
			return err
		}
		if now != hidden {
			return errors.New("Windows 尚未应用桌面显示状态")
		}
		return nil
	})
}

func desktopItemName(item unsafe.Pointer, kind uintptr) string {
	var name *uint16
	hr, _, _ := syscall.SyscallN(iunknownVtable(item, 5), uintptr(item), kind, uintptr(unsafe.Pointer(&name)))
	if name == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	if hr != 0 {
		return ""
	}
	return windows.UTF16PtrToString(name)
}

func nativeDesktopEntry(folder unsafe.Pointer, index int) (desktopEntry, error) {
	var item unsafe.Pointer
	hr, _, _ := syscall.SyscallN(iunknownVtable(folder, viewGetItem), uintptr(folder), uintptr(index), uintptr(unsafe.Pointer(desktopItemIID)), uintptr(unsafe.Pointer(&item)))
	if hr != 0 || item == nil {
		return desktopEntry{}, fmt.Errorf("第 %d 个桌面图标读取失败，请刷新后重试", index+1)
	}
	defer iunknownRelease(item)
	row := desktopEntry{Name: desktopItemName(item, 0), Path: desktopItemName(item, 0x80058000)}
	if row.Path == "" {
		parsed := desktopItemName(item, 0x80028000)
		switch {
		case strings.HasPrefix(parsed, "::{"):
			row.Path = "shell:" + parsed
		case isShellVirtualPath(parsed):
			row.Path = parsed
		case filepath.IsAbs(parsed):
			row.Path = parsed
		default:
			return desktopEntry{}, fmt.Errorf("系统图标「%s」没有可用的打开地址，已保留原桌面", row.Name)
		}
	}
	var flags uint32
	hr, _, _ = syscall.SyscallN(iunknownVtable(item, 6), uintptr(item), 0x20000000, uintptr(unsafe.Pointer(&flags)))
	if int32(hr) < 0 {
		return desktopEntry{}, fmt.Errorf("读取「%s」项目类型失败", row.Name)
	}
	row.Kind = desktopEntryKind(row.Path, flags&0x20000000 != 0)
	if row.Name == "" {
		row.Name = filepath.Base(row.Path)
	}

	var pidl unsafe.Pointer
	hr, _, _ = syscall.SyscallN(iunknownVtable(folder, viewItem), uintptr(folder), uintptr(index), uintptr(unsafe.Pointer(&pidl)))
	if hr == 0 && pidl != nil {
		defer windows.CoTaskMemFree(pidl)
		var pt struct{ X, Y int32 }
		hr, _, _ = syscall.SyscallN(iunknownVtable(folder, viewPosition), uintptr(folder), uintptr(pidl), uintptr(unsafe.Pointer(&pt)))
		if hr == 0 {
			row.Position = &desktopXY{int(pt.X), int(pt.Y)}
		}
	}
	return row, nil
}

func (explorerDesktop) capture() (desktopCapture, error) {
	var result desktopCapture
	err := withDesktopFolder(func(folder unsafe.Pointer) error {
		hidden, err := desktopIconsHidden(folder)
		if err != nil {
			return err
		}
		result.Hidden = hidden
		var count int32
		hr, _, _ := syscall.SyscallN(iunknownVtable(folder, viewItemCount), uintptr(folder), 2, uintptr(unsafe.Pointer(&count)))
		if hr != 0 || count < 0 {
			return errors.New("无法读取桌面图标数量")
		}
		for i := 0; i < int(count); i++ {
			row, err := nativeDesktopEntry(folder, i)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, row)
		}
		return nil
	})
	return result, err
}
