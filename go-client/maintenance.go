package main

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ---------- R25 自定义排序 ----------

// ReorderShortcuts 把 dragID 移动到 targetID 之前（自定义排序）。
// 仅在排序方式为 custom 时可见；顺序持久化在 shortcuts.sort_order。
func (a *App) ReorderShortcuts(dragID, targetID int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	if dragID == targetID {
		return nil
	}
	rows, err := a.db.Query(`SELECT id FROM shortcuts
		WHERE deleted_at IS NULL
		ORDER BY COALESCE(is_pinned, 0) DESC, sort_order ASC, LOWER(name) ASC`)
	if err != nil {
		return err
	}
	order := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	from, to := -1, -1
	for i, id := range order {
		if id == dragID {
			from = i
		}
		if id == targetID {
			to = i
		}
	}
	if from < 0 || to < 0 {
		return sql.ErrNoRows
	}
	// 摘下拖拽项再插到目标之前；跨置顶边界时以目标所在组为准。
	moved := order[from]
	order = append(order[:from], order[from+1:]...)
	insertAt := to
	if from < to {
		insertAt = to - 1
	}
	order = append(order, 0)
	copy(order[insertAt+1:], order[insertAt:])
	order[insertAt] = moved

	return a.writeShortcutOrder(order)
}

func (a *App) writeShortcutOrder(order []int64) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 1-based：0 保留给"从未排序"的行，便于启动时一次性回填。
	for i, id := range order {
		if _, err := tx.Exec(`UPDATE shortcuts SET sort_order = ? WHERE id = ?`, i+1, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- R26 编辑目标路径 ----------

// UpdateShortcutTarget 修改快捷方式的启动目标与参数，并使其图标缓存失效。
func (a *App) UpdateShortcutTarget(id int64, target string, args string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("目标路径不能为空")
	}
	isURL := looksLikeURL(target)
	if !isURL {
		if info, err := os.Stat(target); err != nil || info.IsDir() {
			return errors.New("目标文件不存在，请检查路径")
		}
	}
	old, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	// 目标被其他条目占用时拒绝，避免出现两个入口指向同一程序。
	key := normalizeTarget(target)
	existing, err := a.existingTargets()
	if err != nil {
		return err
	}
	if existing[key] && normalizeTarget(shortcutFileTarget(old)) != key {
		return errors.New("该目标已被其他快捷方式使用")
	}

	var exePath, lnkPath, sourceType string
	switch {
	case isURL:
		exePath, sourceType = target, "url"
	case strings.EqualFold(filepath.Ext(target), ".lnk"):
		lnkPath, sourceType = target, "start_menu"
	default:
		exePath, sourceType = target, "custom"
	}
	if _, err := a.db.Exec(`UPDATE shortcuts SET exe_path = ?, lnk_path = ?, args = ?, source_type = ? WHERE id = ?`,
		exePath, lnkPath, strings.TrimSpace(args), sourceType, id); err != nil {
		return err
	}
	a.invalidateIconCache([]string{old.ExePath, old.LnkPath, target})
	return nil
}

// ---------- R27 失效条目检测 ----------

type BrokenReport struct {
	Items  []Shortcut `json:"items"`
	Total  int        `json:"total"`
	ScanMs int64      `json:"scanMs"`
}

// GetBrokenShortcuts 找出目标文件已不存在的条目（UWP 条目无法校验，跳过）。
func (a *App) GetBrokenShortcuts() (BrokenReport, error) {
	if err := a.ensureDB(); err != nil {
		return BrokenReport{}, err
	}
	start := time.Now()
	shortcuts, err := a.ListShortcuts(ShortcutFilter{SortBy: "name"})
	if err != nil {
		return BrokenReport{}, err
	}
	report := BrokenReport{}
	for _, s := range shortcuts {
		if s.SourceType == "uwp" || s.SourceType == "url" {
			continue // AppsFolder / 网页目标不是文件系统路径，无法可靠校验。
		}
		target := shortcutFileTarget(s)
		if target == "" {
			report.Items = append(report.Items, s)
			continue
		}
		if info, err := os.Stat(target); err != nil || info.IsDir() {
			report.Items = append(report.Items, s)
		}
	}
	report.Total = len(report.Items)
	report.ScanMs = time.Since(start).Milliseconds()
	return report, nil
}

// ---------- R28 备份管理 ----------

type BackupFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

func backupsDir() string {
	return filepath.Join(dataDir(), "backups")
}

// ListBackups 列出备份目录里的数据库备份，按时间倒序。
func (a *App) ListBackups() ([]BackupFile, error) {
	entries, err := os.ReadDir(backupsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupFile{}, nil
		}
		return nil, err
	}
	files := []BackupFile{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, BackupFile{
			Name:     entry.Name(),
			Path:     filepath.Join(backupsDir(), entry.Name()),
			Size:     info.Size(),
			Modified: info.ModTime().Format("2006-01-02 15:04"),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })
	return files, nil
}

// OpenBackupsDir 用资源管理器打开备份目录。
func (a *App) OpenBackupsDir() error {
	if err := os.MkdirAll(backupsDir(), 0755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", backupsDir()).Start()
	}
	wailsruntime.BrowserOpenURL(a.ctx, "file://"+backupsDir())
	return nil
}

// execExplorer 打开本地目录：Windows 用资源管理器，其他平台交给系统默认处理。
func execExplorer(dir string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", dir).Start()
	}
	return exec.Command("xdg-open", dir).Start()
}

// CleanOldBackups 只保留最近 keep 份备份，返回删除的数量。
func (a *App) CleanOldBackups(keep int) (int, error) {
	if keep < 1 {
		return 0, errors.New("至少保留 1 份备份")
	}
	files, err := a.ListBackups()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, file := range files[keep:] {
		if err := os.Remove(file.Path); err == nil {
			removed++
		}
	}
	return removed, nil
}

// ---------- R36 数据库维护 ----------

type MaintenanceReport struct {
	SizeBefore int64  `json:"sizeBefore"`
	SizeAfter  int64  `json:"sizeAfter"`
	Integrity  string `json:"integrity"`
}

// VacuumDatabase 整理数据库文件并做快速完整性检查。
func (a *App) VacuumDatabase() (MaintenanceReport, error) {
	if err := a.ensureDB(); err != nil {
		return MaintenanceReport{}, err
	}
	report := MaintenanceReport{}
	if info, err := os.Stat(a.dbPath); err == nil {
		report.SizeBefore = info.Size()
	}
	if _, err := a.db.Exec(`VACUUM`); err != nil {
		return report, err
	}
	_, _ = a.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	// 图标缓存孤儿清理：目标已不在库里的条目（含历史版本前缀）一并删除。
	_, _ = a.db.Exec(`DELETE FROM icon_cache WHERE key NOT IN (
		SELECT '48|' || COALESCE(exe_path, '') FROM shortcuts WHERE COALESCE(exe_path, '') != ''
		UNION
		SELECT '48|' || COALESCE(lnk_path, '') FROM shortcuts WHERE COALESCE(lnk_path, '') != ''
	)`)
	if err := a.db.QueryRow(`PRAGMA integrity_check(1)`).Scan(&report.Integrity); err != nil {
		report.Integrity = "检查失败: " + err.Error()
	}
	if info, err := os.Stat(a.dbPath); err == nil {
		report.SizeAfter = info.Size()
	}
	return report, nil
}

// ---------- R37 手动添加 ----------

// looksLikeURL 判断目标是否为网页地址；网页快捷方式不做文件校验。
func looksLikeURL(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// AddManualShortcut 手动添加一个指向本地文件或网页的快捷方式。
func (a *App) AddManualShortcut(name, target, category string) (Shortcut, error) {
	if err := a.ensureDB(); err != nil {
		return Shortcut{}, err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return Shortcut{}, errors.New("目标路径不能为空")
	}
	isURL := looksLikeURL(target)
	if !isURL {
		if info, err := os.Stat(target); err != nil || info.IsDir() {
			return Shortcut{}, errors.New("目标文件不存在，请检查路径")
		}
	}
	existing, err := a.existingTargets()
	if err != nil {
		return Shortcut{}, err
	}
	if existing[normalizeTarget(target)] {
		return Shortcut{}, errors.New("该目标已在快捷页中")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
	}
	if len([]rune(name)) > 120 {
		return Shortcut{}, errors.New("名称不能超过 120 个字符")
	}
	category = cleanCategory(category)
	if category == "" || category == defaultCategory {
		if suggested := SuggestCategory(name, target, "custom"); suggested != "" {
			category = suggested
		} else {
			category = defaultCategory
		}
	}
	sourceType := "custom"
	var lnkPath string
	if isURL {
		sourceType = "url"
	} else if strings.EqualFold(filepath.Ext(target), ".lnk") {
		lnkPath = target
		sourceType = "start_menu"
		target = ""
	}
	result, err := a.db.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, category, added_at, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts))`,
		name, target, lnkPath, sourceType, category, time.Now().Format(time.RFC3339))
	if err != nil {
		return Shortcut{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Shortcut{}, err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
		return Shortcut{}, err
	}
	return a.getShortcut(id)
}

// ---------- R23 拖放文件批量入库 ----------

// ImportDroppedFiles 处理拖进窗口的 exe/lnk 文件；支持目录（扫描一层）。
func (a *App) ImportDroppedFiles(paths []string) (ImportReport, error) {
	if err := a.ensureDB(); err != nil {
		return ImportReport{}, err
	}
	var targets []string
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			// 目录只收一层里的 exe/lnk，避免一次拖入整盘目录造成数据库暴涨。
			sub, err := os.ReadDir(path)
			if err != nil {
				continue
			}
			for _, entry := range sub {
				ext := strings.ToLower(filepath.Ext(entry.Name()))
				if entry.IsDir() || (ext != ".exe" && ext != ".lnk") {
					continue
				}
				targets = append(targets, filepath.Join(path, entry.Name()))
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".exe" && ext != ".lnk" {
			continue
		}
		targets = append(targets, path)
	}

	report := ImportReport{}
	existing, err := a.existingTargets()
	if err != nil {
		return report, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	for _, target := range targets {
		key := normalizeTarget(target)
		if key == "" || existing[key] {
			report.Skipped++
			continue
		}
		name := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
		category := SuggestCategory(name, target, "custom")
		if category == "" {
			category = defaultCategory
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
			return report, err
		}
		var exePath, lnkPath string
		sourceType := "custom"
		if strings.EqualFold(filepath.Ext(target), ".lnk") {
			lnkPath = target
			sourceType = "start_menu"
		} else {
			exePath = target
		}
		if _, err := tx.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, category, added_at, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts))`,
			name, exePath, lnkPath, sourceType, category, time.Now().Format(time.RFC3339)); err != nil {
			return report, err
		}
		existing[key] = true
		report.Added++
	}
	if err := tx.Commit(); err != nil {
		return report, err
	}
	return report, nil
}

// ---------- R38 窗口位置重置 ----------

// ResetWindowPosition 清除记住的几何并居中，救回跑到屏幕外的窗口。
func (a *App) ResetWindowPosition() error {
	a.saveSettingValue("window_geometry", "")
	if a.ctx != nil {
		wailsruntime.WindowCenter(a.ctx)
	}
	return nil
}
