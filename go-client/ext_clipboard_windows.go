//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func clipboardLocalStore() clipboardStore {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DONT_VERIFY)
	if err != nil || !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return clipboardStore{}
	}
	return clipboardStore{
		path:      filepath.Join(dir, "GGDesk", "data", "extensions", clipboardExtensionID, "favorites.v1.dpapi"),
		protect:   func(data []byte) ([]byte, error) { return clipboardDPAPI(data, true) },
		unprotect: func(data []byte) ([]byte, error) { return clipboardDPAPI(data, false) },
	}
}

func clipboardDPAPI(data []byte, protect bool) ([]byte, error) {
	if len(data) == 0 || len(data) > clipboardMaxFile {
		return nil, errClipboardStorage
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil || out.Data == nil {
		return nil, errClipboardStorage
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	defer clear(buf)
	if len(buf) == 0 || len(buf) > clipboardMaxFile {
		return nil, errClipboardStorage
	}
	return append([]byte(nil), buf...), nil
}

func clipboardOpenSettings() error {
	uri, _ := windows.UTF16PtrFromString("ms-settings:clipboard")
	if windows.ShellExecute(0, nil, uri, nil, nil, windows.SW_SHOWNORMAL) != nil {
		return errors.New("打开 Windows 剪贴板设置失败")
	}
	return nil
}
