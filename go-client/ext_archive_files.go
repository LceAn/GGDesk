package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func archiveComponent(name string) bool {
	return utf8.ValidString(name) && filepath.IsLocal(name) &&
		!strings.ContainsAny(name, `\/:*?"<>|`) && strings.TrimRight(name, ". ") == name &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

func archiveLinkName(name string) bool {
	return len(name) > 4 && len(name) <= 255*utf8.UTFMax && archiveComponent(name) &&
		strings.EqualFold(filepath.Ext(name), ".lnk")
}

// Walk from the volume root one component at a time. Opening the entire path
// first would already have followed any junction in a parent directory.
func archiveDirectory(path string, create bool) (*os.Root, error) {
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
		return nil, errors.New("请选择本地绝对路径")
	}
	volume := filepath.VolumeName(path)
	parts := strings.FieldsFunc(path[len(volume):], func(r rune) bool { return r == filepath.Separator })
	for _, part := range parts {
		if !archiveComponent(part) {
			return nil, errors.New("目录路径无效")
		}
	}
	root, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		info, err := root.Lstat(part)
		if create && errors.Is(err, fs.ErrNotExist) {
			err = root.Mkdir(part, 0700)
			if err == nil || errors.Is(err, fs.ErrExist) {
				info, err = root.Lstat(part)
			}
		}
		if err == nil && (!info.IsDir() || archiveReparse(info)) {
			err = fmt.Errorf("%s 不是普通目录，不能使用链接或联接点", part)
		}
		if err != nil {
			root.Close()
			return nil, err
		}
		next, err := root.OpenRoot(part)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func archiveOpen(root *os.Root, name string, limit int64) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || archiveReparse(info) {
		return nil, nil, errors.New("不是普通文件或存在重解析点")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	actual, err := f.Stat()
	if err == nil && (!actual.Mode().IsRegular() || !os.SameFile(info, actual) ||
		archiveReparse(actual) || !archiveSingleLink(f)) {
		err = errors.New("文件已被替换或存在硬链接")
	}
	if err == nil && (actual.Size() < 0 || actual.Size() > limit) {
		err = fmt.Errorf("文件超过 %d KiB 限制", limit>>10)
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, actual, nil
}

// MS-SHLLINK 2.1: HeaderSize and LinkCLSID, little endian. Do not resolve
// targets, request icons or invoke the shell while reading an archive.
func archiveIsLink(data []byte) bool {
	const signature = "\x4c\x00\x00\x00\x01\x14\x02\x00\x00\x00\x00\x00\xc0\x00\x00\x00\x00\x00\x00\x46"
	return len(data) >= 0x4c && string(data[:len(signature)]) == signature
}

func archiveReadLink(root *os.Root, name string) ([]byte, error) {
	f, info, err := archiveOpen(root, name, archiveLinkLimit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, archiveLinkLimit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() || !archiveIsLink(data) {
		return nil, errors.New("快捷方式不完整或格式无效")
	}
	return data, nil
}

func archiveRemoveSame(root *os.Root, name string, expected os.FileInfo) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if expected == nil || !os.SameFile(info, expected) || archiveReparse(info) {
		return errors.New("文件已被替换，已停止移除")
	}
	return root.Remove(name)
}

func archiveWriteNew(root *os.Root, name string, data []byte) (os.FileInfo, error) {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, errors.Join(err, archiveRemoveSame(root, name, info))
	}
	return info, nil
}

// Publish a flushed copy without replacing an existing name. On volumes
// without hard links (e.g. exFAT), exclusive creation is still mandatory.
func archivePublish(root *os.Root, name string, data []byte) (err error) {
	if _, err := root.Lstat(name); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	tmp := ".ggarchive-" + rand.Text() + ".tmp"
	info, err := archiveWriteNew(root, tmp, data)
	if err != nil {
		return err
	}
	defer func() {
		if cleanup := archiveRemoveSame(root, tmp, info); cleanup != nil {
			err = errors.Join(err, fmt.Errorf("清理临时副本失败：%w", cleanup))
		}
	}()
	if err = root.Link(tmp, name); err != nil && !errors.Is(err, fs.ErrExist) {
		_, err = archiveWriteNew(root, name, data)
	}
	return err
}
