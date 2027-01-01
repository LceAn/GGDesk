package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const (
	notesFile    = "notes.json"
	notesBackup  = "notes.previous.json"
	notesMaxSize = 4 << 20
)

type notesDocument struct {
	Version int         `json:"version"`
	Items   []NoteEntry `json:"items"`
}

var (
	errNotesRead    = errors.New("无法读取便签，请检查数据目录的访问权限")
	errNotesWrite   = errors.New("保存便签失败，请检查磁盘空间和数据目录的写入权限")
	errNotesCorrupt = errors.New("便签文件损坏或版本不兼容，已停止写入，请检查 notes.json 和 notes.previous.json")
)

// 与插件安装目录、主库及其备份分离。路径完全由本机决定，不接收前端文件名。
func openNotesDir(dir string, create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	sub := filepath.Join("extensions", notesExtensionID)
	if create {
		if err := root.MkdirAll(sub, 0700); err != nil {
			return nil, err
		}
	}
	return root.OpenRoot(sub)
}

func decodeNotes(raw []byte) ([]NoteEntry, error) {
	var doc notesDocument
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !utf8.Valid(raw) || decoder.Decode(&doc) != nil || decoder.Decode(new(any)) != io.EOF ||
		doc.Version != 1 || doc.Items == nil || len(doc.Items) > noteLimit {
		return nil, errNotesCorrupt
	}
	seen := make(map[string]bool, len(doc.Items))
	for _, n := range doc.Items {
		original := n
		if !validNoteID(n.ID) || seen[n.ID] || n.Revision < 1 || n.Revision > maxNoteRevision ||
			n.UpdatedAt < 1 || n.UpdatedAt > 8640000000000000 || n.normalize() != nil || n != original {
			return nil, errNotesCorrupt
		}
		seen[n.ID] = true
	}
	return doc.Items, nil
}

func readNotes(dir string) ([]NoteEntry, []byte, error) {
	root, err := openNotesDir(dir, false)
	if errors.Is(err, os.ErrNotExist) {
		return []NoteEntry{}, nil, nil
	}
	if err != nil {
		return nil, nil, errNotesRead
	}
	defer root.Close()
	info, err := root.Lstat(notesFile)
	if errors.Is(err, os.ErrNotExist) {
		if _, backupErr := root.Lstat(notesBackup); errors.Is(backupErr, os.ErrNotExist) {
			return []NoteEntry{}, nil, nil
		}
		return nil, nil, errNotesCorrupt
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > notesMaxSize {
		return nil, nil, errNotesRead
	}
	f, err := root.Open(notesFile)
	if err != nil {
		return nil, nil, errNotesRead
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, notesMaxSize+1))
	if err != nil || len(raw) > notesMaxSize {
		return nil, nil, errNotesRead
	}
	items, err := decodeNotes(raw)
	return items, raw, err
}

func writeNotes(dir string, items []NoteEntry, previous []byte) error {
	raw, err := json.Marshal(notesDocument{Version: 1, Items: items})
	if err != nil {
		return errNotesWrite
	}
	if len(raw) > notesMaxSize {
		return errors.New("便签总容量已满，请缩短内容或清理旧记录")
	}
	root, err := openNotesDir(dir, true)
	if err != nil {
		return errNotesWrite
	}
	defer root.Close()
	if previous != nil && replaceNotesFile(root, notesBackup, previous) != nil {
		return errors.New("上一版便签备份失败，本次更改未保存")
	}
	if err := replaceNotesFile(root, notesFile, raw); err != nil {
		return errNotesWrite
	}
	return nil
}

func replaceNotesFile(root *os.Root, name string, data []byte) error {
	tmp := ".notes-" + newNoteID() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, name)
}
