package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestParseTargetExtensionsNormalizesValues(t *testing.T) {
	got := parseTargetExtensions(" .EXE, , .lnk ,EXE ")
	want := []string{".exe", ".lnk", "exe"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestSortedUniqueIsCaseInsensitive(t *testing.T) {
	got := sortedUnique([]string{" Beta ", "alpha", "ALPHA", "", "beta"})
	want := []string{"alpha", "Beta"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestNormalizeTargetAndFilesystemDetection(t *testing.T) {
	if got, want := normalizeTarget(`C:\\Apps\\Demo.exe`), filepath.Clean(`c:\\apps\\demo.exe`); got != want {
		t.Fatalf("normalizeTarget() = %q, want %q", got, want)
	}
	if !looksLikeFilesystemPath(`C:\\Apps\\Demo.exe`) {
		t.Fatal("Windows path should be recognized")
	}
	if looksLikeFilesystemPath("shell:AppsFolder\\Vendor.App") {
		t.Fatal("UWP shell target should not be treated as a filesystem path")
	}
}

func TestFindProjectRootWalksParentDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "data"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "user_data.db"), []byte("fixture"), 0644); err != nil {
		t.Fatal(err)
	}
	start := filepath.Join(root, "go-client", "build", "bin")
	got := findProjectRoot(start)
	if got != root {
		t.Fatalf("findProjectRoot() = %q, want %q", got, root)
	}
}

func TestShortcutFileTargetFallsBackToExistingLink(t *testing.T) {
	linkPath := filepath.Join(t.TempDir(), "Demo.lnk")
	if err := os.WriteFile(linkPath, []byte("fixture"), 0644); err != nil {
		t.Fatal(err)
	}

	got := shortcutFileTarget(Shortcut{
		ExePath: "InvalidAppAlias",
		LnkPath: linkPath,
	})
	if got != linkPath {
		t.Fatalf("shortcutFileTarget() = %q, want %q", got, linkPath)
	}
}

func TestUpdateShortcutName(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE shortcuts (id INTEGER PRIMARY KEY, name TEXT NOT NULL); INSERT INTO shortcuts(id, name) VALUES (1, 'Before')`); err != nil {
		t.Fatal(err)
	}

	app := &App{db: db}
	if err := app.UpdateShortcutName(1, "  After  "); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := db.QueryRow(`SELECT name FROM shortcuts WHERE id = 1`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "After" {
		t.Fatalf("updated name = %q, want %q", got, "After")
	}
	if err := app.UpdateShortcutName(1, "   "); err == nil {
		t.Fatal("empty name should be rejected")
	}
}

func TestBackfillCategoriesReleasesReadConnectionBeforeWriting(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE shortcuts (category TEXT, deleted_at TIMESTAMP); CREATE TABLE categories (name TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shortcuts(category) VALUES ('开发'), ('办公'), ('开发')`); err != nil {
		t.Fatal(err)
	}

	app := &App{db: db}
	if err := app.backfillCategories(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("category count = %d, want 2", count)
	}
}

func TestListShortcutsPutsPinnedItemsFirst(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE shortcuts (
		id INTEGER PRIMARY KEY, name TEXT, exe_path TEXT, lnk_path TEXT, args TEXT,
		source_type TEXT, category TEXT, run_count INTEGER, is_pinned BOOLEAN, added_at TEXT,
		deleted_at TIMESTAMP, last_run_at TEXT, hotkey TEXT, aliases TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shortcuts VALUES
		(1, 'Alpha', '', '', '', 'custom', '默认', 0, 0, '', NULL, NULL, NULL, NULL),
		(2, 'Zulu',  '', '', '', 'custom', '默认', 0, 1, '', NULL, NULL, NULL, NULL)`); err != nil {
		t.Fatal(err)
	}

	app := &App{db: db}
	rows, err := app.ListShortcuts(ShortcutFilter{SortBy: "name"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Name != "Zulu" || !rows[0].Pinned {
		t.Fatalf("pinned shortcut should come first, got %+v", rows)
	}
	if rows[1].Name != "Alpha" || rows[1].Pinned {
		t.Fatalf("unpinned shortcut should follow, got %+v", rows[1])
	}
}

func TestSetShortcutPinnedTogglesFlag(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE shortcuts (id INTEGER PRIMARY KEY, name TEXT NOT NULL, is_pinned BOOLEAN DEFAULT 0);
		INSERT INTO shortcuts(id, name) VALUES (1, 'Demo')`); err != nil {
		t.Fatal(err)
	}

	app := &App{db: db}
	if err := app.SetShortcutPinned(1, true); err != nil {
		t.Fatal(err)
	}
	var pinned bool
	if err := db.QueryRow(`SELECT is_pinned FROM shortcuts WHERE id = 1`).Scan(&pinned); err != nil {
		t.Fatal(err)
	}
	if !pinned {
		t.Fatal("expected shortcut to be pinned")
	}
	if err := app.SetShortcutPinned(99, true); err == nil {
		t.Fatal("pinning a missing shortcut should fail")
	}
}

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		"100%":   `100\%`,
		"a_b":    `a\_b`,
		`c:\dir`: `c:\\dir`,
		"plain":  "plain",
	}
	for input, want := range cases {
		if got := escapeLike(input); got != want {
			t.Fatalf("escapeLike(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestListShortcutsEscapesLikeWildcards(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE shortcuts (
		id INTEGER PRIMARY KEY, name TEXT, exe_path TEXT, lnk_path TEXT, args TEXT,
		source_type TEXT, category TEXT, run_count INTEGER, is_pinned BOOLEAN, added_at TEXT,
		deleted_at TIMESTAMP, last_run_at TEXT, hotkey TEXT, aliases TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shortcuts (id, name, exe_path, lnk_path, args, source_type, category, run_count, is_pinned, added_at) VALUES
		(1, '100% Pure', '', '', '', 'custom', '默认', 0, 0, ''),
		(2, '1000 Pure', '', '', '', 'custom', '默认', 0, 0, '')`); err != nil {
		t.Fatal(err)
	}

	app := &App{db: db}
	rows, err := app.ListShortcuts(ShortcutFilter{Query: "100%"})
	if err != nil {
		t.Fatal(err)
	}
	// 未转义时 "100%" 等价前缀匹配，会误中 "1000 Pure"。
	if len(rows) != 1 || rows[0].Name != "100% Pure" {
		t.Fatalf("wildcard should be literal, got %+v", rows)
	}
}

func TestReservedCategoryNameRejected(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	app := &App{db: db}
	if _, err := app.CreateCategory("全部"); err == nil {
		t.Fatal("creating a category named 全部 should be rejected")
	}
	if err := app.RenameCategory("默认", "全部"); err == nil {
		t.Fatal("renaming to 全部 should be rejected")
	}
}
