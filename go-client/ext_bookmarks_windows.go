package main

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Reject network drives, junctions and online-only placeholders before opening
// a selected file. Check from the volume down, without following a parent link.
func checkBookmarkPath(path string) error {
	volume := filepath.VolumeName(path)
	invalid := errors.New("请选择本机磁盘中已下载的普通文件")
	if !filepath.IsAbs(path) || len(volume) != 2 || volume[1] != ':' {
		return invalid
	}
	dir := volume + `\`
	root, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return invalid
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK, windows.DRIVE_CDROM:
	default:
		return invalid
	}
	relative := strings.TrimPrefix(filepath.Clean(path)[len(volume):], `\`)
	if relative == "" || !filepath.IsLocal(relative) || strings.Contains(relative, ":") {
		return invalid
	}
	parts := strings.Split(relative, `\`)
	for i, part := range parts {
		dir = filepath.Join(dir, part)
		name, err := windows.UTF16PtrFromString(dir)
		if err != nil {
			return invalid
		}
		attr, err := windows.GetFileAttributes(name)
		if err != nil {
			if i == len(parts)-1 && errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				return nil // New export file.
			}
			return err
		}
		if attr&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE|
			windows.FILE_ATTRIBUTE_RECALL_ON_OPEN|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0 {
			return invalid
		}
	}
	return nil
}
