package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	_ "modernc.org/sqlite"
)

const defaultCategory = "默认"

// appVersion 展示在「关于」页，随发布手动更新。
const appVersion = "1.9.0"

type App struct {
	ctx    context.Context
	db     *sql.DB
	dbPath string
	mu     sync.Mutex

	// scanCancelled 由前端「停止扫描」置位，扫描循环在每个目录/文件处检查。
	scanCancelled atomic.Bool

	// hotkey 管理全局热键和各快捷方式自己的启动热键；在 startup 里按配置注册。
	hotkey *hotkeyService

	// hotkeyPause 是「录制组合键期间暂停热键」的租约计时器，见 PauseHotkeys。
	hotkeyPause hotkeyLease

	// exitRequested 为真表示这次关闭是明确要退出程序（托盘菜单的「退出 GGDesk」）。
	// 选了「最小化到托盘」时，别的关闭请求（Alt+F4 等）都会被 beforeClose 改成收进托盘。
	exitRequested atomic.Bool

	// tray 是右下角的托盘图标：窗口收进托盘或隐藏到后台之后，靠它唤回和退出。
	tray *trayService

	// fence 是桌面格子：读、挪桌面的图标，把格子画在桌面上。
	fence   *desktopFenceService
	corners *hotCornerService

	// systemTheme 是系统（Windows）此刻的深浅色："light" / "dark"；桌面图层按它配色。
	systemTheme string

	// justUpdated 为真表示这个进程是自动更新换好文件之后被重新启动的：启动完成后清掉旧程序，并告诉界面一声。
	justUpdated bool

	// 自动更新：刚检查到的新版本（记着省得再问一次），和下载好、校验过、等着装的那份。
	updateRelease *githubRelease
	staged        *stagedUpdate

	// readSettings 是读设置包的另一条路，只给测试用（换成不碰真实 config.ini 的实现）；为空时走 GetSettingsBundle。
	readSettings func() (SettingsBundle, error)

	// hotkeysManuallyPaused 为真表示用户在托盘菜单里关掉了全部热键（比如玩游戏期间）。
	// 和录制组合键时的临时暂停不同：一直停到用户自己打开，重启后不再保留。
	hotkeysManuallyPaused atomic.Bool
}

// scanEventName 是扫描进度事件的名称，前端 EventsOn 订阅同名事件。
const scanEventName = "scan:progress"

// scanResultEventName 携带增量扫描结果，前端收到后即时追加到列表。
const scanResultEventName = "scan:results"

// ScanProgress 描述一次扫描的实时进度。Total 未知（目录深度不可预判），
// 因此只上报已发现数量与当前处理路径。
type ScanProgress struct {
	Phase     string `json:"phase"`
	Found     int    `json:"found"`
	Current   string `json:"current"`
	Done      bool   `json:"done"`
	Cancelled bool   `json:"cancelled"`
}

type Overview struct {
	DBPath      string   `json:"dbPath"`
	Total       int      `json:"total"`
	Categories  []string `json:"categories"`
	Accent      string   `json:"accent"`
	RuntimeNote string   `json:"runtimeNote"`
	Version     string   `json:"version"`
}

type Shortcut struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ExePath    string `json:"exePath"`
	LnkPath    string `json:"lnkPath"`
	Args       string `json:"args"`
	SourceType string `json:"sourceType"`
	Category   string `json:"category"`
	RunCount   int    `json:"runCount"`
	Pinned     bool   `json:"pinned"`
	AddedAt    string `json:"addedAt"`
	LastRunAt  string `json:"lastRunAt"`
	// Hotkey 是这条快捷方式自己的全局启动热键（规范形式，如 Ctrl+Alt+Q）；空串表示没有。
	Hotkey string `json:"hotkey"`
	// Aliases 是搜索用的别名（空格分隔，如 "wx weixin 微信"）；搜索时名称和别名都会匹配，别名同样支持拼音。
	Aliases string `json:"aliases"`
}

type ShortcutFilter struct {
	Category string `json:"category"`
	Query    string `json:"query"`
	SortBy   string `json:"sortBy"`
}

type ScanOptions struct {
	CustomPath       string `json:"customPath"`
	IncludeStartMenu bool   `json:"includeStartMenu"`
	IncludeUWP       bool   `json:"includeUWP"`
	Limit            int    `json:"limit"`
}

type ScanResult struct {
	Name         string        `json:"name"`
	ExePath      string        `json:"exePath"`
	LnkPath      string        `json:"lnkPath"`
	Args         string        `json:"args"`
	SelectedExes []string      `json:"selectedExes"`
	AllExes      []ScanExeInfo `json:"allExes"`
	SourceType   string        `json:"sourceType"`
	RootPath     string        `json:"rootPath"`
	Category     string        `json:"category"`
	Status       string        `json:"status"`
	Selected     bool          `json:"selected"`
}

func NewApp() *App {
	return &App{hotkey: &hotkeyService{}, tray: &trayService{}, fence: newDesktopFenceService(), corners: newHotCornerService()}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.ensureDB(); err != nil {
		fmt.Println("database startup:", err)
		return
	}
	if a.hotkey != nil {
		a.hotkey.onLaunch = a.launchFromHotkey
		a.hotkey.summonPosition = a.popupPositionSetting
		a.hotkey.start(ctx, a.hotkeySetting())
		// 各快捷方式自己的热键要等热键线程起来才注册得上。
		a.syncHotkeys()
	}
	if a.tray != nil {
		a.tray.onExit = a.quitFromTray
		a.tray.onSettings = a.openSettingsFromTray
		a.tray.onDesktop = a.openDesktopFromTray
		a.tray.paused = func() bool { return a.HotkeysPaused() }
		a.tray.togglePause = a.toggleHotkeysFromTray
		a.tray.summonPosition = a.popupPositionSetting
		a.tray.start(ctx)
	}
	if a.fence != nil {
		a.fence.saveSetting = a.saveSettingValue
		a.fence.progress = a.emitFenceProgress
		a.fence.onWeather = a.emitWeather
		a.fence.start()
	}
	if a.corners != nil {
		a.corners.run = a.runCornerAction
		a.corners.start(a.GetHotCornerSettings())
	}
	a.applyWindowTheme()
	// 自动更新：后台隔一阵子看一眼有没有新版本；刚更新完的话，清理旧程序、告诉界面一声。
	go a.updateCheckLoop()
	if a.justUpdated {
		go removeReplacedExecutableLater()
		if from, ok := takeInstalledMark(); ok {
			go func() {
				time.Sleep(4 * time.Second)
				emitUpdateEvent(a.ctx, updateInstalledEvent, map[string]string{"from": from, "to": appVersion})
			}()
		}
	}
	a.applyAlwaysOnTop()
	a.restoreWindowGeometry()
	warmIconSources()
	warmAppList()
	// 自动备份放最后台执行，不挡启动。
	go a.autoBackup()
}

// applyAlwaysOnTop 按配置恢复窗口置顶状态。
func (a *App) applyAlwaysOnTop() {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return
	}
	if bundle.Settings["always_on_top"] == "true" && a.ctx != nil {
		wailsruntime.WindowSetAlwaysOnTop(a.ctx, true)
	}
}

// SetAlwaysOnTop 切换窗口置顶并持久化。
func (a *App) SetAlwaysOnTop(enabled bool) error {
	if a.ctx != nil {
		wailsruntime.WindowSetAlwaysOnTop(a.ctx, enabled)
	}
	a.saveSettingValue("always_on_top", map[bool]string{true: "true", false: "false"}[enabled])
	return nil
}

// autoBackup 距上次自动备份超过 7 天时静默备份一次，并清理旧备份与过期日志。
func (a *App) autoBackup() {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	needBackup := true
	if last := strings.TrimSpace(bundle.Settings["last_auto_backup"]); last == today {
		needBackup = false
	} else if parsed, err := time.Parse("2006-01-02", last); err == nil && time.Since(parsed) < 7*24*time.Hour {
		needBackup = false
	}
	if needBackup {
		if _, err := a.AutoBackupDatabase(); err != nil {
			log.Println("auto backup:", err)
		} else {
			a.saveSettingValue("last_auto_backup", today)
			_, _ = a.CleanOldBackups(10)
		}
	}
	if db := a.currentDB(); db != nil {
		_, _ = db.Exec(`PRAGMA optimize`)
	}
	// 软删除行保留 30 天供撤销，之后彻底清掉，避免库文件随使用无限增长。
	a.purgeSoftDeleted(30 * 24 * time.Hour)
	cleanupOldLogs(30 * 24 * time.Hour)
}

// currentDB 加锁读取当前数据库连接，避免异步 goroutine 与 ResetDatabase/RestoreBackup 产生空指针竞态。
func (a *App) currentDB() *sql.DB {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.db
}

// cleanupOldLogs 删除超过 maxAge 的按天日志，防止 logs 目录无限增长。
func cleanupOldLogs(maxAge time.Duration) {
	entries, err := os.ReadDir(filepath.Join(dataDir(), "logs"))
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "ggdesk-") || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dataDir(), "logs", entry.Name()))
		}
	}
}

// LogFrontend 供前端把日志/错误传到后端日志（无 devtools 时的调试通道）。
func (a *App) LogFrontend(message string) {
	log.Println("[FRONTEND]", message)
}

func (a *App) ensureDB() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db != nil {
		return nil
	}

	dbPath, err := locateDatabase()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return err
	}

	// SQLite 单写特性：强制串行连接，避免连接池多连接互相争锁导致 SQLITE_BUSY。
	// 通过 _pragma 设置：busy_timeout（遇锁等待5秒）、WAL 模式、NORMAL 同步。
	// modernc.org/sqlite 会优先处理 busy_timeout pragma（见其 driver.go 注释）。
	dsn := dbPath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	a.db = db
	a.dbPath = dbPath
	if err := a.initSchema(); err != nil {
		return err
	}
	// PRAGMA optimize 让 SQLite 按实际使用情况整理统计信息与索引。
	if _, err := db.Exec(`PRAGMA optimize`); err != nil {
		return err
	}
	return nil
}

func locateDatabase() (string, error) {
	return userDatabasePath(), nil
}

func (a *App) initSchema() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS shortcuts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			exe_path TEXT,
			lnk_path TEXT,
			args TEXT,
			icon_path TEXT,
			source_type TEXT,
			category TEXT DEFAULT '默认',
			run_count INTEGER DEFAULT 0,
			is_pinned BOOLEAN DEFAULT 0,
			added_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			last_run_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT UNIQUE NOT NULL,
			sort_order INTEGER DEFAULT 0
		)`,
		// 图标二级缓存：重启后免去逐个调用系统 API 重新提取。
		`CREATE TABLE IF NOT EXISTS icon_cache (
			key TEXT PRIMARY KEY,
			data_url TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_shortcuts_category ON shortcuts(category)`,
		`CREATE INDEX IF NOT EXISTS idx_shortcuts_is_pinned ON shortcuts(is_pinned)`,
		`CREATE INDEX IF NOT EXISTS idx_shortcuts_added_at ON shortcuts(added_at)`,
	}
	for _, q := range queries {
		if _, err := a.db.Exec(q); err != nil {
			return err
		}
	}
	if err := a.ensureColumn("shortcuts", "category", "TEXT DEFAULT '默认'"); err != nil {
		return err
	}
	// 老库可能还没有 is_pinned（Beta 期建的表），补一列让置顶在升级后可用。
	if err := a.ensureColumn("shortcuts", "is_pinned", "BOOLEAN DEFAULT 0"); err != nil {
		return err
	}
	// 记录最近一次启动时间，用于首页「最近使用」分区。
	if err := a.ensureColumn("shortcuts", "last_run_at", "TEXT"); err != nil {
		return err
	}
	// 软删除列：支持「已移除」的撤销；NULL 表示正常，非空表示已删除时间。
	if err := a.ensureColumn("shortcuts", "deleted_at", "TIMESTAMP"); err != nil {
		return err
	}
	// 自定义排序列：仅「自定义」排序方式读取；0 表示从未手动排序。
	if err := a.ensureColumn("shortcuts", "sort_order", "INTEGER DEFAULT 0"); err != nil {
		return err
	}
	// 每条快捷方式自己的全局热键（规范形式如 Ctrl+Alt+Q）；空表示没有。
	if err := a.ensureColumn("shortcuts", "hotkey", "TEXT"); err != nil {
		return err
	}
	// 搜索别名：名称之外的检索词（wx / weixin / 微信 都能找到「微信」）。
	if err := a.ensureColumn("shortcuts", "aliases", "TEXT"); err != nil {
		return err
	}
	// 一次性回填：把从未排序的行按录入顺序编号，之后的插入都显式取 max+1。
	if _, err := a.db.Exec(`UPDATE shortcuts SET sort_order = id WHERE sort_order = 0`); err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, ?)`, defaultCategory, 0); err != nil {
		return err
	}
	if _, err := a.db.Exec(`UPDATE shortcuts SET category = ? WHERE category IS NULL OR TRIM(category) = ''`, defaultCategory); err != nil {
		return err
	}
	// 老库清洗：历史版本允许创建名为"全部"的真实分类，会与虚拟筛选标签冲突；
	// 统一并回默认分类后删掉。
	if _, err := a.db.Exec(`UPDATE shortcuts SET category = ? WHERE TRIM(category) = ?`, defaultCategory, reservedCategoryName); err != nil {
		return err
	}
	if _, err := a.db.Exec(`DELETE FROM categories WHERE TRIM(name) = ?`, reservedCategoryName); err != nil {
		return err
	}
	// 旧规格的图标缓存已不会被读取，启动时顺手清掉，省得白占库文件空间。
	if _, err := a.db.Exec(`DELETE FROM icon_cache WHERE key NOT LIKE ?`, iconCacheVersion+"|%"); err != nil {
		return err
	}
	return a.backfillCategories()
}

func (a *App) ensureColumn(table, name, definition string) error {
	rows, err := a.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var colName, colType string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &colName, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if colName == name {
			return nil
		}
	}
	_, err = a.db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, name, definition))
	return err
}

func (a *App) backfillCategories() error {
	rows, err := a.db.Query(`SELECT DISTINCT category FROM shortcuts WHERE category IS NOT NULL AND TRIM(category) != '' AND deleted_at IS NULL`)
	if err != nil {
		return err
	}
	values := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		values = append(values, cleanCategory(name))
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, name := range values {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO categories (name) VALUES (?)`, name); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) GetOverview() (Overview, error) {
	if err := a.ensureDB(); err != nil {
		return Overview{}, err
	}
	var total int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM shortcuts WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		return Overview{}, err
	}
	categories, err := a.GetCategories(false)
	if err != nil {
		return Overview{}, err
	}
	return Overview{
		DBPath:      a.dbPath,
		Total:       total,
		Categories:  categories,
		Accent:      "#1a73e8",
		RuntimeNote: "Go 后端 + Wails WebView，扫描和数据操作会逐步迁到后台任务。",
		Version:     appVersion,
	}, nil
}

// shortcutSelect 是 ListShortcuts 一类查询统一使用的列清单。
const shortcutSelect = `SELECT id, name, COALESCE(exe_path, ''), COALESCE(lnk_path, ''), COALESCE(args, ''),
		COALESCE(source_type, ''), COALESCE(category, '默认'), COALESCE(run_count, 0),
		COALESCE(is_pinned, 0), COALESCE(added_at, ''), COALESCE(last_run_at, ''), COALESCE(hotkey, ''),
		COALESCE(aliases, '')
		FROM shortcuts`

func (a *App) ListShortcuts(filter ShortcutFilter) ([]Shortcut, error) {
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	orderBy := shortcutOrderBy(filter.SortBy)

	query := strings.TrimSpace(filter.Query)
	category := strings.TrimSpace(filter.Category)
	args := []any{}
	where := []string{"deleted_at IS NULL"}
	if category != "" && category != "全部" {
		where = append(where, "category = ?")
		args = append(args, category)
	}
	if query != "" {
		// 用户输入里的 % _ 是 LIKE 通配符，必须转义，否则搜 "100%" 会变成前缀匹配。
		like := "%" + escapeLike(strings.ToLower(query)) + "%"
		where = append(where, `(LOWER(name) LIKE ? ESCAPE '\' OR LOWER(COALESCE(exe_path, '')) LIKE ? ESCAPE '\' OR LOWER(COALESCE(category, '')) LIKE ? ESCAPE '\' OR LOWER(COALESCE(aliases, '')) LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like)
	}

	sqlText := shortcutSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY " + orderBy
	shortcuts, err := a.queryShortcuts(sqlText, args...)
	if err != nil {
		return nil, err
	}
	// LIKE 只认名称 / 路径 / 分类 / 别名本身的字面；再按拼音、首字母、去空格的连写补一轮，排在直接匹配的后面。
	if folded := foldSearchQuery(query); folded != "" {
		extra, err := a.fuzzyShortcuts(folded, category, orderBy, shortcuts)
		if err != nil {
			return nil, err
		}
		shortcuts = append(shortcuts, extra...)
	}
	return shortcuts, nil
}

// shortcutOrderBy 按用户选择的排序方式生成 ORDER BY；置顶项永远排在最前。
func shortcutOrderBy(sortBy string) string {
	orderBy := "LOWER(name) ASC"
	switch sortBy {
	case "count":
		orderBy = "run_count DESC, LOWER(name) ASC"
	case "added":
		orderBy = "added_at DESC"
	case "custom":
		orderBy = "sort_order ASC, LOWER(name) ASC"
	}
	return "COALESCE(is_pinned, 0) DESC, " + orderBy
}

// fuzzyShortcuts 找出 LIKE 匹配不到、但按拼音 / 首字母 / 连写能命中的结果，
// 按命中程度从准到模糊排列（同级保持原排序），direct 是已经直接命中的结果。
func (a *App) fuzzyShortcuts(folded, category, orderBy string, direct []Shortcut) ([]Shortcut, error) {
	seen := make(map[int64]bool, len(direct))
	for _, s := range direct {
		seen[s.ID] = true
	}
	where := "deleted_at IS NULL"
	args := []any{}
	if category != "" && category != "全部" {
		where += " AND category = ?"
		args = append(args, category)
	}
	candidates, err := a.queryShortcuts(shortcutSelect+" WHERE "+where+" ORDER BY "+orderBy, args...)
	if err != nil {
		return nil, err
	}
	ranked := []rankedShortcut{}
	for _, s := range candidates {
		if seen[s.ID] {
			continue
		}
		if rank := shortcutMatchRank(s, folded); rank > 0 {
			ranked = append(ranked, rankedShortcut{rank: rank, shortcut: s})
		}
	}
	sortRanked(ranked)
	result := make([]Shortcut, 0, len(ranked))
	for _, item := range ranked {
		result = append(result, item.shortcut)
	}
	return result, nil
}

func (a *App) queryShortcuts(sqlText string, args ...any) ([]Shortcut, error) {
	rows, err := a.db.Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shortcuts := []Shortcut{}
	for rows.Next() {
		var s Shortcut
		if err := rows.Scan(&s.ID, &s.Name, &s.ExePath, &s.LnkPath, &s.Args, &s.SourceType, &s.Category, &s.RunCount, &s.Pinned, &s.AddedAt, &s.LastRunAt, &s.Hotkey, &s.Aliases); err != nil {
			return nil, err
		}
		shortcuts = append(shortcuts, s)
	}
	return shortcuts, rows.Err()
}

func (a *App) GetCategories(includeAll bool) ([]string, error) {
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	rows, err := a.db.Query(`SELECT name FROM categories ORDER BY sort_order ASC, name COLLATE NOCASE ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seen := map[string]bool{}
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		name = cleanCategory(name)
		if !seen[name] {
			names = append(names, name)
			seen[name] = true
		}
	}
	if !seen[defaultCategory] {
		names = append([]string{defaultCategory}, names...)
	}
	if includeAll {
		return append([]string{"全部"}, names...), nil
	}
	return names, nil
}

// GetCategoryCounts 返回各分类的快捷方式数量，供启动页分类徽标展示。
func (a *App) GetCategoryCounts() (map[string]int64, error) {
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	rows, err := a.db.Query(`SELECT COALESCE(NULLIF(TRIM(category), ''), '默认') AS cat, COUNT(*)
		FROM shortcuts WHERE deleted_at IS NULL
		GROUP BY COALESCE(NULLIF(TRIM(category), ''), '默认')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int64{}
	for rows.Next() {
		var name string
		var count int64
		if err := rows.Scan(&name, &count); err != nil {
			return nil, err
		}
		counts[cleanCategory(name)] = count
	}
	return counts, rows.Err()
}

// reservedCategoryName 是虚拟筛选标签；真实分类不允许占用这个名字，
// 否则启动页会出现两个"全部"芯片，且该分类永远筛不出来。
const reservedCategoryName = "全部"

// ensureCategoryName 拒绝保留名；其余交给 cleanCategory 规范化。
func ensureCategoryName(name string) (string, error) {
	clean := cleanCategory(name)
	if clean == reservedCategoryName {
		return "", errors.New(`分类名不能叫"全部"`)
	}
	return clean, nil
}

func (a *App) CreateCategory(name string) (string, error) {
	if err := a.ensureDB(); err != nil {
		return "", err
	}
	clean, err := ensureCategoryName(name)
	if err != nil {
		return "", err
	}
	// 新分类排在末尾，不打乱既有顺序。
	_, err = a.db.Exec(`INSERT OR IGNORE INTO categories (name, sort_order)
		VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, clean)
	return clean, err
}

// MoveCategory 调整分类在启动页筛选条里的顺序；direction -1 上移，1 下移。
func (a *App) MoveCategory(name string, direction int) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	name = cleanCategory(name)
	if direction != -1 && direction != 1 {
		return errors.New("direction 只能是 -1 或 1")
	}
	rows, err := a.db.Query(`SELECT name FROM categories ORDER BY sort_order ASC, name COLLATE NOCASE ASC`)
	if err != nil {
		return err
	}
	order := []string{}
	for rows.Next() {
		var current string
		if err := rows.Scan(&current); err != nil {
			rows.Close()
			return err
		}
		order = append(order, current)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	index := -1
	for i, current := range order {
		if current == name {
			index = i
			break
		}
	}
	if index < 0 {
		return sql.ErrNoRows
	}
	next := index + direction
	if next < 0 || next >= len(order) {
		return nil // 已在边界，无需移动，也不算错误。
	}
	order[index], order[next] = order[next], order[index]

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, current := range order {
		if _, err := tx.Exec(`UPDATE categories SET sort_order = ? WHERE name = ?`, i, current); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *App) RenameCategory(oldName, newName string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	oldName = cleanCategory(oldName)
	newName, err := ensureCategoryName(newName)
	if err != nil {
		return err
	}
	if oldName == "" {
		return errors.New("分类名称不能为空")
	}
	if oldName == defaultCategory {
		return errors.New("默认分类不能重命名")
	}
	if oldName == newName {
		return nil
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM categories WHERE name = ?`, newName).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		// 目标分类名不存在：就地改名以保留原 sort_order。
		if _, err := tx.Exec(`UPDATE categories SET name = ? WHERE name = ?`, newName, oldName); err != nil {
			return err
		}
	} else {
		// 目标分类已存在：合并快捷方式后删除旧分类。
		if _, err := tx.Exec(`DELETE FROM categories WHERE name = ?`, oldName); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE shortcuts SET category = ? WHERE category = ?`, newName, oldName); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *App) DeleteCategory(name string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	name = cleanCategory(name)
	if name == "" {
		return errors.New("分类名称不能为空")
	}
	if name == defaultCategory {
		return errors.New("默认分类不能删除")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE shortcuts SET category = ? WHERE category = ?`, defaultCategory, name); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM categories WHERE name = ?`, name); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *App) UpdateShortcutCategory(id int64, category string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	category, err := ensureCategoryName(category)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
		return err
	}
	_, err = a.db.Exec(`UPDATE shortcuts SET category = ? WHERE id = ?`, category, id)
	return err
}

func (a *App) UpdateShortcutName(id int64, name string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("快捷方式名称不能为空")
	}
	if len([]rune(name)) > 120 {
		return errors.New("快捷方式名称不能超过 120 个字符")
	}
	result, err := a.db.Exec(`UPDATE shortcuts SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteShortcut 软删除：只打删除标记，列表立刻消失，但短期内可撤销。
// 它的热键随即注销——按了不该再启动一个已经移走的条目；热键本身留在行里，撤销时自动装回。
func (a *App) DeleteShortcut(id int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	result, err := a.db.Exec(`UPDATE shortcuts SET deleted_at = CURRENT_TIMESTAMP WHERE id = ? AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		return sql.ErrNoRows
	}
	a.syncHotkeys()
	return nil
}

// UndoDeleteShortcut 撤销软删除，恢复显示；行上带着的热键也一并装回。
func (a *App) UndoDeleteShortcut(id int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	result, err := a.db.Exec(`UPDATE shortcuts SET deleted_at = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		return sql.ErrNoRows
	}
	a.syncHotkeys()
	return nil
}

// TargetExists 判断某个目标是否已经在库中。前端在扫描结果里切换候选主程序后，
// 用它重新判定该项应该显示「新增」还是「已存在」。
func (a *App) TargetExists(target string) (bool, error) {
	if err := a.ensureDB(); err != nil {
		return false, err
	}
	key := normalizeTarget(target)
	if key == "" {
		return false, nil
	}
	existing, err := a.existingTargets()
	if err != nil {
		return false, err
	}
	return existing[key], nil
}

// SetShortcutPinned 把快捷方式固定到列表最前，或取消固定。
func (a *App) SetShortcutPinned(id int64, pinned bool) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	result, err := a.db.Exec(`UPDATE shortcuts SET is_pinned = ? WHERE id = ?`, pinned, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (a *App) AutoClassify() (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	shortcuts, err := a.ListShortcuts(ShortcutFilter{SortBy: "added"})
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, s := range withoutSystemCommands(shortcuts) {
		next := SuggestCategory(s.Name, s.ExePath, s.SourceType)
		if next != "" && next != s.Category {
			if err := a.UpdateShortcutCategory(s.ID, next); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// appListFileTarget 应用列表（shell:AppsFolder）条目的 ID 若是真实文件且文件还在，
// 返回可直接启动的文件路径。ID 可能写成"已知文件夹 GUID + 相对路径"或带环境变量，这里一并展开。
func appListFileTarget(target string) (string, bool) {
	target = strings.TrimSpace(target)
	if real := expandKnownFolderPrefix(target); real != target {
		target = real
	}
	if !looksLikeFilesystemPath(target) {
		return "", false
	}
	if expanded, err := expandTargetPath(target); err == nil && expanded != "" {
		target = expanded
	}
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		return "", false
	}
	return target, true
}

func (a *App) LaunchShortcut(id int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	s, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	// 系统命令（关机、锁屏、任务管理器……）不指向文件，按定义直接执行。
	if s.SourceType == "system" {
		if err := executeSystemCommand(s.ExePath); err != nil {
			return err
		}
		a.markLaunched(id)
		return nil
	}
	if args := appListLaunchArgs(s.ExePath, s.Args); runtime.GOOS == "windows" && s.SourceType == "uwp" && args != "" {
		if err := launchAppListEntry(s.ExePath, args); err != nil {
			return err
		}
		a.markLaunched(id)
		return nil
	}
	target := strings.TrimSpace(s.ExePath)
	if target == "" {
		target = strings.TrimSpace(s.LnkPath)
	}
	if target == "" {
		return errors.New("快捷方式路径为空")
	}
	// 关键字搜索（网址带 {q} 的网页快捷方式）直接打开时把占位符去掉：点磁贴 = 打开这个网站的搜索页，
	// 「关键字 + 内容」才是带着内容去搜。
	if s.SourceType == "url" {
		target = fillSearchTemplate(target, "")
	}
	// 开了「已运行则切到窗口」：这个程序已经开着窗口就把它叫到前台，不再开第二个。
	if a.focusRunning() && focusExistingWindow(s) {
		a.markLaunched(id)
		return nil
	}
	if err := launchTarget(target, shellArgs(target, s.Args)); err != nil {
		return err
	}
	a.markLaunched(id)
	return nil
}

// markLaunched 记录一次启动：累计次数并写入时间戳，供首页「最近使用」分区排序。
// 启动失败不该阻断流程，所以错误直接丢弃。
func (a *App) markLaunched(id int64) {
	if a.db == nil {
		return
	}
	_, _ = a.db.Exec(`UPDATE shortcuts
		SET run_count = COALESCE(run_count, 0) + 1, last_run_at = ?
		WHERE id = ?`, time.Now().Format("2006-01-02 15:04:05"), id)
}

func (a *App) LaunchShortcutAsAdmin(id int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	s, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	if s.SourceType == "system" {
		return errors.New("系统命令不支持管理员启动")
	}
	target := shortcutFileTarget(s)
	if target == "" {
		return errors.New("没有可用于管理员启动的文件目标")
	}
	if s.SourceType == "folder" {
		return errors.New("文件夹不支持管理员启动")
	}
	args := shellArgs(target, s.Args)
	if err := launchElevated(target, args); err != nil {
		return err
	}
	a.markLaunched(id)
	return nil
}

func (a *App) GetShortcutTarget(id int64) (string, error) {
	if err := a.ensureDB(); err != nil {
		return "", err
	}
	s, err := a.getShortcut(id)
	if err != nil {
		return "", err
	}
	if s.SourceType == "url" && strings.TrimSpace(s.ExePath) != "" {
		return strings.TrimSpace(s.ExePath), nil
	}
	if s.SourceType == "system" {
		return "", errors.New("系统命令没有可复制的目标路径")
	}
	if target := shortcutFileTarget(s); target != "" {
		return target, nil
	}
	if s.SourceType == "uwp" {
		if args := appListLaunchArgs(s.ExePath, s.Args); args != "" {
			return args, nil
		}
	}
	return "", errors.New("没有可复制的目标路径")
}

// appListLaunchArgs 返回把应用列表条目交给 explorer.exe 时用的参数。
// 行里存了 shell:AppsFolder\… 就原样用；没存的按条目 ID 现拼，启动不该依赖入库时那一列写没写。
func appListLaunchArgs(exePath, args string) string {
	if args = strings.TrimSpace(args); args != "" {
		return args
	}
	id := strings.TrimSpace(exePath)
	if id == "" {
		return ""
	}
	return `shell:AppsFolder\` + id
}

func shortcutFileTarget(s Shortcut) string {
	candidates := []string{strings.TrimSpace(s.ExePath), strings.TrimSpace(s.LnkPath)}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	for _, candidate := range candidates {
		if filepath.IsAbs(candidate) {
			return candidate
		}
	}
	return ""
}

func (a *App) OpenFileLocation(id int64) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	s, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	if s.SourceType == "url" {
		return errors.New("网页快捷方式没有文件位置")
	}
	if s.SourceType == "system" {
		return errors.New("系统命令没有文件位置")
	}
	target := s.ExePath
	if _, err := os.Stat(target); err != nil && s.LnkPath != "" {
		target = s.LnkPath
	}
	if target == "" {
		return errors.New("没有可打开的位置")
	}
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", "/select,"+target).Start()
	}
	return exec.Command("open", filepath.Dir(target)).Start()
}

func (a *App) getShortcut(id int64) (Shortcut, error) {
	var s Shortcut
	err := a.db.QueryRow(`SELECT id, name, COALESCE(exe_path, ''), COALESCE(lnk_path, ''), COALESCE(args, ''),
		COALESCE(source_type, ''), COALESCE(category, '默认'), COALESCE(run_count, 0),
		COALESCE(is_pinned, 0), COALESCE(added_at, ''), COALESCE(last_run_at, ''), COALESCE(hotkey, ''),
		COALESCE(aliases, '')
		FROM shortcuts WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&s.ID, &s.Name, &s.ExePath, &s.LnkPath, &s.Args, &s.SourceType, &s.Category, &s.RunCount, &s.Pinned, &s.AddedAt, &s.LastRunAt, &s.Hotkey, &s.Aliases)
	return s, err
}

func (a *App) ScanPrograms(options ScanOptions) (results []ScanResult, err error) {
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	limit := options.Limit
	if limit <= 0 || limit > 1000 {
		limit = 300
	}

	existing, err := a.existingTargets()
	if err != nil {
		return nil, err
	}

	// 加载配置驱动扫描：[Rules] 开关 + 四个列表文件。
	rules, lists, err := a.loadScanRules()
	if err != nil {
		// 配置缺失不致命，降级到默认规则。
		rules = defaultScanRules()
		lists = defaultScanLists()
	}

	// 预处理列表为 map/set，便于快速查找。黑名单与忽略目录受 [Rules] 开关控制。
	blocklist, ignoredDirs := effectiveScanSets(rules, lists)
	progRuntimes := toLowerSet(lists["prog_runtimes"])
	badPathKws := lists["bad_path_keywords"]
	dedupe := stringsEqualFold(rules["enable_deduplication"], "true")

	results = []ScanResult{}
	// 扫描期去重：同名项按源优先级保留高优先级（custom>uwp>start_menu）。
	seen := map[string]int{}

	a.scanCancelled.Store(false)
	lastEmit := time.Time{}
	emit := func(phase, current string, done bool) {
		if a.ctx == nil {
			return
		}
		wailsruntime.EventsEmit(a.ctx, scanEventName, ScanProgress{
			Phase:     phase,
			Found:     len(results),
			Current:   current,
			Done:      done,
			Cancelled: a.scanCancelled.Load(),
		})
	}
	// report 节流上报：目录遍历可能每秒触发上千次，限制到 ~8 次/秒。
	report := func(phase, current string) {
		if time.Since(lastEmit) < 120*time.Millisecond {
			return
		}
		lastEmit = time.Now()
		emit(phase, current, false)
	}

	// 结果流式推送：攒一小批再发，避免每个文件一次事件把 WebView 压垮。
	pending := []ScanResult{}
	lastBatch := time.Time{}
	flush := func(force bool) {
		if len(pending) == 0 || a.ctx == nil {
			return
		}
		if !force && time.Since(lastBatch) < 220*time.Millisecond {
			return
		}
		batch := pending
		pending = []ScanResult{}
		lastBatch = time.Now()
		wailsruntime.EventsEmit(a.ctx, scanResultEventName, batch)
	}
	// 无论正常结束、达到上限还是被取消，都要发一次终态，否则前端会一直转圈。
	defer func() { emit("done", "", true) }()
	// defer 是后进先出：这条最后注册，因此会先于终态执行，保证结果先到、进度条后收。
	defer flush(true)

	add := func(result ScanResult) bool {
		if a.scanCancelled.Load() {
			return false
		}
		if len(results) >= limit {
			return false
		}
		key := strings.ToLower(result.Name)
		if dedupe {
			if prio, found := seen[key]; found {
				if sourcePriority(result.SourceType) <= prio {
					return true // 优先级不高于已存在项，丢弃。
				}
				// 优先级更高，移除旧的同类项。
				for i, r := range results {
					if strings.ToLower(r.Name) == key {
						results = append(results[:i], results[i+1:]...)
						break
					}
				}
			}
			seen[key] = sourcePriority(result.SourceType)
		}

		// 计算状态：是否已入库。
		exeKey := normalizeTarget(result.ExePath)
		lnkKey := normalizeTarget(result.LnkPath)
		if (exeKey != "" && existing[exeKey]) || (lnkKey != "" && existing[lnkKey]) {
			result.Status = "已存在"
			result.Selected = stringsEqualFold(rules["default_check_existing"], "true")
		} else {
			result.Status = "新增"
			result.Selected = stringsEqualFold(rules["default_check_new"], "true")
		}
		result.Category = SuggestCategory(result.Name, result.ExePath, result.SourceType)
		// UWP 的 args 由 AppID 推导。
		result.Args = uwpArgs(result)
		results = append(results, result)
		pending = append(pending, result)
		flush(false)
		return true
	}

	// --- 开始菜单源：解析 .lnk 真实目标 ---
	if options.IncludeStartMenu {
		emit("start_menu", "", false)
		if stopped := a.scanStartMenu(blocklist, rules, add, report); stopped {
			sortAndFinalize(results)
			return results, nil
		}
	}

	// --- UWP 源：枚举 shell:AppsFolder ---
	if options.IncludeUWP {
		emit("uwp", "", false)
		if stopped := a.scanUWP(blocklist, add, report); stopped {
			sortAndFinalize(results)
			return results, nil
		}
	}

	// --- 自定义目录源：smart_root 评分 / 平铺 ---
	custom := strings.TrimSpace(options.CustomPath)
	if custom != "" {
		emit("custom", custom, false)
		a.scanCustom(custom, blocklist, ignoredDirs, progRuntimes, badPathKws, rules, add, report)
	}

	sortAndFinalize(results)
	return results, nil
}

// CancelScan 请求中止正在进行的扫描。扫描循环会在下一个目录或文件处退出，
// 已发现的结果仍会返回给前端。
func (a *App) CancelScan() {
	a.scanCancelled.Store(true)
}

func sortAndFinalize(results []ScanResult) {
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Status != results[j].Status {
			return results[i].Status == "新增"
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})
}

// scanStartMenu 枚举开始菜单的 .lnk 并解析真实目标。
// 返回 true 表示因达到 limit 提前终止。
func (a *App) scanStartMenu(blocklist map[string]bool, rules map[string]string, add func(ScanResult) bool, report func(phase, current string)) bool {
	var lnkFiles []string
	for _, root := range expandStartMenuRoots() {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if a.scanCancelled.Load() {
				return filepath.SkipAll
			}
			if d.IsDir() {
				report("start_menu", path)
				return nil
			}
			if strings.EqualFold(filepath.Ext(path), ".lnk") {
				lnkFiles = append(lnkFiles, path)
			}
			return nil
		})
	}
	// 批量解析提升性能（单次 COM 初始化）。
	targets := resolveShortcutsBatch(lnkFiles)
	for i, lnk := range lnkFiles {
		if a.scanCancelled.Load() {
			return true
		}
		report("start_menu", lnk)
		target := targets[i]
		if target == "" {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(lnk), filepath.Ext(lnk))
		// 网页快捷方式（.lnk 指向 http/https）：按 url 类型收进结果，
		// 复用同一套去重与黑名单形态（URL 无文件名可查，跳过黑名单）。
		if looksLikeURL(target) {
			if !add(ScanResult{
				Name:       name,
				ExePath:    target,
				LnkPath:    lnk,
				SourceType: "url",
				RootPath:   filepath.Dir(lnk),
			}) {
				return true
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(target), ".exe") {
			continue
		}
		base := strings.ToLower(filepath.Base(target))
		if blocklist[base] {
			continue
		}
		if !add(ScanResult{
			Name:       name,
			ExePath:    target,
			LnkPath:    lnk,
			SourceType: "start_menu",
			RootPath:   filepath.Dir(lnk),
		}) {
			return true
		}
	}
	return false
}

// scanUWP 枚举 Microsoft Store 应用。
func (a *App) scanUWP(blocklist map[string]bool, add func(ScanResult) bool, report func(phase, current string)) bool {
	apps, err := enumerateUWPApps()
	if err != nil {
		return false
	}
	for _, app := range apps {
		if a.scanCancelled.Load() {
			return true
		}
		report("uwp", app.Name)
		// UWP 的 "exe 名" 约定为 AppID+".exe" 以复用黑名单逻辑。
		if blocklist[strings.ToLower(app.AppID)+".exe"] {
			continue
		}
		if !add(ScanResult{
			Name:       app.Name,
			ExePath:    app.AppID,
			SourceType: "uwp",
			RootPath:   "Microsoft Store",
		}) {
			return true
		}
	}
	return false
}

// scanCustom 扫描自定义目录。smart_root 开启时每目录评分选最优 exe。
func (a *App) scanCustom(customPath string, blocklist, ignoredDirs, progRuntimes map[string]bool, badPathKws []string, rules map[string]string, add func(ScanResult) bool, report func(phase, current string)) {
	exts := parseTargetExtensions(rules["target_extensions"])
	if len(exts) == 0 {
		exts = []string{".exe"}
	}
	smartRoot := stringsEqualFold(rules["enable_smart_root"], "true")
	useSize := stringsEqualFold(rules["enable_size_filter"], "true")
	minBytes := atoiSafe(rules["min_kb"]) * 1024
	maxBytes := atoiSafe(rules["max_mb"]) * 1024 * 1024
	filterProg := stringsEqualFold(rules["enable_prog_filter"], "true")
	filterBadPath := stringsEqualFold(rules["enable_bad_path"], "true")

	// smart_root 模式按目录聚合候选；否则平铺逐个输出。两者共用一次遍历。
	byDir := map[string][]ScanExeInfo{}
	dirOrder := []string{}

	_ = filepath.WalkDir(customPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if a.scanCancelled.Load() {
			return filepath.SkipAll
		}
		name := d.Name()
		nameLower := strings.ToLower(name)

		if d.IsDir() {
			if path == customPath {
				return nil
			}
			report("custom", path)
			// 黑洞目录精确匹配 + 隐藏目录 + 动态垃圾路径。
			if ignoredDirs[nameLower] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			if filterBadPath && isJunkPath(path, badPathKws) {
				return filepath.SkipDir
			}
			return nil
		}

		// 扩展名 / 黑名单精确文件名 / 编程运行时过滤。
		ext := strings.ToLower(filepath.Ext(name))
		if !containsFold(exts, ext) {
			return nil
		}
		if blocklist[nameLower] {
			return nil
		}
		if filterProg && progRuntimes[nameLower] {
			return nil
		}
		info, serr := d.Info()
		if serr != nil {
			return nil
		}
		size := info.Size()
		// maxBytes 为 0（规则里 max_mb 留空）时不设上限，避免干掉所有文件。
		if useSize && (size < int64(minBytes) || (maxBytes > 0 && size > int64(maxBytes))) {
			return nil
		}

		full := path
		if !smartRoot {
			// 平铺模式：直接列出每个 exe；add 返回 false（达上限/取消）时终止遍历，
			// 否则 10 万文件的目录树会在已满后仍然空转走完。
			if !add(ScanResult{
				Name:         strings.TrimSuffix(name, filepath.Ext(name)),
				ExePath:      full,
				SourceType:   "custom",
				RootPath:     filepath.Dir(full),
				AllExes:      []ScanExeInfo{{Path: full, Name: name, Size: size, RelPath: relPath(full, customPath)}},
				SelectedExes: []string{full},
			}) {
				return filepath.SkipAll
			}
			return nil
		}

		// smart_root 模式：按目录收集候选。
		dir := filepath.Dir(path)
		if _, ok := byDir[dir]; !ok {
			dirOrder = append(dirOrder, dir)
		}
		byDir[dir] = append(byDir[dir], ScanExeInfo{
			Path:    full,
			Name:    name,
			Size:    size,
			RelPath: relPath(full, customPath),
		})
		return nil
	})

	// smart_root 后处理：每目录评分选最优；达到上限或取消时停止产出。
	for _, dir := range dirOrder {
		if a.scanCancelled.Load() {
			break
		}
		candidates := byDir[dir]
		if len(candidates) == 0 {
			continue
		}
		folderName := filepath.Base(dir)
		programName := folderName
		if strings.ToLower(folderName) == "bin" {
			programName = filepath.Base(filepath.Dir(dir))
		}
		ranked := smartRankExecutables(programName, candidates, dir)
		selected := ""
		if len(ranked) > 0 {
			selected = ranked[0].Path
		}
		selectedList := []string{}
		if selected != "" {
			selectedList = append(selectedList, selected)
		}
		if !add(ScanResult{
			Name:         programName,
			ExePath:      selected,
			SourceType:   "custom",
			RootPath:     dir,
			AllExes:      ranked,
			SelectedExes: selectedList,
		}) {
			break
		}
	}
}

func (a *App) loadScanRules() (map[string]string, map[string][]string, error) {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return nil, nil, err
	}
	return bundle.Rules, bundle.Lists, nil
}

func defaultScanRules() map[string]string {
	return mergeDefaults(map[string]string{}, defaultRules)
}

func defaultScanLists() map[string][]string {
	out := map[string][]string{}
	for k, v := range defaultLists {
		out[k] = v
	}
	return out
}

// effectiveScanSets 把 [Rules] 里的开关落到实际生效的集合上。
// 关闭黑名单/忽略目录时返回空集合，扫描逻辑无需再判断开关，
// 避免出现「界面上关了、实际还在过滤」的假开关。
func effectiveScanSets(rules map[string]string, lists map[string][]string) (map[string]bool, map[string]bool) {
	blocklist := map[string]bool{}
	if stringsEqualFold(rules["enable_blacklist"], "true") {
		blocklist = toLowerSet(lists["blocklist"])
	}
	ignoredDirs := map[string]bool{}
	if stringsEqualFold(rules["enable_ignored_dirs"], "true") {
		ignoredDirs = toLowerSet(lists["ignored_dirs"])
	}
	return blocklist, ignoredDirs
}

func sourcePriority(t string) int {
	switch t {
	case "custom":
		return 3
	case "uwp":
		return 2
	case "start_menu":
		return 1
	}
	return 0
}

func parseTargetExtensions(value string) []string {
	parts := strings.Split(value, ",")
	exts := []string{}
	for _, p := range parts {
		e := strings.TrimSpace(strings.ToLower(p))
		if e != "" {
			exts = append(exts, e)
		}
	}
	return exts
}

func containsFold(list []string, target string) bool {
	for _, v := range list {
		if strings.EqualFold(v, target) {
			return true
		}
	}
	return false
}

func toLowerSet(items []string) map[string]bool {
	set := map[string]bool{}
	for _, item := range items {
		key := strings.TrimSpace(strings.ToLower(item))
		if key != "" {
			set[key] = true
		}
	}
	return set
}

func stringsEqualFold(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func atoiSafe(s string) int {
	s = strings.TrimSpace(s)
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func relPath(full, base string) string {
	rel, err := filepath.Rel(base, full)
	if err != nil {
		return full
	}
	return rel
}

// uwpArgs 为 UWP 类型的结果生成 shell:AppsFolder 启动参数。
func uwpArgs(r ScanResult) string {
	if r.SourceType == "uwp" && r.ExePath != "" && !looksLikeFilesystemPath(r.ExePath) {
		return "shell:AppsFolder\\" + r.ExePath
	}
	return ""
}

func (a *App) AddScanResults(results []ScanResult) (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	count := 0
	for _, r := range results {
		if !r.Selected {
			continue
		}
		exePath := strings.TrimSpace(r.ExePath)
		lnkPath := strings.TrimSpace(r.LnkPath)
		if exePath == "" && lnkPath == "" {
			continue
		}
		name := strings.TrimSpace(r.Name)
		if name == "" {
			base := exePath
			if base == "" {
				base = lnkPath
			}
			name = strings.TrimSuffix(filepath.Base(base), filepath.Ext(base))
		}
		category := cleanCategory(r.Category)
		if category == "" {
			category = SuggestCategory(name, exePath, r.SourceType)
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
			return count, err
		}
		var id int64
		var err error
		if exePath != "" {
			err = tx.QueryRow(`SELECT id FROM shortcuts WHERE LOWER(exe_path) = LOWER(?) AND deleted_at IS NULL`, exePath).Scan(&id)
		} else {
			err = tx.QueryRow(`SELECT id FROM shortcuts WHERE LOWER(lnk_path) = LOWER(?) AND deleted_at IS NULL`, lnkPath).Scan(&id)
		}
		if err == sql.ErrNoRows {
			_, err = tx.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, args, category, added_at, sort_order)
				VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts))`,
				name, exePath, lnkPath, r.SourceType, r.Args, category, time.Now().Format(time.RFC3339))
		} else if err == nil {
			_, err = tx.Exec(`UPDATE shortcuts SET name = ?, lnk_path = ?, source_type = ?, args = ?, category = ? WHERE id = ?`,
				name, lnkPath, r.SourceType, r.Args, category, id)
		}
		if err != nil {
			return count, err
		}
		count++
	}
	return count, tx.Commit()
}

func (a *App) existingTargets() (map[string]bool, error) {
	rows, err := a.db.Query(`SELECT COALESCE(exe_path, ''), COALESCE(lnk_path, '') FROM shortcuts WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	existing := map[string]bool{}
	for rows.Next() {
		var exe, lnk string
		if err := rows.Scan(&exe, &lnk); err != nil {
			return nil, err
		}
		if key := normalizeTarget(exe); key != "" {
			existing[key] = true
		}
		if key := normalizeTarget(lnk); key != "" {
			existing[key] = true
		}
	}
	return existing, rows.Err()
}

func cleanCategory(name string) string {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return defaultCategory
	}
	return clean
}

func normalizeTarget(value string) string {
	clean := strings.TrimSpace(value)
	if clean == "" {
		return ""
	}
	if looksLikeURL(clean) {
		return strings.ToLower(clean)
	}
	return strings.ToLower(filepath.Clean(clean))
}

// escapeLike 转义 LIKE 通配符，配合 ESCAPE '\' 使用。
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// looksLikeFilesystemPath 报告这个目标像不像本机磁盘上的路径：Windows 上是盘符路径（C:\…、D:/…）和网络共享（\\…）；
// 其它平台上是以 / 开头的绝对路径。网址、协议地址、应用列表的应用标识都不像。
func looksLikeFilesystemPath(value string) bool {
	value = strings.TrimSpace(value)
	if strings.Contains(value, ":\\") || strings.Contains(value, ":/") || strings.HasPrefix(value, "\\\\") {
		return true
	}
	// Windows 上以 / 开头的是网址路径或者 shell:AppsFolder/… 这种写法，不算；别的平台上它就是路径。
	return runtime.GOOS != "windows" && strings.HasPrefix(value, "/")
}

// isShellVirtualPath 判断 shell:AppsFolder\... 这类由资源管理器解析的虚拟路径。
func isShellVirtualPath(target string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(target)), "shell:")
}

// shellArgs 清理不应透传给启动器的参数：.lnk / 网址 / shell 虚拟路径自带启动信息，
// 再附加参数会导致解析失败。
func shellArgs(target, args string) string {
	args = strings.TrimSpace(args)
	if looksLikeURL(target) || isShellVirtualPath(target) || strings.EqualFold(filepath.Ext(target), ".lnk") {
		return ""
	}
	if isShellVirtualPath(args) {
		return ""
	}
	return args
}
