package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNotesEntrypoints(t *testing.T) {
	// 真实 App 入口和面板转换，只用内存插件状态与临时目录，不启动窗口和桌面服务。
	a := &App{plugins: &pluginStore{}}
	dir, access := t.TempDir(), 0
	oldDir := localNotes.dataDir
	localNotes.dataDir = func() string {
		access++
		return dir
	}
	t.Cleanup(func() { localNotes.dataDir = oldDir })
	_, listErr := a.ListNotes()
	_, saveErr := a.SaveNote(NoteEntry{Kind: "notes", Text: "测试"})
	_, removeErr := a.DeleteNote("", 0)
	_, panelErr := a.notePanelItems("tasks")
	for _, err := range []error{listErr, saveErr, removeErr, panelErr, a.completePanelTask("")} {
		if !errors.Is(err, errPluginInactive) {
			t.Fatal("extension gate", err)
		}
	}
	if access != 0 {
		t.Fatal("disabled plugin accessed storage")
	}

	a.plugins.active.Store(&map[string]bool{"ggdesk.notes": true})
	for _, n := range []NoteEntry{
		{Kind: "notes", Text: "正文"},
		{Kind: "notes", Text: "首行\n第二行", Pinned: true},
		{Kind: "tasks", Text: "截止日", Due: "2027-01-01"},
		{Kind: "tasks", Text: "未指定"},
		{Kind: "tasks", Text: "已经完成", Done: true},
		{Kind: "tasks", Text: "置顶", Pinned: true},
	} {
		if _, err := a.SaveNote(n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.notePanelItems("invalid"); err == nil {
		t.Fatal("unknown panel type accepted")
	}
	notes, err := a.panelShortcuts("notes")
	if err != nil || len(notes) != 2 || notes[0].Name != "首行" || !validNoteID(notes[0].NotesID) ||
		notes[0].SourceType != "notes" || notes[0].Path != "" || notes[0].ShortcutID != 0 {
		t.Fatal(notes, err)
	}
	if err := a.completePanelTask(notes[0].NotesID); err == nil {
		t.Fatal("completed a note")
	}
	tasks, err := a.panelShortcuts("tasks")
	if err != nil || len(tasks) != 3 || tasks[0].Name != "置顶" || tasks[1].Name != "截止日" ||
		tasks[0].SourceType != "tasks" || tasks[0].Path != "" || tasks[0].ShortcutID != 0 {
		t.Fatal(tasks, err)
	}
	for range 2 {
		if err := a.completePanelTask(tasks[0].NotesID); err != nil {
			t.Fatal(err)
		}
	}
	remaining, err := a.panelShortcuts("tasks")
	if err != nil || len(remaining) != 2 || remaining[0] != tasks[1] {
		t.Fatal(remaining, err)
	}
	list, err := a.ListNotes()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(n NoteEntry) bool { return n.ID == tasks[0].NotesID })
	if i < 0 || !list[i].Done || list[i].Revision != 2 {
		t.Fatal("desktop completion was not idempotent", list)
	}
	restore := list[i]
	restore.Done = false
	stale := restore
	stale.Revision--
	if _, err := a.SaveNote(stale); !errors.Is(err, errNoteConflict) {
		t.Fatal("stale page overwrote desktop completion", err)
	}
	if _, err := a.SaveNote(restore); err != nil {
		t.Fatal(err)
	}
	if restored, err := a.notePanelItems("tasks"); err != nil || len(restored) != 3 || restored[0].NotesID != restore.ID {
		t.Fatal("restored task not on panel", restored, err)
	}
	if result, err := a.DeleteNote(notes[0].NotesID, 1); err != nil || len(result) != 5 {
		t.Fatal(result, err)
	}
	before := access
	a.plugins.active.Store(&map[string]bool{"ggdesk.notes": false})
	if err := a.completePanelTask(restore.ID); !errors.Is(err, errPluginInactive) || access != before {
		t.Fatal("panel bypassed disabled extension", err)
	}
}

func TestNotesPanelLimit(t *testing.T) {
	items := make([]NoteEntry, maxPanelItems+2)
	for i := range items {
		items[i] = NoteEntry{ID: newNoteID(), Text: strings.Repeat("样", 130), Kind: "notes"}
	}
	rows := notesForPanel(items, "notes")
	if len(rows) != maxPanelItems || utf8.RuneCountInString(rows[0].Name) != 96 || rows[0].NotesID != items[0].ID {
		t.Fatal("panel limit, truncation or ID mismatch")
	}
}
