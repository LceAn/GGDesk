package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

type BookmarkImportResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// One immutable snapshot for the active data directory. Readers can finish a
// search without holding the write lock or rereading JSON for every keystroke.
type bookmarkStore struct {
	mu   sync.Mutex
	path string
	info os.FileInfo
	idx  *bookmarkIndex
}

var bookmarkLibrary bookmarkStore

func (s *bookmarkStore) read(path string) (*bookmarkIndex, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readLocked(path)
}

func (s *bookmarkStore) readLocked(path string) (*bookmarkIndex, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if path != s.path || s.info != nil || s.idx == nil {
			s.path, s.info, s.idx = path, nil, indexBookmarks(nil)
		}
		return s.idx, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > bookmarkMaxBytes {
		return nil, errors.New("本地书签库无效或过大")
	}
	if s.path == path && s.info != nil && os.SameFile(info, s.info) &&
		info.ModTime().Equal(s.info.ModTime()) && info.Size() == s.info.Size() {
		return s.idx, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []Bookmark
	if json.Unmarshal(raw, &items) != nil || items == nil || len(items) > bookmarkMaxCount {
		return nil, errors.New("本地书签库格式损坏")
	}
	for i, item := range items {
		b, err := cleanBookmark(item)
		if err != nil {
			return nil, errors.New("本地书签库包含无效书签")
		}
		items[i] = b
	}
	idx := indexBookmarks(items)
	if len(idx.byURL) != len(items) {
		return nil, errors.New("本地书签库含有重复网址")
	}
	s.path, s.info, s.idx = path, info, idx
	return idx, nil
}

func (s *bookmarkStore) update(path string, change func(*bookmarkIndex) ([]Bookmark, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readLocked(path)
	if err != nil {
		return err
	}
	next, err := change(idx)
	if err != nil || slices.Equal(next, idx.items) {
		return err
	}
	if len(next) == 0 {
		return s.clearLocked(path)
	}
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(next); err != nil {
		return err
	}
	if len(next) > bookmarkMaxCount || raw.Len() > bookmarkMaxBytes {
		return errBookmarkSize
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := writePluginFile(dir, path, raw.Bytes()); err != nil {
		return err
	}
	s.path, s.idx = path, indexBookmarks(next)
	s.info, _ = os.Lstat(path)
	return nil
}

func (s *bookmarkStore) clear(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clearLocked(path)
}

func (s *bookmarkStore) clearLocked(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("本地书签库不是普通文件")
		}
		err = os.Remove(path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.path, s.info, s.idx = "", nil, nil
	return nil
}

func (s *bookmarkStore) save(path, previous string, item Bookmark) error {
	b, err := cleanBookmark(item)
	if err != nil {
		return err
	}
	return s.update(path, func(idx *bookmarkIndex) ([]Bookmark, error) {
		i, exists := idx.byURL[previous]
		if previous != "" && !exists {
			return nil, errors.New("原书签已不存在")
		}
		if _, conflict := idx.byURL[b.URL]; conflict && previous != b.URL {
			return nil, errors.New("此网址已收藏")
		}
		out := slices.Clone(idx.items)
		if exists {
			out[i] = b
		} else {
			out = slices.Insert(out, 0, b)
		}
		return out, nil
	})
}

func (s *bookmarkStore) remove(path, target string) error {
	return s.update(path, func(idx *bookmarkIndex) ([]Bookmark, error) {
		i, exists := idx.byURL[target]
		if !exists {
			return nil, errors.New("书签已不存在")
		}
		return slices.Delete(slices.Clone(idx.items), i, i+1), nil
	})
}

func (s *bookmarkStore) merge(path string, items []Bookmark, replace bool) (BookmarkImportResult, error) {
	var result BookmarkImportResult
	if len(items) > bookmarkMaxCount {
		return result, errBookmarkSize
	}
	err := s.update(path, func(idx *bookmarkIndex) ([]Bookmark, error) {
		out := slices.Clone(idx.items)
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			// The WebView returns the preview snapshot; never trust it or read the source again.
			b, err := cleanBookmark(item)
			if err != nil {
				return nil, err
			}
			i, exists := idx.byURL[b.URL]
			switch {
			case seen[b.URL] || (exists && (!replace || out[i] == b)):
				result.Skipped++
			case exists:
				out[i] = b
				result.Updated++
			default:
				out = append(out, b)
				result.Added++
			}
			seen[b.URL] = true
		}
		return out, nil
	})
	if err != nil {
		return BookmarkImportResult{}, err
	}
	return result, nil
}
