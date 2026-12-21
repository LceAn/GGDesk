package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// createCategoriesFixture 在夹具库上补一张 categories 表。
func createCategoriesFixture(t *testing.T, app *App, names ...string) {
	t.Helper()
	if _, err := app.db.Exec(`CREATE TABLE IF NOT EXISTS categories (
		id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		if _, err := app.db.Exec(`INSERT INTO categories (name, sort_order) VALUES (?, ?)`, name, (i+1)*10); err != nil {
			t.Fatal(err)
		}
	}
}

func categorySortOrders(t *testing.T, app *App) map[string]int {
	t.Helper()
	rows, err := app.db.Query(`SELECT name, sort_order FROM categories`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := map[string]int{}
	for rows.Next() {
		var name string
		var order int
		if err := rows.Scan(&name, &order); err != nil {
			t.Fatal(err)
		}
		result[name] = order
	}
	return result
}

// 分类改名后，它在筛选条里的位置不该变；改成已存在的名字则合并。
func TestRenameCategoryKeepsOrderAndMergesIntoExisting(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认", "开发", "办公")
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 1)
	if _, err := app.db.Exec(`UPDATE shortcuts SET category = '开发' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}

	if err := app.RenameCategory("开发", "工具箱"); err != nil {
		t.Fatal(err)
	}
	orders := categorySortOrders(t, app)
	if orders["工具箱"] != 20 {
		t.Fatalf("renamed category should keep its sort order, got %+v", orders)
	}
	row, err := app.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if row.Category != "工具箱" {
		t.Fatalf("shortcut category = %q, want 工具箱", row.Category)
	}

	// 改成已存在的分类：旧分类消失，条目并入目标分类。
	if err := app.RenameCategory("工具箱", "办公"); err != nil {
		t.Fatal(err)
	}
	orders = categorySortOrders(t, app)
	if _, exists := orders["工具箱"]; exists {
		t.Fatalf("old category should be removed after merge, got %+v", orders)
	}
	if orders["办公"] != 30 {
		t.Fatalf("merge target should keep its own order, got %+v", orders)
	}
	row, _ = app.getShortcut(1)
	if row.Category != "办公" {
		t.Fatalf("shortcut category after merge = %q, want 办公", row.Category)
	}
}

func TestBatchMoveDeleteAndUndo(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认")
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 1)
	insertShortcut(t, app, 2, "Beta", `C:\beta.exe`, "custom", 2)
	insertShortcut(t, app, 3, "Gamma", `C:\gamma.exe`, "custom", 3)

	moved, err := app.BatchMoveShortcuts([]int64{1, 2, 2, 999}, "开发")
	if err != nil {
		t.Fatal(err)
	}
	// 同一条目重复出现只算一次，不存在的 id 不计数。
	if moved != 2 {
		t.Fatalf("moved = %d, want 2", moved)
	}
	// 新分类排在末尾（MAX + 1），不打乱既有顺序。
	if order := categorySortOrders(t, app)["开发"]; order != 11 {
		t.Fatalf("new category should be appended after existing ones, sort_order = %d, want 11", order)
	}
	// 再移一次到同一分类：没有实际改动。
	if moved, err = app.BatchMoveShortcuts([]int64{1}, "开发"); err != nil || moved != 0 {
		t.Fatalf("moving to the same category should report 0, got %d, %v", moved, err)
	}

	removed, err := app.BatchDeleteShortcuts([]int64{1, 3})
	if err != nil {
		t.Fatalf("BatchDeleteShortcuts: %v", err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}
	if names := shortcutNames(t, app, "name"); len(names) != 1 || names[0] != "Beta" {
		t.Fatalf("after batch delete got %v, want [Beta]", names)
	}

	restored, err := app.UndoDeleteShortcuts([]int64{1, 3, 2})
	if err != nil {
		t.Fatalf("UndoDeleteShortcuts: %v", err)
	}
	// 未被删除的条目不计入恢复数。
	if restored != 2 {
		t.Fatalf("restored = %d, want 2", restored)
	}
	if names := shortcutNames(t, app, "name"); len(names) != 3 {
		t.Fatalf("after undo got %v, want all rows", names)
	}
}

func TestPurgeSoftDeletedRemovesOnlyExpiredRows(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Fresh", `C:\fresh.exe`, "custom", 1)
	insertShortcut(t, app, 2, "Stale", `C:\stale.exe`, "custom", 2)
	insertShortcut(t, app, 3, "Alive", `C:\alive.exe`, "custom", 3)
	expired := time.Now().Add(-45 * 24 * time.Hour).UTC().Format("2006-01-02 15:04:05")
	if _, err := app.db.Exec(`UPDATE shortcuts SET deleted_at = ? WHERE id = 2`, expired); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteShortcut(1); err != nil {
		t.Fatal(err)
	}

	if removed := app.purgeSoftDeleted(30 * 24 * time.Hour); removed != 1 {
		t.Fatalf("purged = %d, want 1", removed)
	}
	var remaining int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM shortcuts`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 2 {
		t.Fatalf("remaining rows = %d, want 2 (recent soft delete + live row)", remaining)
	}
}

func TestValidateTargetKinds(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(file, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "app.lnk")
	if err := os.WriteFile(link, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		target, kind string
	}{
		{"https://example.com/app", "url"},
		{dir, "folder"},
		{link, "lnk"},
		{file, "file"},
	}
	for _, tc := range cases {
		kind, err := targetKind(tc.target)
		if err != nil {
			t.Fatalf("targetKind(%q): %v", tc.target, err)
		}
		if kind != tc.kind {
			t.Fatalf("targetKind(%q) = %q, want %q", tc.target, kind, tc.kind)
		}
	}
	if _, err := targetKind(filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("missing target should be rejected")
	}
}

// 手动添加：文件夹与网址都是合法目标，落库后各归各的类型。
func TestAddManualShortcutAcceptsFolderAndURL(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认")
	dir := t.TempDir()

	folder, err := app.AddManualShortcut("项目目录", dir, "")
	if err != nil {
		t.Fatalf("folder shortcut: %v", err)
	}
	if folder.SourceType != "folder" || folder.ExePath != dir {
		t.Fatalf("folder shortcut stored as %+v", folder)
	}
	site, err := app.AddManualShortcut("", "https://example.com/app", "")
	if err != nil {
		t.Fatalf("url shortcut: %v", err)
	}
	if site.SourceType != "url" || site.Name != "https://example.com/app" {
		t.Fatalf("url shortcut stored as %+v", site)
	}
	if _, err := app.AddManualShortcut("重复", dir, ""); err == nil {
		t.Fatal("adding the same folder twice should be rejected")
	}
	// 文件夹条目不是失效条目。
	report, err := app.GetBrokenShortcuts()
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 0 {
		t.Fatalf("folder target reported as broken: %+v", report.Items)
	}
}

// 把目标改成文件夹：类型与路径同步更新，参数被清空。
func TestUpdateShortcutTargetToFolder(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认")
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 1)
	dir := t.TempDir()

	if err := app.UpdateShortcutTarget(1, dir, "--keep-me"); err != nil {
		t.Fatal(err)
	}
	row, err := app.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if row.SourceType != "folder" || row.ExePath != dir || row.Args != "" {
		t.Fatalf("after retarget got %+v", row)
	}
	if err := app.UpdateShortcutTarget(1, filepath.Join(dir, "missing.exe"), ""); err == nil {
		t.Fatal("retargeting to a missing file should be rejected")
	}
}

func TestShellArgsOnlyAppliesToPrograms(t *testing.T) {
	cases := []struct {
		target, args, want string
	}{
		{`C:\Apps\tool.exe`, "  --verbose  ", "--verbose"},
		{`C:\Apps\tool.lnk`, "--verbose", ""},
		{"https://example.com", "--verbose", ""},
		{`shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`, "", ""},
		{`C:\Apps\tool.exe`, `shell:AppsFolder\X!App`, ""},
	}
	for _, tc := range cases {
		if got := shellArgs(tc.target, tc.args); got != tc.want {
			t.Fatalf("shellArgs(%q, %q) = %q, want %q", tc.target, tc.args, got, tc.want)
		}
	}
}

func TestNormalizeTargetHandlesURLAndEmpty(t *testing.T) {
	if got, want := normalizeTarget("HTTPS://Example.com/a?x=1/../b"), "https://example.com/a?x=1/../b"; got != want {
		t.Fatalf("normalizeTarget(url) = %q, want %q", got, want)
	}
	if got := normalizeTarget("   "); got != "" {
		t.Fatalf("normalizeTarget(blank) = %q, want empty", got)
	}
}

// 列出分类时数量、名称都要稳定；扫描入库时空目标不该误伤其它条目。
func TestAddScanResultsSkipsEmptyTargets(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认")
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 1)

	count, err := app.AddScanResults([]ScanResult{
		{Name: "空目标", Selected: true},
		{Name: "Beta", ExePath: `C:\beta.exe`, Selected: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("added = %d, want 1 (empty target skipped)", count)
	}
	var name string
	if err := app.db.QueryRow(`SELECT name FROM shortcuts WHERE id = 1`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Alpha" {
		t.Fatalf("empty-target result overwrote an existing row: name = %q", name)
	}
}

func TestUpsertShortcutRejectsEmptyTarget(t *testing.T) {
	app := newShortcutFixture(t)
	if err := app.upsertShortcut(ScanResult{Name: "空", Category: "默认"}); err == nil {
		t.Fatal("upsert with no target should fail")
	}
}

// 备份列表按真实修改时间倒序，而不是按「分钟级」的显示字符串排序。
func TestListBackupsOrdersByRealModificationTime(t *testing.T) {
	dir := t.TempDir()
	original := backupsDirOverride
	backupsDirOverride = dir
	defer func() { backupsDirOverride = original }()

	newer := filepath.Join(dir, "user_data_1.db")
	older := filepath.Join(dir, "user_data_2.db")
	for _, path := range []string{newer, older} {
		if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now().Truncate(time.Minute)
	if err := os.Chtimes(older, base, base); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, base.Add(30*time.Second), base.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}

	files, err := (&App{}).ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Path != newer {
		t.Fatalf("backups = %+v, want newer file first", files)
	}
}
