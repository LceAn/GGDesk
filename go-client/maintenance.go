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
	"sync"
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
	exePath, lnkPath, sourceType, err := validateTarget(target)
	if err != nil {
		return err
	}
	// 只有普通程序文件才保留参数；网址 / 快捷方式文件 / 文件夹自带启动信息。
	args = strings.TrimSpace(args)
	if sourceType != "custom" {
		args = ""
	}
	old, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	if old.SourceType == "system" {
		return errors.New("系统命令的目标不能修改；要换一个请重新添加")
	}
	// 目标被其他条目占用时拒绝，避免出现两个入口指向同一程序。
	key := normalizeTarget(firstNonEmpty(exePath, lnkPath))
	existing, err := a.existingTargets()
	if err != nil {
		return err
	}
	oldKey := firstNonEmpty(strings.TrimSpace(old.ExePath), strings.TrimSpace(old.LnkPath))
	if existing[key] && normalizeTarget(oldKey) != key {
		return errors.New("该目标已被其他快捷方式使用")
	}
	if _, err := a.db.Exec(`UPDATE shortcuts SET exe_path = ?, lnk_path = ?, args = ?, source_type = ? WHERE id = ?`,
		exePath, lnkPath, args, sourceType, id); err != nil {
		return err
	}
	a.invalidateIconCache([]string{old.ExePath, old.LnkPath, target})
	return nil
}

// ---------- 批量操作（单事务，替代前端逐条循环调用） ----------

// BatchMoveShortcuts 把多条快捷方式移到指定分类，返回实际改动的条数。
func (a *App) BatchMoveShortcuts(ids []int64, category string) (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	category, err := ensureCategoryName(category)
	if err != nil {
		return 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
		return 0, err
	}
	moved := 0
	for _, id := range ids {
		result, err := tx.Exec(`UPDATE shortcuts SET category = ? WHERE id = ? AND deleted_at IS NULL AND category != ?`, category, id, category)
		if err != nil {
			return moved, err
		}
		if count, err := result.RowsAffected(); err == nil {
			moved += int(count)
		}
	}
	return moved, tx.Commit()
}

// BatchDeleteShortcuts 批量软删除（可撤销），返回移除的条数。它们的热键随即注销。
func (a *App) BatchDeleteShortcuts(ids []int64) (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	removed := 0
	for _, id := range ids {
		result, err := tx.Exec(`UPDATE shortcuts SET deleted_at = CURRENT_TIMESTAMP WHERE id = ? AND deleted_at IS NULL`, id)
		if err != nil {
			return removed, err
		}
		if count, err := result.RowsAffected(); err == nil {
			removed += int(count)
		}
	}
	if err := tx.Commit(); err != nil {
		return removed, err
	}
	a.syncHotkeys()
	return removed, nil
}

// UndoDeleteShortcuts 批量撤销软删除，返回恢复的条数；行上带着的热键一并装回。
func (a *App) UndoDeleteShortcuts(ids []int64) (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	restored := 0
	for _, id := range ids {
		result, err := tx.Exec(`UPDATE shortcuts SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, id)
		if err != nil {
			return restored, err
		}
		if count, err := result.RowsAffected(); err == nil {
			restored += int(count)
		}
	}
	if err := tx.Commit(); err != nil {
		return restored, err
	}
	a.syncHotkeys()
	return restored, nil
}

// purgeSoftDeleted 彻底删除超过 maxAge 的软删除行：撤销提示早已过期，
// 常驻只会让库文件和排序序号无限增长。
func (a *App) purgeSoftDeleted(maxAge time.Duration) int64 {
	db := a.currentDB()
	if db == nil {
		return 0
	}
	result, err := db.Exec(`DELETE FROM shortcuts WHERE deleted_at IS NOT NULL AND deleted_at < ?`,
		time.Now().Add(-maxAge).UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return 0
	}
	count, _ := result.RowsAffected()
	return count
}

// ---------- R27 失效条目检测 ----------

type BrokenReport struct {
	Items  []Shortcut `json:"items"`
	Total  int        `json:"total"`
	ScanMs int64      `json:"scanMs"`
	// Gone 是「应用入口已不存在」的条数：从应用列表（shell:AppsFolder）扫进来的条目，
	// 对应的应用卸载、或开始菜单入口被挪走后，列表里再也找不到它。
	Gone int `json:"gone"`
}

// liveAppIDs 返回应用列表（shell:AppsFolder）里现存的全部条目 ID；known=false 表示拿不到列表。
// 包级变量是为了测试能替换它。
var liveAppIDs = appsFolderItemIDsCached

// 应用列表的枚举要一两秒（GUI 进程里更久），而失效检测是按需触发：
// 结果缓存一小段时间，启动后再在后台预热一次，点「开始检测」时多半已经备好。
const appListCacheTTL = 5 * time.Minute

var (
	appListMu    sync.Mutex
	appListIDs   map[string]bool
	appListKnown bool
	appListAt    time.Time
)

func appsFolderItemIDsCached() (map[string]bool, bool) {
	appListMu.Lock()
	ids, known, at := appListIDs, appListKnown, appListAt
	appListMu.Unlock()
	if known && time.Since(at) < appListCacheTTL {
		return ids, true
	}
	ids, known = appsFolderItemIDs()
	if known {
		appListMu.Lock()
		appListIDs, appListKnown, appListAt = ids, true, time.Now()
		appListMu.Unlock()
	}
	return ids, known
}

// warmAppList 延后几秒在后台预热应用列表缓存，避开启动最忙的那一段。
func warmAppList() {
	go func() {
		time.Sleep(5 * time.Second)
		appsFolderItemIDsCached()
	}()
}

// GetBrokenShortcuts 找出已经失效的条目：目标文件不存在，或者应用入口（应用列表里的那一项）已不存在。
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
	// 应用列表只枚举一次（要一两秒），碰到第一个应用列表条目时才枚举。
	live := map[string]bool{}
	known := false
	for _, s := range shortcuts {
		if s.SourceType == "url" || s.SourceType == "system" || s.SourceType == "desktop_shell" {
			continue // 网页地址无从校验；系统命令不指向文件。
		}
		if s.SourceType == "uwp" {
			id := appsFolderID(s)
			if id == "" {
				continue
			}
			if !known {
				live, known = liveAppIDs()
			}
			if !appsFolderEntryAlive(id, live, known) {
				report.Items = append(report.Items, s)
				report.Gone++
			}
			continue
		}
		target := shortcutFileTarget(s)
		if target == "" {
			report.Items = append(report.Items, s)
			continue
		}
		if expanded, expandErr := expandTargetPath(target); expandErr == nil && expanded != "" {
			target = expanded
		}
		if info, statErr := os.Stat(target); statErr != nil || (info.IsDir() && s.SourceType != "folder") {
			report.Items = append(report.Items, s)
		}
	}
	report.Total = len(report.Items)
	report.ScanMs = time.Since(start).Milliseconds()
	return report, nil
}

// appsFolderID 取出条目在应用列表里的 ID（如 Microsoft.WindowsExplorer）。
// 启动参数形如 shell:AppsFolder\<ID> 时取 ID；否则目标路径本身不是文件 / 网址时就是 ID。
func appsFolderID(s Shortcut) string {
	const prefix = `shell:AppsFolder\`
	for _, value := range []string{s.Args, s.ExePath} {
		value = strings.TrimSpace(value)
		if len(value) > len(prefix) && strings.EqualFold(value[:len(prefix)], prefix) {
			return value[len(prefix):]
		}
	}
	target := strings.TrimSpace(s.ExePath)
	if target != "" && !looksLikeFilesystemPath(target) && !looksLikeURL(target) {
		return target
	}
	return ""
}

// appsFolderEntryAlive 判断应用列表条目是否还能用：ID 还在列表里，或者它是真实文件且文件还在
// （启动时会绕过列表直接打开文件）。列表拿不到时一律当作有效——宁可漏报，不能误导用户删掉好的条目。
func appsFolderEntryAlive(id string, live map[string]bool, known bool) bool {
	if !known || live[id] {
		return true
	}
	_, ok := appListFileTarget(id)
	return ok
}

// appListEntryGone 判断应用列表条目是不是已经不在了，启动前用来拦截。
// 列表里有的直接放行——缓存过期也先用着，启动不能被一两秒的枚举拖慢；
// 列表里没有的才重查一遍：也可能是刚装好、缓存还没刷新，误拦就成了「好端端的应用打不开」。
func appListEntryGone(id string) bool {
	if live, known := peekAppListIDs(); known && live[id] {
		return false
	}
	live, known := liveAppIDs()
	return known && !appsFolderEntryAlive(id, live, true)
}

// peekAppListIDs 取缓存里的应用列表，不管新旧；known=false 表示还没枚举过。
func peekAppListIDs() (map[string]bool, bool) {
	appListMu.Lock()
	defer appListMu.Unlock()
	return appListIDs, appListKnown
}

// TargetCheck 是启动前对目标的存在性检查，前端据此决定直接启动还是先给出「目标已丢失」的引导。
type TargetCheck struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"` // missing：文件不在了；gone：应用列表里的入口不在了；unsupported：系统命令已不再支持
}

// CheckShortcutTarget 启动前看一眼目标还在不在。网页地址无从校验，一律当作可用。
func (a *App) CheckShortcutTarget(id int64) (TargetCheck, error) {
	if err := a.ensureDB(); err != nil {
		return TargetCheck{}, err
	}
	s, err := a.getShortcut(id)
	if err != nil {
		return TargetCheck{}, err
	}
	return checkShortcutTarget(s), nil
}

func checkShortcutTarget(s Shortcut) TargetCheck {
	if s.SourceType == "desktop_shell" {
		return TargetCheck{OK: isShellVirtualPath(s.ExePath), Reason: "system"}
	}
	if s.SourceType == "url" {
		return TargetCheck{OK: true, Reason: "url"}
	}
	if s.SourceType == "system" {
		// 系统命令不指向文件：定义还在就能执行；定义被新版本去掉的（unsupported）提示重新添加。
		if _, ok := lookupSystemCommand(s.ExePath); ok {
			return TargetCheck{OK: true, Reason: "system"}
		}
		return TargetCheck{Reason: "unsupported"}
	}
	if s.SourceType == "uwp" {
		return checkAppListTarget(s)
	}
	// 与 LaunchShortcut 看的是同一个目标：先是 exe_path，没有再看 lnk_path。
	target := strings.TrimSpace(s.ExePath)
	if target == "" {
		target = strings.TrimSpace(s.LnkPath)
	}
	if target == "" {
		return TargetCheck{Reason: "missing"}
	}
	if expanded, err := expandTargetPath(target); err == nil && expanded != "" {
		target = expanded
	}
	info, err := os.Stat(target)
	if err != nil || (info.IsDir() && s.SourceType != "folder") {
		return TargetCheck{Reason: "missing"}
	}
	return TargetCheck{OK: true, Reason: "file"}
}

// checkAppListTarget 应用列表条目：真实文件看文件在不在，其余看条目还在不在列表里。
// 列表拿不到时不拦，后面启动失败会有系统报错；宁可多试一次也不能把好的条目说成失效。
func checkAppListTarget(s Shortcut) TargetCheck {
	if _, ok := appListFileTarget(s.ExePath); ok {
		return TargetCheck{OK: true, Reason: "file"}
	}
	if id := appsFolderID(s); id != "" && appListEntryGone(id) {
		return TargetCheck{Reason: "gone"}
	}
	return TargetCheck{OK: true, Reason: "app"}
}

// ---------- R28 备份管理 ----------

// iconCacheVersion 标识当前图标提取规格。规格升级（尺寸来源、缩放算法）后换个前缀，
// 旧缓存自然失效：启动时清掉，VACUUM 的孤儿清理也会回收。
const iconCacheVersion = "64v6"

// BackupFile 描述备份目录里的一份备份。
type BackupFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
}

// backupsDirOverride 非空时替代默认备份目录，仅供测试把备份指到临时目录。
var backupsDirOverride string

func backupsDir() string {
	if backupsDirOverride != "" {
		return backupsDirOverride
	}
	return filepath.Join(dataDir(), "backups")
}

// ListBackups 列出备份目录里的数据库备份，按修改时间精确倒序。
func (a *App) ListBackups() ([]BackupFile, error) {
	entries, err := os.ReadDir(backupsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupFile{}, nil
		}
		return nil, err
	}
	type rankedBackup struct {
		file    BackupFile
		modTime time.Time
	}
	ranked := []rankedBackup{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		ranked = append(ranked, rankedBackup{
			file: BackupFile{
				Name:     entry.Name(),
				Path:     filepath.Join(backupsDir(), entry.Name()),
				Size:     info.Size(),
				Modified: info.ModTime().Format("2006-01-02 15:04"),
			},
			modTime: info.ModTime(),
		})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if !ranked[i].modTime.Equal(ranked[j].modTime) {
			return ranked[i].modTime.After(ranked[j].modTime)
		}
		return ranked[i].file.Name > ranked[j].file.Name
	})
	files := make([]BackupFile, len(ranked))
	for i, item := range ranked {
		files[i] = item.file
	}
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

// RevealPath 在资源管理器中定位一个扫描发现的文件（尚未入库的也能定位）。
func (a *App) RevealPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("路径为空")
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return errors.New("文件不存在")
	}
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", "/select,"+path).Start()
	}
	return execExplorer(filepath.Dir(path))
}

// PickDirectory 弹出 Wails 原生系统目录选择对话框；取消时返回空串。
func (a *App) PickDirectory(title string) (string, error) {
	if a.ctx == nil {
		return "", errors.New("应用尚未就绪")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "选择目录"
	}
	picked, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: title,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(picked), nil
}

// PickOutputFolder 弹出系统目录选择对话框；取消时返回空串。
func (a *App) PickOutputFolder() (string, error) {
	return a.PickDirectory("选择 .lnk 输出目录")
}

// PickShortcutFile 弹出原生文件选择对话框，供「手动添加」和「编辑目标路径」选定目标程序。
func (a *App) PickShortcutFile() (string, error) {
	if a.ctx == nil {
		return "", errors.New("应用尚未就绪")
	}
	picked, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "选择目标程序或快捷方式",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "程序与快捷方式 (*.exe, *.lnk, *.bat, *.cmd)", Pattern: "*.exe;*.lnk;*.bat;*.cmd"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(picked), nil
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
	return cleanBackupFiles(files, keep)
}

// cleanBackupFiles 从「按时间倒序」的备份列表里删掉 keep 之后的旧文件。
func cleanBackupFiles(files []BackupFile, keep int) (int, error) {
	if keep < 0 {
		keep = 0
	}
	if len(files) <= keep {
		return 0, nil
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

// VacuumDatabase 先清理孤儿图标缓存，再 VACUUM 与 WAL checkpoint 真正回收空间并做完整性检查。
func (a *App) VacuumDatabase() (MaintenanceReport, error) {
	if err := a.ensureDB(); err != nil {
		return MaintenanceReport{}, err
	}
	report := MaintenanceReport{}
	if info, err := os.Stat(a.dbPath); err == nil {
		report.SizeBefore = info.Size()
	}
	// 先删孤儿缓存再 VACUUM，释放出来的页才能真正被 VACUUM 回收。
	_, _ = a.db.Exec(`DELETE FROM icon_cache WHERE key NOT IN (
		SELECT ? || '|' || COALESCE(exe_path, '') FROM shortcuts WHERE deleted_at IS NULL AND COALESCE(exe_path, '') != ''
		UNION
		SELECT ? || '|' || COALESCE(lnk_path, '') FROM shortcuts WHERE deleted_at IS NULL AND COALESCE(lnk_path, '') != ''
	)`, iconCacheVersion, iconCacheVersion)
	if _, err := a.db.Exec(`VACUUM`); err != nil {
		return report, err
	}
	_, _ = a.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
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

// looksLikeURI 判断目标是不是「协议:内容」形态的 URI（ms-settings:display、ms-screenclip:、mailto:）：
// 它没有所在目录，交给 ShellExecute 时不能传工作目录。盘符路径（c:\x，或 c:x 这种带相对路径的）不算。
func looksLikeURI(target string) bool {
	target = strings.TrimSpace(target)
	colon := strings.IndexByte(target, ':')
	// 没有冒号，或者冒号前只有一个字符（盘符），都不是协议。
	if colon < 2 {
		return false
	}
	for i := 0; i < colon; i++ {
		c := target[i]
		// 协议名：首字符是字母，其余是字母、数字或 + - .。
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if letter || (i > 0 && ((c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.')) {
			continue
		}
		return false
	}
	return true
}

// expandTargetPath 展开 %变量% 形态的环境变量（Windows 路径的常见写法）。
func expandTargetPath(target string) (string, error) {
	if !strings.Contains(target, "%") {
		return target, nil
	}
	return expandEnvStrings(target)
}

// targetKind 判断手动指定/编辑的目标属于哪一类：folder / url / lnk / 普通文件。
// 文件夹是启动器的常见需求（打开下载目录、项目目录），单独成类以便各处区别对待。
func targetKind(target string) (kind string, err error) {
	if looksLikeURL(target) {
		return "url", nil
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(target)), systemCommandPrefix) {
		return "", errors.New("系统命令请在快捷页空白处右键，选「添加系统命令」")
	}
	info, statErr := os.Stat(target)
	if statErr != nil {
		// 环境变量形态（%LOCALAPPDATA%\...）展开后再试一次。
		if expanded, expandErr := expandTargetPath(target); expandErr == nil && expanded != target {
			return targetKind(expanded)
		}
		return "", errors.New("目标文件不存在，请检查路径")
	}
	if info.IsDir() {
		return "folder", nil
	}
	if strings.EqualFold(filepath.Ext(target), ".lnk") {
		return "lnk", nil
	}
	return "file", nil
}

// validateTarget 校验目标存在并归一化：返回落库用的 exePath / lnkPath / sourceType。
func validateTarget(target string) (exePath, lnkPath, sourceType string, err error) {
	kind, err := targetKind(target)
	if err != nil {
		return "", "", "", err
	}
	switch kind {
	case "url":
		return target, "", "url", nil
	case "lnk":
		return "", target, "start_menu", nil
	case "folder":
		return target, "", "folder", nil
	}
	return target, "", "custom", nil
}

// AddManualShortcut 手动添加一个指向本地文件、文件夹或网页的快捷方式。
func (a *App) AddManualShortcut(name, target, category string) (Shortcut, error) {
	if err := a.ensureDB(); err != nil {
		return Shortcut{}, err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return Shortcut{}, errors.New("目标路径不能为空")
	}
	exePath, lnkPath, sourceType, err := validateTarget(target)
	if err != nil {
		return Shortcut{}, err
	}
	existing, err := a.existingTargets()
	if err != nil {
		return Shortcut{}, err
	}
	dupKey := normalizeTarget(firstNonEmpty(exePath, lnkPath))
	if existing[dupKey] {
		return Shortcut{}, errors.New("该目标已在快捷页中")
	}
	return a.insertManualShortcut(name, exePath, lnkPath, sourceType, "", category)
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

// DataStats 数据页展示的存储概况。
type DataStats struct {
	DbSize        int64 `json:"dbSize"`
	IconCacheRows int64 `json:"iconCacheRows"`
}

// GetDataStats 统计数据库文件大小与图标缓存行数。
func (a *App) GetDataStats() (DataStats, error) {
	if err := a.ensureDB(); err != nil {
		return DataStats{}, err
	}
	stats := DataStats{}
	if info, err := os.Stat(a.dbPath); err == nil {
		stats.DbSize = info.Size()
	}
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM icon_cache`).Scan(&stats.IconCacheRows)
	return stats, nil
}

// ResetWindowPosition 清除记住的几何并居中，救回跑到屏幕外的窗口。
func (a *App) ResetWindowPosition() error {
	a.saveSettingValue("window_geometry", "")
	a.saveSettingValue("minimal_geometry", "")
	if a.ctx != nil {
		wailsruntime.WindowCenter(a.ctx)
	}
	return nil
}
