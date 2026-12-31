package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// newShortcutFixture 建一个只含 shortcuts 表的内存外临时库，
// 供维护类操作（软删除、排序、失效检测）做真实读写。
func newShortcutFixture(t testing.TB) *App {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE shortcuts (
		id INTEGER PRIMARY KEY,
		name TEXT,
		exe_path TEXT,
		lnk_path TEXT,
		args TEXT,
		source_type TEXT,
		category TEXT,
		run_count INTEGER,
		is_pinned BOOLEAN,
		added_at TEXT,
		deleted_at TEXT,
		sort_order INTEGER,
		last_run_at TEXT,
		hotkey TEXT,
		aliases TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	return &App{db: db}
}

func insertShortcut(t *testing.T, app *App, id int64, name, target, source string, sortOrder int) {
	t.Helper()
	if _, err := app.db.Exec(`INSERT INTO shortcuts
		(id, name, exe_path, lnk_path, args, source_type, category, run_count, is_pinned, added_at, sort_order)
		VALUES (?, ?, ?, '', '', ?, '默认', 0, 0, '', ?)`,
		id, name, target, source, sortOrder); err != nil {
		t.Fatal(err)
	}
}

func shortcutNames(t *testing.T, app *App, sortBy string) []string {
	t.Helper()
	rows, err := app.ListShortcuts(ShortcutFilter{SortBy: sortBy})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.Name)
	}
	return names
}

func TestDeleteShortcutIsSoftAndUndoable(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 1)
	insertShortcut(t, app, 2, "Beta", `C:\beta.exe`, "custom", 2)

	if err := app.DeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	if names := shortcutNames(t, app, "name"); len(names) != 1 || names[0] != "Beta" {
		t.Fatalf("after delete got %v, want [Beta]", names)
	}

	if err := app.UndoDeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	if names := shortcutNames(t, app, "name"); len(names) != 2 {
		t.Fatalf("after undo got %v, want both rows", names)
	}
}

func TestGetBrokenShortcutsReportsMissingTargets(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "present.exe")
	if err := os.WriteFile(present, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "gone.exe")

	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Present", present, "custom", 1)
	insertShortcut(t, app, 2, "Gone", missing, "custom", 2)
	// UWP 条目指向 AppsFolder，不能当文件校验，必须被跳过。
	insertShortcut(t, app, 3, "Store", "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", "uwp", 3)

	report, err := app.GetBrokenShortcuts()
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 1 {
		t.Fatalf("total = %d, want 1 (%+v)", report.Total, report.Items)
	}
	if report.Items[0].Name != "Gone" {
		t.Fatalf("broken item = %q, want Gone", report.Items[0].Name)
	}
}

func TestReorderShortcutsPersistsCustomOrder(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Alpha", `C:\alpha.exe`, "custom", 10)
	insertShortcut(t, app, 2, "Beta", `C:\beta.exe`, "custom", 20)
	insertShortcut(t, app, 3, "Gamma", `C:\gamma.exe`, "custom", 30)

	if got := shortcutNames(t, app, "custom"); len(got) != 3 || got[0] != "Alpha" {
		t.Fatalf("initial order = %v", got)
	}

	// 把最后一项拖到第一项之前。
	if err := app.ReorderShortcuts(3, 1); err != nil {
		t.Fatal(err)
	}
	got := shortcutNames(t, app, "custom")
	want := []string{"Gamma", "Alpha", "Beta"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("after reorder = %v, want %v", got, want)
		}
	}

	if err := app.ReorderShortcuts(1, 1); err != nil {
		t.Fatalf("dropping an item on itself should be a no-op, got %v", err)
	}
	if err := app.ReorderShortcuts(99, 1); err == nil {
		t.Fatal("reordering an unknown id should fail")
	}
}

func TestMarkLaunchedStampsTimestamp(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Alpha", `C://alpha.exe`, "custom", 1)

	app.markLaunched(1)
	app.markLaunched(1)

	row, err := app.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if row.RunCount != 2 {
		t.Fatalf("run count = %d, want 2", row.RunCount)
	}
	if row.LastRunAt == "" {
		t.Fatal("last_run_at should be stamped after launching")
	}
}

func TestMoveCategorySwapsAndRespectsBoundaries(t *testing.T) {
	app := newShortcutFixture(t)
	if _, err := app.db.Exec(`CREATE TABLE categories (
		id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"默认", "开发", "办公"} {
		if _, err := app.db.Exec(`INSERT INTO categories (name, sort_order) VALUES (?, ?)`, name, len(name)); err != nil {
			t.Fatal(err)
		}
	}

	// 首位上移 / 末位下移是无害 no-op。
	if err := app.MoveCategory("默认", -1); err != nil {
		t.Fatal(err)
	}
	if err := app.MoveCategory("办公", 1); err != nil {
		t.Fatal(err)
	}
	if err := app.MoveCategory("开发", 1); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	rows, err := app.db.Query(`SELECT name FROM categories ORDER BY sort_order ASC, name ASC`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	want := []string{"默认", "办公", "开发"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("after move = %v, want %v", names, want)
		}
	}
	if err := app.MoveCategory("不存在", 1); err == nil {
		t.Fatal("moving unknown category should fail")
	}
}

func TestCleanBackupFilesKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	files := []BackupFile{}
	for i := 0; i < 5; i++ {
		path := filepath.Join(dir, fmt.Sprintf("backup_%d.db", i))
		if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
		files = append(files, BackupFile{Path: path})
	}
	// 列表按时间倒序传入：前 2 份保留，后 3 份删除。
	removed, err := cleanBackupFiles(files, 2)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 3 {
		t.Fatalf("removed = %d, want 3", removed)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*.db"))
	if len(left) != 2 {
		t.Fatalf("left = %d, want 2", len(left))
	}
}

func TestParseImportPayloadRejectsGarbage(t *testing.T) {
	if _, err := parseImportPayload([]byte(`{not json`)); err == nil {
		t.Fatal("malformed JSON should be rejected")
	}
	if _, err := parseImportPayload([]byte(`{"shortcuts":[],"categories":[]}`)); err == nil {
		t.Fatal("empty payload should be rejected")
	}
	payload, err := parseImportPayload([]byte(`{"shortcuts":[{"name":"A","exePath":"C:/a.exe"}]}`))
	if err != nil || len(payload.Shortcuts) != 1 {
		t.Fatalf("valid payload rejected: %v", err)
	}
}

func TestSourcePriorityAndExtensions(t *testing.T) {
	if sourcePriority("custom") <= sourcePriority("uwp") || sourcePriority("uwp") <= sourcePriority("start_menu") {
		t.Fatal("priority must be custom > uwp > start_menu")
	}
	if got := parseTargetExtensions(" .EXE , .lnk ,,"); len(got) != 2 || got[0] != ".exe" || got[1] != ".lnk" {
		t.Fatalf("parseTargetExtensions = %v", got)
	}
}

func TestSuggestCategoryScoring(t *testing.T) {
	if got := SuggestCategory("Visual Studio Code", "", "custom"); got != "开发" {
		t.Fatalf("vscode → %q, want 开发", got)
	}
	if got := SuggestCategory("WeChat", "", "start_menu"); got != "通讯" {
		t.Fatalf("wechat → %q, want 通讯", got)
	}
	if got := SuggestCategory("Unknown Thing", "", "custom"); got != defaultCategory {
		t.Fatalf("unknown → %q, want default", got)
	}
}
