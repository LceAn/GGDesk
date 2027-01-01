//go:build !windows

package main

import (
	"errors"
	"path/filepath"
	"strings"
)

func checkBookmarkPath(path string) error {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, "//") {
		return errors.New("请选择本地文件")
	}
	return nil
}
