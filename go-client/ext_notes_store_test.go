package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func tempNotes(t *testing.T) (*noteStore, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	return &noteStore{dataDir: func() string { return dir }}, filepath.Join(dir, "extensions", notesExtensionID)
}

func noteTestRead(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestNotesLifecycle(t *testing.T) {
	store, dir := tempNotes(t)
	if items, err := store.list(); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty list: %#v, %v", items, err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created a directory: %v", err)
	}
	calls := 0
	notify := func() {
		calls++
		if !store.mu.TryLock() {
			t.Fatal("notified under lock")
		}
		store.mu.Unlock()
		if _, err := store.list(); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(c noteChange) []NoteEntry {
		t.Helper()
		items, err := store.update(c, notify)
		if err != nil {
			t.Fatal(err)
		}
		reopened, err := (&noteStore{dataDir: store.dataDir}).list()
		if err != nil || !slices.Equal(items, reopened) {
			t.Fatalf("reopen: %#v, %v", reopened, err)
		}
		return items
	}
	first := apply(noteChange{entry: NoteEntry{Kind: "tasks", Text: "  合成样本\r\n明细 ", Due: "2028-02-29", UpdatedAt: 1}})[0]
	if !validNoteID(first.ID) || first.Revision != 1 || first.UpdatedAt <= 1 || first.Text != "合成样本\n明细" {
		t.Fatalf("first: %+v", first)
	}
	primary := filepath.Join(dir, notesFile)
	backup := filepath.Join(dir, notesBackup)
	before := noteTestRead(t, primary)
	edit := first
	edit.Pinned, edit.Text, edit.Due = true, "已修改", ""
	edited := apply(noteChange{entry: edit})[0]
	if edited.ID != first.ID || edited.Revision != 2 || !edited.Pinned || edited.Due != "" ||
		!bytes.Equal(noteTestRead(t, backup), before) {
		t.Fatal("edit or previous version mismatch")
	}
	complete := noteChange{entry: NoteEntry{ID: first.ID}, complete: true}
	done := apply(complete)[0]
	if !done.Done || done.Text != edit.Text || !done.Pinned || done.Revision != 3 {
		t.Fatal(done)
	}
	if apply(complete)[0] != done || apply(noteChange{entry: done})[0] != done || calls != 3 {
		t.Fatal("idempotent change wrote or notified twice")
	}
	for _, remove := range []bool{true, false} {
		if _, err := store.update(noteChange{entry: edited, remove: remove}, notify); !errors.Is(err, errNoteConflict) {
			t.Fatal("stale change accepted", err)
		}
	}
	done.Done = false
	restored := apply(noteChange{entry: done})[0]
	if restored.Done || restored.Revision != 4 {
		t.Fatal(restored)
	}
	if items := apply(noteChange{entry: restored, remove: true}); items == nil || len(items) != 0 || calls != 5 {
		t.Fatalf("delete: %#v, calls: %d", items, calls)
	}
	if _, err := store.update(complete, notify); !errors.Is(err, errNoteConflict) || calls != 5 {
		t.Fatal("missing task accepted", err)
	}
	for _, name := range []string{"user_data.db", "backups", "plugins", "cache.db"} {
		if _, err := os.Stat(filepath.Join(store.dataDir(), name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("unexpected data path", name)
		}
	}
}

func TestNotesValidation(t *testing.T) {
	base := NoteEntry{ID: newNoteID(), Kind: "notes", Text: "原文", Revision: 1}
	for _, c := range []noteChange{
		{entry: NoteEntry{Kind: "notes", Text: " \n\t"}},
		{entry: NoteEntry{Kind: "tasks", Text: "x\x00y"}},
		{entry: NoteEntry{Kind: "tasks", Text: "\xff"}},
		{entry: NoteEntry{Kind: "notes", Text: strings.Repeat("中", noteTextLimit+1)}},
		{entry: NoteEntry{Kind: "tasks", Text: "x", Due: "2025-02-29"}},
		{entry: NoteEntry{Kind: "tasks", Text: "x", Due: "2025-2-09"}},
		{entry: NoteEntry{Kind: "tasks", Text: "x", Due: "0000-01-01"}},
		{entry: NoteEntry{Kind: "notes", Text: "x", Done: true}},
		{entry: NoteEntry{Kind: "other", Text: "x"}},
		{entry: NoteEntry{Kind: "tasks", Text: "x", Revision: 1}},
		{entry: NoteEntry{ID: base.ID, Kind: "tasks", Text: "x", Revision: 1}},
		{entry: NoteEntry{ID: "../notes.json"}, remove: true},
		{entry: base, complete: true},
	} {
		if _, _, err := c.apply([]NoteEntry{base}); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	c := noteChange{entry: NoteEntry{Kind: "notes", Text: strings.Repeat("中", noteTextLimit)}}
	if _, _, err := c.apply(nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.apply(make([]NoteEntry, noteLimit)); err == nil {
		t.Fatal("item cap ignored")
	}
	base.Revision = maxNoteRevision
	edit := noteChange{entry: base}
	edit.entry.Text = "新版本"
	if _, _, err := edit.apply([]NoteEntry{base}); err == nil {
		t.Fatal("revision overflow")
	}
}

func TestNotesCapacity(t *testing.T) {
	store, dir := tempNotes(t)
	var items []NoteEntry
	for range 180 {
		items = append(items, NoteEntry{
			ID: newNoteID(), Kind: "notes", Text: strings.Repeat("<", noteTextLimit), Revision: 1, UpdatedAt: 1,
		})
	}
	if err := writeNotes(store.dataDir(), items, nil); err == nil {
		t.Fatal("encoded file size limit ignored")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("oversized document reached storage")
	}
}

func TestNotesFailClosed(t *testing.T) {
	s, dir := tempNotes(t)
	create := noteChange{entry: NoteEntry{Kind: "notes", Text: "仅供测试"}}
	items, err := s.update(create, func() {})
	if err != nil {
		t.Fatal(err)
	}
	primary := filepath.Join(dir, notesFile)
	backup := filepath.Join(dir, notesBackup)
	original := noteTestRead(t, primary)
	reject := func() {
		t.Helper()
		if _, err := s.update(create, func() { t.Fatal("unexpected notification") }); err == nil {
			t.Fatal("unexpected success")
		}
	}
	if err := os.Mkdir(backup, 0700); err != nil {
		t.Fatal(err)
	}
	reject()
	if !bytes.Equal(noteTestRead(t, primary), original) {
		t.Fatal("failed backup changed primary")
	}
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(primary, backup); err != nil {
		t.Fatal(err)
	}
	reject()
	duplicate, err := json.Marshal(notesDocument{1, []NoteEntry{items[0], items[0]}})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{
		nil, []byte("null"), []byte(`{"version":1,"items":null}`), []byte(`{"version":2,"items":[]}`),
		[]byte(`{"version":1,"items":[],"unexpected":1}`), append(bytes.Clone(original), '1'), duplicate,
		bytes.Repeat([]byte(" "), notesMaxSize+1),
	} {
		if err := os.WriteFile(primary, raw, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.list(); err == nil {
			t.Fatal("read invalid file as empty")
		}
		reject()
		if !bytes.Equal(noteTestRead(t, primary), raw) || !bytes.Equal(noteTestRead(t, backup), original) {
			t.Fatal("invalid primary or good backup overwritten")
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("temporary file left behind: %v, %v", entries, err)
	}
}

func TestNotesConcurrentWrites(t *testing.T) {
	s, _ := tempNotes(t)
	var wg sync.WaitGroup
	var calls atomic.Int32
	const total = 12
	for range total {
		wg.Go(func() {
			_, err := s.update(noteChange{entry: NoteEntry{Kind: "tasks", Text: "合成样本"}}, func() { calls.Add(1) })
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	items, err := s.list()
	if err != nil || len(items) != total || calls.Load() != total {
		t.Fatalf("concurrent writes: %d, %d notifications, %v", len(items), calls.Load(), err)
	}
	var conflicts atomic.Int32
	first := items[0]
	for _, text := range []string{"并发修改甲", "并发修改乙"} {
		wg.Go(func() {
			edit := first
			edit.Text = text
			_, err := s.update(noteChange{entry: edit}, func() { calls.Add(1) })
			if errors.Is(err, errNoteConflict) {
				conflicts.Add(1)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != total+1 || conflicts.Load() != 1 {
		t.Fatalf("same revision: %d notifications, %d conflicts", calls.Load(), conflicts.Load())
	}
}

func TestNotesOrder(t *testing.T) {
	items := []NoteEntry{
		{Kind: "tasks", Text: "done", Pinned: true, Done: true},
		{Kind: "tasks", Text: "recent", UpdatedAt: 10},
		{Kind: "tasks", Text: "late", Due: "2026-01-01"},
		{Kind: "tasks", Text: "pin", Pinned: true},
		{Kind: "notes", Text: "new", UpdatedAt: 5},
		{Kind: "tasks", Text: "pin-due", Pinned: true, Due: "2029-01-01"},
		{Kind: "notes", Text: "old", Due: "2020-01-01", UpdatedAt: 1},
		{Kind: "tasks", Text: "early", Due: "2025-12-31"},
		{Kind: "notes", Text: "pinned", Pinned: true},
	}
	slices.SortFunc(items, compareNotes)
	for i, text := range []string{"pinned", "new", "old", "pin-due", "pin", "early", "late", "recent", "done"} {
		if items[i].Text != text {
			t.Fatal(items)
		}
	}
}
