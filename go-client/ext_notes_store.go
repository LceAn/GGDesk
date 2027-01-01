package main

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	notesExtensionID = "ggdesk.notes"
	noteLimit        = 1000
	noteTextLimit    = 4096
	maxNoteRevision  = 1<<53 - 1 // JavaScript Number.MAX_SAFE_INTEGER
)

// Due 是本地日历日，不是 UTC 时间戳。ID、Revision、UpdatedAt 由存储层生成。
type NoteEntry struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Pinned    bool   `json:"pinned"`
	Done      bool   `json:"done"`
	Due       string `json:"due"`
	Revision  int    `json:"revision"`
	UpdatedAt int64  `json:"updatedAt"`
}

type noteStore struct {
	mu      sync.Mutex
	dataDir func() string
}

var errNoteConflict = errors.New("这条记录已更改或删除，请刷新后再试")

func newNoteID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func validNoteID(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (n *NoteEntry) normalize() error {
	if n.Kind != "notes" && n.Kind != "tasks" {
		return errors.New("记录类型无效")
	}
	if n.Done && n.Kind != "tasks" {
		return errors.New("只有待办可以标为完成")
	}
	if n.Due != "" {
		if len(n.Due) != len(time.DateOnly) {
			return errors.New("截止日期格式无效，请使用年-月-日")
		}
		if d, err := time.Parse(time.DateOnly, n.Due); err != nil || d.Year() < 1 {
			return errors.New("截止日期无效")
		}
	}
	if len(n.Text) > noteTextLimit*utf8.UTFMax || !utf8.ValidString(n.Text) || utf8.RuneCountInString(n.Text) > noteTextLimit {
		return fmt.Errorf("请输入有效文本，最多 %d 个字符", noteTextLimit)
	}
	n.Text = strings.ReplaceAll(n.Text, "\r\n", "\n")
	for _, r := range n.Text {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return errors.New("内容含有无效控制字符")
		}
	}
	n.Text = strings.TrimSpace(n.Text)
	if n.Text == "" {
		return errors.New("请填写内容")
	}
	return nil
}

func compareNotes(a, b NoteEntry) int {
	if a.Kind != b.Kind {
		return cmp.Compare(a.Kind, b.Kind)
	}
	if a.Done != b.Done {
		if a.Done {
			return 1
		}
		return -1
	}
	if a.Pinned != b.Pinned {
		if a.Pinned {
			return -1
		}
		return 1
	}
	if a.Kind == "tasks" && a.Due != b.Due {
		if a.Due == "" || (b.Due != "" && a.Due > b.Due) {
			return 1
		}
		return -1
	}
	return cmp.Or(cmp.Compare(b.UpdatedAt, a.UpdatedAt), cmp.Compare(a.ID, b.ID))
}

func (s *noteStore) list() ([]NoteEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, _, err := readNotes(s.dataDir())
	if err != nil {
		return nil, err
	}
	slices.SortFunc(items, compareNotes)
	return items, nil
}

// 桌面点击只传 ID，永远不反转状态。管理页必须带上读取时的版本。
type noteChange struct {
	entry    NoteEntry
	remove   bool
	complete bool
}

func (c noteChange) apply(items []NoteEntry) ([]NoteEntry, bool, error) {
	n := c.entry
	if !c.remove && !c.complete {
		if err := n.normalize(); err != nil {
			return nil, false, err
		}
		if n.ID == "" && n.Revision == 0 {
			if len(items) >= noteLimit {
				return nil, false, fmt.Errorf("最多保存 %d 条，请先清理旧记录", noteLimit)
			}
			n.ID, n.Revision, n.UpdatedAt = newNoteID(), 1, time.Now().UnixMilli()
			return append(items, n), true, nil
		}
	}
	if !validNoteID(n.ID) {
		return nil, false, errors.New("记录标识无效")
	}
	i := slices.IndexFunc(items, func(item NoteEntry) bool { return item.ID == n.ID })
	if i < 0 || (!c.complete && items[i].Revision != n.Revision) {
		return nil, false, errNoteConflict
	}
	prev := items[i]
	switch {
	case c.complete:
		if prev.Kind != "tasks" {
			return nil, false, errors.New("只能完成待办")
		}
		n = prev
		n.Done = true
	case c.remove:
		return slices.Delete(items, i, i+1), true, nil
	case prev.Kind != n.Kind:
		return nil, false, errors.New("记录类型不匹配")
	}
	n.UpdatedAt = prev.UpdatedAt
	if n == prev {
		return items, false, nil
	}
	if n.Revision >= maxNoteRevision {
		return nil, false, errors.New("记录版本已达上限，请另存为新记录")
	}
	n.Revision++
	n.UpdatedAt = time.Now().UnixMilli()
	items[i] = n
	return items, true, nil
}

func (s *noteStore) update(change noteChange, notify func()) ([]NoteEntry, error) {
	s.mu.Lock()
	items, changed, err := s.updateLocked(change)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	// 刷新桌面可能同步回读面板，必须在锁外调用。
	if changed {
		notify()
	}
	return items, nil
}

func (s *noteStore) updateLocked(change noteChange) ([]NoteEntry, bool, error) {
	dir := s.dataDir()
	items, previous, err := readNotes(dir)
	if err != nil {
		return nil, false, err
	}
	items, changed, err := change.apply(items)
	if err != nil {
		return nil, false, err
	}
	slices.SortFunc(items, compareNotes)
	if changed {
		err = writeNotes(dir, items, previous)
	}
	return items, changed, err
}
