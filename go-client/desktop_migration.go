package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A desktop migration only creates launcher records. File locations and the
// shell's icon layout are never changed, even if the process is interrupted.
type migrationDesktop interface {
	capture() (desktopCapture, error)
	hidden() (bool, error)
	setHidden(bool) error
}

type desktopXY struct{ X, Y int }
type desktopEntry struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Kind     string     `json:"kind"`
	Category string     `json:"category,omitempty"`
	Position *desktopXY `json:"position,omitempty"`
	ID       int64      `json:"id"`
	Added    bool       `json:"added"`
}

type desktopCapture struct {
	Hidden bool
	Items  []desktopEntry
}

type DesktopMigrationState struct {
	Active    bool   `json:"active"`
	Available int    `json:"available"`
	Pending   bool   `json:"pending"`
	WasHidden bool   `json:"wasHidden"`
	Total     int    `json:"total"`
	Added     int    `json:"added"`
	CreatedAt string `json:"createdAt"`
	Token     string `json:"token"`
}

type DesktopMigrationPreview struct {
	Token     string         `json:"token"`
	WasHidden bool           `json:"wasHidden"`
	Total     int            `json:"total"`
	Existing  int            `json:"existing"`
	Counts    map[string]int `json:"counts"`
	Entries   []desktopEntry `json:"entries"`
}

type DesktopRestoreReport struct {
	Removed int `json:"removed"`
	Kept    int `json:"kept"`
}

type desktopSnapshot struct {
	DesktopMigrationState
	Entries           []desktopEntry
	Classified        bool             `json:"classified,omitempty"`
	CreatedCategories map[string]int64 `json:"createdCategories,omitempty"`
	Revealed          bool             `json:"revealed,omitempty"`
}

func (a *App) migrationDesktop() migrationDesktop {
	if a.migration != nil {
		return a.migration
	}
	return platformDesktop()
}

// Explorer owns this setting. Toggling it must never create or consume a snapshot.
func (a *App) GetDesktopIconsVisible() (bool, error) {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	hidden, err := a.migrationDesktop().hidden()
	return !hidden && err == nil, err
}

func (a *App) SetDesktopIconsVisible(visible bool) error {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	return a.migrationDesktop().setHidden(!visible)
}

// Only invalidate live members. The viewport queue reloads them as needed.
func (a *App) RefreshDesktopIcons() (int, error) {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	items, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil {
		return 0, err
	}
	paths := make([]string, 0, 2*len(items))
	for _, item := range items {
		paths = append(paths, item.ExePath, item.LnkPath)
	}
	if err := a.invalidateIconCache(paths); err != nil {
		return 0, fmt.Errorf("刷新桌面图标失败：%w", err)
	}
	return len(items), nil
}

func desktopEntryKind(path string, directory bool) string {
	if isShellVirtualPath(path) {
		return "desktop_shell"
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".lnk", ".url", ".appref-ms":
		return "desktop_link"
	}
	if directory {
		return "folder"
	}
	return "desktop_file"
}

// Keep the snapshot in the same SQLite transaction as its new launcher
// entries. Opening the scanner or previewing the desktop is read-only.
func currentDesktopSnapshot(db *sql.DB) (*desktopSnapshot, error) {
	if db == nil {
		return nil, errors.New("快捷方式库尚未打开")
	}
	var exists bool
	if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type='table' AND name='desktop_migration')").Scan(&exists); err != nil || !exists {
		return nil, err
	}
	var raw []byte
	var pending bool
	err := db.QueryRow("SELECT snapshot,pending FROM desktop_migration WHERE id=1").Scan(&raw, &pending)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var snap desktopSnapshot
	if json.Unmarshal(raw, &snap) != nil || snap.Token == "" || snap.Total == 0 || len(snap.Entries) != snap.Total {
		return nil, errors.New("桌面快照损坏，请保留数据库，在 Windows 桌面右键「查看」中恢复显示桌面图标")
	}
	// The group count tracks soft-deletes without losing the original snapshot.
	active, err := db.Query("SELECT id FROM shortcuts WHERE deleted_at IS NULL")
	if err != nil {
		return nil, err
	}
	defer active.Close()
	ids := make(map[int64]bool, len(snap.Entries))
	for _, entry := range snap.Entries {
		ids[entry.ID] = true
	}
	snap.Available = 0
	for active.Next() {
		var id int64
		if err := active.Scan(&id); err != nil {
			return nil, err
		}
		if ids[id] {
			snap.Available++
		}
	}
	if err := active.Err(); err != nil {
		return nil, err
	}
	snap.Active = true
	snap.Pending = pending
	return &snap, nil
}

func (a *App) GetDesktopMigrationState() (DesktopMigrationState, error) {
	if err := a.ensureDB(); err != nil {
		return DesktopMigrationState{}, err
	}
	snap, err := currentDesktopSnapshot(a.currentDB())
	if err != nil || snap == nil {
		return DesktopMigrationState{}, err
	}
	return snap.DesktopMigrationState, nil
}

func (a *App) checkDesktopBeforeDBChange() error {
	status, err := a.GetDesktopMigrationState()
	if err != nil {
		return err
	}
	if status.Active {
		return errors.New("请先到「扫描程序」一键恢复桌面，再替换或重置数据库")
	}
	return nil
}

// A virtual group includes reused entries without reclassifying any of them.
func (a *App) desktopShortcuts(filter ShortcutFilter) ([]Shortcut, error) {
	snap, err := currentDesktopSnapshot(a.currentDB())
	if err != nil || snap == nil {
		return []Shortcut{}, err
	}
	members := make(map[int64]bool, len(snap.Entries))
	for _, entry := range snap.Entries {
		members[entry.ID] = true
	}
	filter.DesktopOnly = false
	filter.Category = ""
	list, err := a.ListShortcuts(filter)
	if err != nil {
		return nil, err
	}
	out := make([]Shortcut, 0, len(members))
	for _, row := range list {
		if members[row.ID] {
			out = append(out, row)
		}
	}
	return out, nil
}

func (a *App) PreviewDesktopMigration() (DesktopMigrationPreview, error) {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	return a.previewDesktopMigration()
}

func (a *App) previewDesktopMigration() (DesktopMigrationPreview, error) {
	var preview DesktopMigrationPreview
	state, err := a.GetDesktopMigrationState()
	if err != nil {
		return preview, err
	}
	if state.Active {
		return preview, errors.New("已有桌面快照，请先恢复后再迁移")
	}
	desk, err := a.migrationDesktop().capture()
	if err != nil {
		return preview, err
	}
	if len(desk.Items) == 0 {
		return preview, errors.New("桌面没有可迁移的图标")
	}
	sort.SliceStable(desk.Items, func(i, j int) bool { return desk.Items[i].Path < desk.Items[j].Path })
	// A second scan before commit checks the exact object identities. Do not
	// rely on a UI-supplied path, source, count or list of IDs.
	preview = DesktopMigrationPreview{WasHidden: desk.Hidden, Entries: desk.Items, Total: len(desk.Items), Counts: map[string]int{}}
	rows, err := a.currentDB().Query("SELECT id,COALESCE(exe_path,''),COALESCE(lnk_path,''),COALESCE(args,''),COALESCE(source_type,''),COALESCE(category,'') FROM shortcuts WHERE deleted_at IS NULL ORDER BY id")
	if err != nil {
		return preview, err
	}
	defer rows.Close()
	targets := map[scanTarget][]int64{}
	categories := map[int64]string{}
	type linkedTarget struct {
		path string
		key  scanTarget
	}
	links := map[linkedTarget]int64{}
	for rows.Next() {
		var id int64
		var exe, link, args, source, category string
		if err = rows.Scan(&id, &exe, &link, &args, &source, &category); err != nil {
			return preview, err
		}
		categories[id] = cleanCategory(category)
		key := scanKey(exe, link, args, source)
		if key.path != "" {
			targets[key] = append(targets[key], id)
		}
		if link != "" {
			links[linkedTarget{normalizeTarget(link), key}] = id
		}
	}
	if err := rows.Err(); err != nil {
		return preview, err
	}
	paths := []string{}
	indices := []int{}
	claimed := map[int64]bool{}
	claim := func(e *desktopEntry, id int64) bool {
		if id == 0 || claimed[id] {
			return false
		}
		e.ID = id
		e.Category = categories[id]
		claimed[id] = true
		preview.Existing++
		return true
	}
	byTarget := func(e *desktopEntry, key scanTarget) {
		for _, id := range targets[key] {
			if claim(e, id) {
				return
			}
		}
	}
	for i := range preview.Entries {
		e := &preview.Entries[i]
		if e.Path == "" || strings.TrimSpace(e.Name) == "" || (!filepath.IsAbs(e.Path) && !isShellVirtualPath(e.Path)) {
			return preview, errors.New("桌面包含无法识别的图标，已保留原桌面")
		}
		preview.Counts[e.Kind]++
		e.ID = 0
		e.Category = ""
		byTarget(e, scanKey(e.Path, "", "", e.Kind))
		if e.ID == 0 && strings.EqualFold(filepath.Ext(e.Path), ".lnk") {
			paths = append(paths, e.Path)
			indices = append(indices, i)
		}
	}
	var resolved, args []string
	if len(paths) > 0 {
		resolved, args = scanLinkTargets(paths)
		// Reserve exact link/profile matches before assigning other aliases.
		for i, index := range indices {
			e := &preview.Entries[index]
			key := scanKey(resolved[i], "", args[i], "desktop")
			claim(e, links[linkedTarget{normalizeTarget(e.Path), key}])
		}
		for i, index := range indices {
			if e := &preview.Entries[index]; e.ID == 0 {
				byTarget(e, scanKey(resolved[i], "", args[i], "desktop"))
				if e.ID == 0 {
					e.Category = desktopEntryCategory(*e, resolved[i])
				}
			}
		}
	}
	for i := range preview.Entries {
		e := &preview.Entries[i]
		if e.Category == "" {
			e.Category = desktopEntryCategory(*e, "")
		}
	}
	raw, err := json.Marshal([]any{preview, resolved, args})
	if err != nil {
		return preview, err
	}
	preview.Token = fmt.Sprintf("%x", sha256.Sum256(raw))
	return preview, nil
}

func (a *App) MigrateDesktop(token string) (DesktopMigrationState, error) {
	return a.MigrateDesktopWithVisibility(token, false)
}

func (a *App) MigrateDesktopWithVisibility(token string, visible bool) (DesktopMigrationState, error) {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	var zero DesktopMigrationState
	if token == "" {
		return zero, errors.New("请先预览桌面")
	}
	preview, err := a.previewDesktopMigration()
	if err != nil {
		return zero, err
	}
	if token != preview.Token {
		return zero, errors.New("桌面或快捷方式已变化，请重新预览")
	}
	db := a.currentDB()
	snap, err := commitDesktopSnapshot(db, preview, visible)
	if err != nil {
		return zero, fmt.Errorf("保存桌面快照失败：%w", err)
	}

	paths := make([]string, 0, snap.Added)
	for _, e := range snap.Entries {
		if e.Added && e.Kind == "desktop_link" {
			paths = append(paths, e.Path)
		}
	}
	_ = a.invalidateIconCache(paths)
	// Commit the journal before touching Explorer, even when revealing a hidden desktop.
	hide := !visible
	if snap.WasHidden != hide {
		if err := a.migrationDesktop().setHidden(hide); err != nil {
			if _, undoErr := a.restoreDesktopSnapshot(db, snap); undoErr != nil {
				return zero, fmt.Errorf("桌面显示切换未完成，快照仍保留，请一键恢复：%w", errors.Join(err, undoErr))
			}
			return zero, fmt.Errorf("桌面显示切换失败，已回退本次迁移：%w", err)
		}
	}
	if _, err = db.Exec("UPDATE desktop_migration SET pending=0 WHERE id=1"); err != nil {
		return zero, fmt.Errorf("快照已保存，请使用一键恢复：%w", err)
	}
	snap.Pending = false
	snap.Available = snap.Total
	return snap.DesktopMigrationState, nil
}

func commitDesktopSnapshot(db *sql.DB, preview DesktopMigrationPreview, visible bool) (*desktopSnapshot, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS desktop_migration(id INTEGER PRIMARY KEY CHECK(id=1), snapshot BLOB NOT NULL, pending INTEGER NOT NULL)"); err != nil {
		return nil, err
	}
	var order int
	if err = tx.QueryRow("SELECT COALESCE(MAX(sort_order),0) FROM shortcuts").Scan(&order); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	snap := &desktopSnapshot{DesktopMigrationState: DesktopMigrationState{
		Active: true, Pending: true, CreatedAt: now, Total: preview.Total, WasHidden: preview.WasHidden,
		Token: fmt.Sprintf("%x", sha256.Sum256([]byte(preview.Token+"@"+now))),
	}, Entries: preview.Entries, Revealed: preview.WasHidden && visible}
	add, err := tx.Prepare("INSERT INTO shortcuts(name,exe_path,lnk_path,args,source_type,category,added_at,sort_order) VALUES (?,?,?,'',?,?,?,?)")
	if err != nil {
		return nil, err
	}
	defer add.Close()
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if e.ID != 0 {
			var live bool
			if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM shortcuts WHERE id=? AND deleted_at IS NULL)", e.ID).Scan(&live); err != nil {
				return nil, err
			}
			if !live {
				return nil, errors.New("快捷方式已变化，请重新预览")
			}
			continue
		}
		exe, link := e.targets()
		order++
		res, err := add.Exec(e.Name, exe, link, e.Kind, e.Category, snap.CreatedAt, order)
		if err != nil {
			return nil, err
		}
		if e.ID, err = res.LastInsertId(); err != nil {
			return nil, err
		}
		e.Added = true
		snap.Added++
	}
	if err := snap.registerCategories(tx); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec("INSERT INTO desktop_migration(id,snapshot,pending) VALUES (1,?,1)", raw); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return snap, nil
}

func (a *App) RestoreDesktopMigration(token string) (DesktopRestoreReport, error) {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	var zero DesktopRestoreReport
	if err := a.ensureDB(); err != nil {
		return zero, err
	}
	db := a.currentDB()
	snap, err := currentDesktopSnapshot(db)
	if err != nil {
		return zero, err
	}
	if snap == nil || token != snap.Token {
		return zero, errors.New("该桌面快照已变更，请刷新后重试")
	}
	report, err := a.restoreDesktopSnapshot(db, snap)
	if err == nil {
		a.syncHotkeys()
	}
	return report, err
}

func (a *App) restoreDesktopSnapshot(db *sql.DB, snap *desktopSnapshot) (DesktopRestoreReport, error) {
	var report DesktopRestoreReport
	// A previously hidden desktop is only re-hidden if migration itself revealed it.
	if !snap.WasHidden || snap.Revealed {
		if err := a.migrationDesktop().setHidden(snap.WasHidden); err != nil {
			return report, err
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	now := time.Now().Format(time.RFC3339Nano)
	remove, err := tx.Prepare("UPDATE shortcuts SET deleted_at=? WHERE id=? AND added_at=? AND deleted_at IS NULL AND source_type=? AND exe_path=? AND lnk_path=? AND COALESCE(args,'')=''")
	if err != nil {
		return report, err
	}
	defer remove.Close()
	for _, e := range snap.Entries {
		if !e.Added {
			continue
		}
		exe, link := e.targets()
		res, err := remove.Exec(now, e.ID, snap.CreatedAt, e.Kind, exe, link)
		if err != nil {
			return report, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return report, err
		} else {
			report.Removed += int(n)
		}
	}
	for name, id := range snap.CreatedCategories {
		if _, err = tx.Exec(`DELETE FROM categories WHERE id=? AND name=?
			AND NOT EXISTS (SELECT 1 FROM shortcuts WHERE category=? AND deleted_at IS NULL)`, id, name, name); err != nil {
			return report, err
		}
	}
	if _, err = tx.Exec("DELETE FROM desktop_migration WHERE id=1"); err != nil {
		return report, err
	}
	if err = tx.Commit(); err != nil {
		return DesktopRestoreReport{}, err
	}
	report.Kept = snap.Added - report.Removed
	return report, nil
}
