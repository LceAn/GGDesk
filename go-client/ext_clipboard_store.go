package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	clipboardExtensionID = "ggdesk.clipboard"
	clipboardMaxItems    = 100
	clipboardMaxText     = 256 << 10
	clipboardMaxTotal    = 2 << 20
	// JSON escaping can expand a single byte to six, plus metadata and DPAPI.
	clipboardMaxFile = 6*clipboardMaxTotal + 1<<20
)

var (
	clipboardStoreMu    sync.Mutex
	errClipboardConsent = errors.New("需要先确认剪贴板操作")
	errClipboardStorage = errors.New("本地收藏读写失败")
	errClipboardText    = errors.New("请输入有效的纯文本，单条不超过 256 KiB")
	errClipboardFull    = errors.New("本地收藏已满，请先移除部分内容")
)

type ClipboardEntry struct {
	ID     string `json:"id,omitempty"`
	Text   string `json:"text"`
	TimeMS int64  `json:"timeMs"`
}

type ClipboardSnapshot struct {
	Status  string           `json:"status"`
	Items   []ClipboardEntry `json:"items"`
	Skipped int              `json:"skipped"`
}

// Only the lock lives across calls. Never retain plaintext in App or a cache.
type clipboardStore struct {
	path      string
	protect   func([]byte) ([]byte, error)
	unprotect func([]byte) ([]byte, error)
}

func clipboardValidText(text string) bool {
	return len(text) <= clipboardMaxText && utf8.ValidString(text) &&
		!strings.ContainsRune(text, 0) && strings.TrimSpace(text) != ""
}

func (s clipboardStore) list() ([]ClipboardEntry, error) {
	clipboardStoreMu.Lock()
	defer clipboardStoreMu.Unlock()
	return s.read()
}

func (s clipboardStore) read() ([]ClipboardEntry, error) {
	if s.path == "" {
		return nil, errClipboardStorage
	}
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []ClipboardEntry{}, nil
	}
	if err != nil {
		return nil, errClipboardStorage
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, clipboardMaxFile+1))
	if err != nil || len(data) == 0 || len(data) > clipboardMaxFile {
		return nil, errClipboardStorage
	}
	plain, err := s.unprotect(data)
	if err != nil {
		return nil, errClipboardStorage
	}
	defer clear(plain)
	var items []ClipboardEntry
	if json.Unmarshal(plain, &items) != nil || items == nil || len(items) > clipboardMaxItems {
		return nil, errClipboardStorage
	}
	seen := make(map[string]bool, len(items))
	total := 0
	for _, item := range items {
		total += len(item.Text)
		if !clipboardValidText(item.Text) || total > clipboardMaxTotal || item.ID == "" || seen[item.ID] {
			return nil, errClipboardStorage
		}
		seen[item.ID] = true
	}
	return items, nil
}

func (s clipboardStore) save(text string) ([]ClipboardEntry, error) {
	if !clipboardValidText(text) {
		return nil, errClipboardText
	}
	clipboardStoreMu.Lock()
	defer clipboardStoreMu.Unlock()
	items, err := s.read()
	if err != nil {
		return nil, err
	}
	entry := ClipboardEntry{Text: text, TimeMS: time.Now().UnixMilli()}
	total := len(text)
	for _, item := range items {
		if item.Text == text {
			entry.ID = item.ID
		} else {
			total += len(item.Text)
		}
	}
	if entry.ID == "" {
		entry.ID = rand.Text()
	} else {
		items = slices.DeleteFunc(items, func(item ClipboardEntry) bool { return item.Text == text })
	}
	if len(items) >= clipboardMaxItems || total > clipboardMaxTotal {
		return nil, errClipboardFull
	}
	return s.write(append([]ClipboardEntry{entry}, items...))
}

func (s clipboardStore) remove(id string) ([]ClipboardEntry, error) {
	clipboardStoreMu.Lock()
	defer clipboardStoreMu.Unlock()
	items, err := s.read()
	if err != nil {
		return nil, err
	}
	index := slices.IndexFunc(items, func(item ClipboardEntry) bool { return item.ID == id })
	if index < 0 {
		return nil, errors.New("该收藏已不存在")
	}
	return s.write(slices.Delete(items, index, index+1))
}

func (s clipboardStore) clear() error {
	clipboardStoreMu.Lock()
	defer clipboardStoreMu.Unlock()
	return s.erase()
}

func (s clipboardStore) erase() error {
	if s.path == "" {
		return errClipboardStorage
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errClipboardStorage
	}
	return nil
}

func (s clipboardStore) write(items []ClipboardEntry) ([]ClipboardEntry, error) {
	if len(items) == 0 {
		return []ClipboardEntry{}, s.erase()
	}
	plain, err := json.Marshal(items)
	if err != nil {
		return nil, errClipboardStorage
	}
	defer clear(plain)
	data, err := s.protect(plain)
	if err != nil || len(data) == 0 || len(data) > clipboardMaxFile {
		return nil, errClipboardStorage
	}
	dir := filepath.Dir(s.path)
	if os.MkdirAll(dir, 0700) != nil {
		return nil, errClipboardStorage
	}
	// The temporary file contains ciphertext only; preserve the old file on error.
	f, err := os.CreateTemp(dir, ".clipboard-*")
	if err != nil {
		return nil, errClipboardStorage
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(f.Name(), s.path) != nil {
		return nil, errClipboardStorage
	}
	return items, nil
}
