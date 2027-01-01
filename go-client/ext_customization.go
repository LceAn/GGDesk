package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const customizeID = "ggdesk.customize"

// Keep the image with the launcher database, not a reference to a temporary
// download. Tie custom working directories to the original executable.
const shortcutStyleSchema = `CREATE TABLE IF NOT EXISTS shortcut_style (
	shortcut_id INTEGER PRIMARY KEY REFERENCES shortcuts(id) ON DELETE CASCADE,
	icon TEXT NOT NULL DEFAULT '',
	target TEXT NOT NULL DEFAULT '',
	directory TEXT NOT NULL DEFAULT ''
);
CREATE TRIGGER IF NOT EXISTS shortcut_style_remove AFTER DELETE ON shortcuts
BEGIN
	DELETE FROM shortcut_style WHERE shortcut_id = OLD.id;
END;`

type ShortcutStyle struct {
	ID        int64  `json:"id"`
	HasIcon   bool   `json:"hasIcon"`
	Directory string `json:"directory"`
}

func (a *App) styleDatabase() (*sql.DB, error) {
	if err := a.requireExtension(customizeID); err != nil {
		return nil, err
	}
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	db := a.currentDB()
	if db == nil {
		return nil, errors.New("数据库已关闭")
	}
	return db, nil
}

// Only return presence, never a full library of images at startup.
func (a *App) ListShortcutStyles() ([]ShortcutStyle, error) {
	db, err := a.styleDatabase()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT shortcut_id, icon!='', CASE WHEN target=COALESCE(NULLIF(exe_path,''),lnk_path) THEN directory ELSE '' END
		FROM shortcut_style JOIN shortcuts ON shortcut_id=id WHERE deleted_at IS NULL AND (directory!='' OR icon!='')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ShortcutStyle{}
	for rows.Next() {
		var item ShortcutStyle
		if err := rows.Scan(&item.ID, &item.HasIcon, &item.Directory); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *App) ShortcutIconOverride(id int64) (string, error) {
	db, err := a.styleDatabase()
	if err != nil {
		return "", err
	}
	var icon string
	err = db.QueryRow(`SELECT icon FROM shortcut_style JOIN shortcuts ON shortcut_id=id
		WHERE id=? AND deleted_at IS NULL AND length(icon) < 256000`, id).Scan(&icon)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || !strings.HasPrefix(icon, "data:image/png;base64,") {
		return "", err
	}
	return icon, nil
}

func (a *App) ChooseShortcutIcon(id int64) (bool, error) {
	if _, err := a.styleDatabase(); err != nil {
		return false, err
	}
	if a.ctx == nil {
		return false, errors.New("需要桌面窗口来选择图标")
	}
	file, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:   "选择快捷方式图标",
		Filters: []wailsruntime.FileFilter{{DisplayName: "图片或图标", Pattern: "*.png;*.jpg;*.jpeg;*.ico"}},
	})
	if err != nil || file == "" {
		return false, err
	}
	icon, err := readShortcutArtwork(file)
	if err != nil {
		return false, err
	}
	if err := a.storeShortcutIcon(id, icon); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) ResetShortcutIcon(id int64) error {
	return a.storeShortcutIcon(id, "")
}

func (a *App) storeShortcutIcon(id int64, icon string) error {
	db, err := a.styleDatabase()
	if err != nil {
		return err
	}
	r, err := db.Exec(`INSERT INTO shortcut_style (shortcut_id,icon)
		SELECT id,? FROM shortcuts WHERE id=? AND deleted_at IS NULL
		ON CONFLICT(shortcut_id) DO UPDATE SET icon=excluded.icon`, icon, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return errors.New("快捷方式已被移除")
	}
	a.refreshStyledTiles()
	return nil
}

func supportsDirectory(s Shortcut) bool {
	target := firstNonEmpty(s.ExePath, s.LnkPath)
	return s.SourceType != "system" && s.SourceType != "uwp" &&
		filepath.IsAbs(target) && (strings.EqualFold(filepath.Ext(target), ".exe") || strings.EqualFold(filepath.Ext(target), ".lnk"))
}

// A migrated link stays a link in storage. Only resolve a local program
// on explicit requests that need the executable rather than the shell item.
func resolveProgram(s Shortcut) (Shortcut, error) {
	target := firstNonEmpty(s.ExePath, s.LnkPath)
	if !strings.EqualFold(filepath.Ext(target), ".lnk") {
		return s, nil
	}
	if !supportsDirectory(s) || strings.HasPrefix(filepath.ToSlash(target), "//") {
		return s, errors.New("仅支持本地程序快捷方式")
	}
	paths, args := scanLinkTargets([]string{target})
	if len(paths) != 1 || len(args) != 1 || !filepath.IsAbs(paths[0]) || !strings.EqualFold(filepath.Ext(paths[0]), ".exe") {
		return s, errors.New("该快捷方式没有可用的程序目标")
	}
	s.ExePath, s.Args = paths[0], args[0]
	return s, nil
}

func validateWorkingDirectory(dir string) error {
	if !filepath.IsAbs(dir) || strings.HasPrefix(filepath.ToSlash(dir), "//") || strings.ContainsAny(dir, "\x00\r\n") {
		return errors.New("请选择本地绝对目录")
	}
	if f, err := os.Stat(dir); err != nil || !f.IsDir() {
		return errors.New("工作目录不可用，请重新选择或还原默认值")
	}
	return nil
}

func (a *App) SetShortcutDirectory(id int64, directory string) error {
	db, err := a.styleDatabase()
	if err != nil {
		return err
	}
	item, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	directory = strings.TrimSpace(directory)
	if directory != "" {
		if !supportsDirectory(item) {
			return errors.New("只有独立的程序文件支持工作目录")
		}
		if _, err := resolveProgram(item); err != nil {
			return err
		}
		if err := validateWorkingDirectory(directory); err != nil {
			return err
		}
		directory = filepath.Clean(directory)
	}
	result, err := db.Exec(`INSERT INTO shortcut_style(shortcut_id,target,directory)
		SELECT id,COALESCE(NULLIF(exe_path,''),lnk_path,''),? FROM shortcuts
		WHERE id=? AND deleted_at IS NULL AND COALESCE(NULLIF(exe_path,''),lnk_path,'')=?
		ON CONFLICT(shortcut_id) DO UPDATE SET target=excluded.target,directory=excluded.directory`, directory, id, firstNonEmpty(item.ExePath, item.LnkPath))
	if err == nil {
		if count, _ := result.RowsAffected(); count == 0 {
			return errors.New("快捷方式已更改，请重新选择")
		}
	}
	return err
}

func (a *App) directoryFor(s Shortcut) (string, error) {
	if !a.extensionEnabled(customizeID) || !supportsDirectory(s) {
		return "", nil
	}
	var dir string
	db := a.currentDB()
	if db == nil {
		return "", errors.New("数据库已关闭")
	}
	err := db.QueryRow("SELECT directory FROM shortcut_style WHERE shortcut_id=? AND target=?", s.ID, firstNonEmpty(s.ExePath, s.LnkPath)).Scan(&dir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err == nil && dir != "" {
		err = validateWorkingDirectory(dir)
	}
	return dir, err
}

func (a *App) launchWithOptions(s Shortcut, target string, elevated bool) error {
	args := shellArgs(target, s.Args)
	dir, err := a.directoryFor(s)
	if err != nil {
		return err
	}
	if dir != "" && strings.EqualFold(target, firstNonEmpty(s.ExePath, s.LnkPath)) {
		program, err := resolveProgram(s)
		if err != nil {
			return err
		}
		return launchInDirectory(program.ExePath, shellArgs(program.ExePath, program.Args), dir, elevated)
	}
	if elevated {
		return launchElevated(target, args)
	}
	return launchTarget(target, args)
}
