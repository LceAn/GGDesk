package main

import (
	"database/sql"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestSmartBalancesRecencyFrequencyAndPins(t *testing.T) {
	a := newShortcutFixture(t)
	a.plugins = offlineTools(t, t.TempDir())
	for i, name := range []string{"A stale", "B unused", "C today", "D regular", "Z pinned", "E hidden", "F other"} {
		insertShortcut(t, a, int64(i+1), name, "x.exe", "custom", i)
	}
	date := func(days int) string { return time.Now().AddDate(0, 0, -days).Format("2006-01-02 15:04:05") }
	_, err := a.db.Exec(`UPDATE shortcuts SET
        is_pinned = (id=5), category=CASE WHEN id=7 THEN 'extra' ELSE category END,
        deleted_at=CASE WHEN id=6 THEN 'old' END,
        run_count=CASE id WHEN 1 THEN 700 WHEN 3 THEN 1 WHEN 4 THEN 12 ELSE 0 END,
        last_run_at=CASE id WHEN 1 THEN ? WHEN 2 THEN 'malformed' WHEN 3 THEN ? WHEN 4 THEN ? END`, date(180), date(1), date(3))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.ListShortcuts(ShortcutFilter{Category: "默认", SortBy: "smart"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, s := range rows {
		ids = append(ids, s.ID)
	}
	if !reflect.DeepEqual(ids, []int64{5, 4, 3, 1, 2}) {
		t.Fatalf("smart order: %v", ids)
	}
	if names := shortcutNames(t, a, "count"); names[1] != "A stale" {
		t.Fatalf("total counts changed %v", names)
	}
	if names := shortcutNames(t, a, "custom"); names[1] != "A stale" {
		t.Fatalf("manual order changed %v", names)
	}
	a.markLaunched(2)
	if names := shortcutNames(t, a, "smart"); names[2] != "B unused" {
		t.Fatalf("refresh after launch: %v", names)
	}
}

func TestSmartPrefersExactTermsOverPopularMetadata(t *testing.T) {
	a := newShortcutFixture(t)
	a.plugins = offlineTools(t, t.TempDir())
	for i, name := range []string{"Archive", "Dev Tool", "Code Studio", "Code", "Other", "Codex", "Visual Studio Code"} {
		insertShortcut(t, a, int64(i+1), name, "none.exe", "custom", i)
	}
	if _, err := a.db.Exec(`UPDATE shortcuts SET
        run_count=CASE id WHEN 1 THEN 1000 WHEN 6 THEN 10 ELSE 1 END,
        aliases=CASE id WHEN 2 THEN 'open code' WHEN 5 THEN 'co de' END,
        exe_path=CASE id WHEN 1 THEN 'Code.exe' ELSE exe_path END, last_run_at=?`, time.Now().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	rows, err := a.ListShortcuts(ShortcutFilter{Query: " CODE ", SortBy: "smart"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, s := range rows {
		ids = append(ids, s.ID)
	}
	if !reflect.DeepEqual(ids, []int64{4, 2, 6, 3, 7, 1}) {
		t.Fatalf("term order: %v", ids)
	}
}

func TestSmartSupportsPinyinAndLiteralPunctuation(t *testing.T) {
	a := newShortcutFixture(t)
	a.plugins = offlineTools(t, t.TempDir())
	insertShortcut(t, a, 1, "微信", "local.exe", "custom", 1)
	insertShortcut(t, a, 2, "A folder", "wx.exe", "custom", 2)
	insertShortcut(t, a, 3, "100% complete", "local.exe", "custom", 3)
	insertShortcut(t, a, 4, "under_score", "local.exe", "custom", 4)
	for term, want := range map[string]int64{"wx": 1, "wei xin": 1, "%": 3, "_": 4} {
		rows, err := a.ListShortcuts(ShortcutFilter{SortBy: "smart", Query: term})
		if err != nil || len(rows) == 0 || rows[0].ID != want {
			t.Fatalf("top for %q: %v, %v", term, rows, err)
		}
	}
}

func BenchmarkShortcutSearch(b *testing.B) {
	// Use the same SQLite fixture as the functional tests.
	app := newShortcutFixture(b)
	tx, err := app.db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO shortcuts (id,name,exe_path,category,aliases,run_count,is_pinned) VALUES (?,?,?,'默认','',?,0)`)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 1800; i++ {
		if _, err = stmt.Exec(i+1, fmt.Sprintf("应用 Tools %04d", i), fmt.Sprintf("local/Tools/%d", i), i%91); err != nil {
			b.Fatal(err)
		}
	}
	stmt.Close()
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, term := range []string{"tools", "yy", "o999x"} {
		b.Run(term, func(b *testing.B) {
			filter := ShortcutFilter{Query: term, SortBy: "name"}
			rows, err := app.ListShortcuts(filter)
			if err != nil || (term == "o999x" && len(rows) != 0) || (term != "o999x" && len(rows) != 1800) {
				b.Fatalf("before %q %d %v", term, len(rows), err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err := app.ListShortcuts(filter)
				if err != nil || len(got) != len(rows) {
					b.Fatalf("%d %v", len(got), err)
				}
			}
		})
	}
}

func TestUsageHandlesClockSkewAndOldDatabases(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	score := func(n int, s string) float64 { return usageScore(Shortcut{RunCount: n, LastRunAt: s}, now) }
	current := score(3, now.Format(time.DateTime))
	if current != 2 || score(3, now.AddDate(0, 0, -14).Format(time.RFC3339)) != 1 {
		t.Fatal("unexpected half-life")
	}
	if score(0, "") != 0 || score(-3, "") != 0 {
		t.Fatal("bad counts")
	}
	for _, bad := range []string{"", "legacy", "2120-01-01 00:00:00"} {
		if got := score(999999, bad); got <= 0 || got >= current {
			t.Fatalf("invalid time %q: %g", bad, got)
		}
	}
}

func TestCandidateSnapshotDetectsWritesAndCannotBePoisoned(t *testing.T) {
	a := newShortcutFixture(t)
	a.db.SetMaxOpenConns(1)
	insertShortcut(t, a, 1, "App First", "app.exe", "custom", 1)
	var filename, label string
	var seq int
	if err := a.db.QueryRow("PRAGMA database_list").Scan(&seq, &label, &filename); err != nil {
		t.Fatal(err)
	}
	outside, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	defer outside.Close()
	check := func(name string) {
		t.Helper()
		rows, err := a.ListShortcuts(ShortcutFilter{Query: "app"})
		if err != nil {
			t.Fatal(err)
		}
		if name == "" {
			if len(rows) != 0 {
				t.Fatalf("stale deletion: %v", rows)
			}
			return
		}
		if len(rows) != 1 || rows[0].Name != name {
			t.Fatalf("wanted %q, got %v", name, rows)
		}
		rows[0].Name = "poison"
	}
	check("App First")
	check("App First")
	if _, err = a.db.Exec(`UPDATE shortcuts SET name='App Local'`); err != nil {
		t.Fatal(err)
	}
	check("App Local")
	if _, err = outside.Exec(`UPDATE shortcuts SET name='App External'`); err != nil {
		t.Fatal(err)
	}
	check("App External")
	// A new physical connection starts its counters from scratch.
	a.db.SetMaxIdleConns(0)
	check("App External")
	if _, err = outside.Exec(`UPDATE shortcuts SET deleted_at='2026-01-01'`); err != nil {
		t.Fatal(err)
	}
	check("")
	if _, err = outside.Exec(`UPDATE shortcuts SET deleted_at=NULL,name='App Restored'`); err != nil {
		t.Fatal(err)
	}
	check("App Restored")

	other := newShortcutFixture(t)
	insertShortcut(t, other, 2, "App Switched", "app.exe", "custom", 2)
	a.db = other.db
	check("App Switched")
}

func TestCandidateSnapshotReusesOnlyMatchingView(t *testing.T) {
	a := newShortcutFixture(t)
	insertShortcut(t, a, 1, "App First", "one.exe", "custom", 1)
	insertShortcut(t, a, 2, "App Second", "two.exe", "custom", 2)
	for i, q := range []string{"a", "ap", "app", "app s", "app secon"} {
		rows, err := a.ListShortcuts(ShortcutFilter{Query: q})
		if err != nil || len(rows) == 0 {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if a.candidates.loads != 1 {
		t.Fatalf("loads = %d, want 1", a.candidates.loads)
	}
	if _, err := a.ListShortcuts(ShortcutFilter{Category: "extra", Query: "app"}); err != nil {
		t.Fatal(err)
	}
	if a.candidates.loads != 2 {
		t.Fatal("category change must refresh")
	}
	if _, err := a.ListShortcuts(ShortcutFilter{Category: "extra", Query: "a", SortBy: "count"}); err != nil {
		t.Fatal(err)
	}
	if a.candidates.loads != 3 {
		t.Fatal("ordering change must refresh")
	}
}

func TestConcurrentCandidateReaders(t *testing.T) {
	a := newShortcutFixture(t)
	a.db.SetMaxOpenConns(1)
	insertShortcut(t, a, 1, "App One", "app1.exe", "custom", 1)
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func() {
			rows, err := a.ListShortcuts(ShortcutFilter{Query: "app"})
			if err == nil && (len(rows) != 1 || rows[0].Name != "App One") {
				err = fmt.Errorf("wrong snapshot %v", rows)
			}
			if err == nil {
				rows[0].Name = "private copy"
			}
			errs <- err
		}()
	}
	for i := 0; i < 12; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if a.candidates.loads != 1 {
		t.Fatalf("duplicate reads %d", a.candidates.loads)
	}
}
