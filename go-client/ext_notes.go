package main

import (
	"errors"
	"strings"
)

var localNotes = noteStore{dataDir: dataDir}

func (a *App) ListNotes() ([]NoteEntry, error) {
	if err := a.requireExtension(notesExtensionID); err != nil {
		return nil, err
	}
	return localNotes.list()
}

// 新建时 ID 和 Revision 留空；写入返回同一事务中的列表，避免再发一次读请求。
func (a *App) SaveNote(entry NoteEntry) ([]NoteEntry, error) {
	if err := a.requireExtension(notesExtensionID); err != nil {
		return nil, err
	}
	return localNotes.update(noteChange{entry: entry}, a.notesChanged)
}

func (a *App) DeleteNote(id string, revision int) ([]NoteEntry, error) {
	if err := a.requireExtension(notesExtensionID); err != nil {
		return nil, err
	}
	entry := NoteEntry{ID: id, Revision: revision}
	return localNotes.update(noteChange{entry: entry, remove: true}, a.notesChanged)
}

func (a *App) notePanelItems(kind string) ([]panelItem, error) {
	if kind != "notes" && kind != "tasks" {
		return nil, errors.New("未知的便签面板")
	}
	items, err := a.ListNotes()
	if err != nil {
		return nil, err
	}
	return notesForPanel(items, kind), nil
}

func notesForPanel(items []NoteEntry, kind string) []panelItem {
	rows := make([]panelItem, 0, min(len(items), maxPanelItems))
	for _, n := range items {
		if n.Kind != kind || n.Done {
			continue
		}
		line, _, _ := strings.Cut(n.Text, "\n")
		title := []rune(strings.Join(strings.Fields(line), " "))
		if len(title) > 96 {
			title = append(title[:95], '…')
		}
		rows = append(rows, panelItem{Name: string(title), NotesID: n.ID})
		if len(rows) == maxPanelItems {
			break
		}
	}
	return rows
}

func (a *App) completePanelTask(id string) error {
	if err := a.requireExtension(notesExtensionID); err != nil {
		return err
	}
	_, err := localNotes.update(noteChange{entry: NoteEntry{ID: id}, complete: true}, a.notesChanged)
	return err
}
