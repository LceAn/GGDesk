//go:build !windows

package main

import (
	"os"
	"syscall"
)

func archiveReparse(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }

func archiveSingleLink(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
