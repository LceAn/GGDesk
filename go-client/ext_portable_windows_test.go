package main

import (
	"database/sql"
	"maps"
	"testing"
)

func TestPortableIconCacheOnly(t *testing.T) {
	a := portableFixture(t)
	config := portableTestFiles(t)
	if _, err := a.GetPortableIconCacheStats(); err == nil || a.ClearPortableIconCache(true) == nil {
		t.Fatal("missing DB should not start a migration")
	}
	db, err := sql.Open("sqlite", userDatabasePath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a.db = db
	exec := func(stmt string) {
		t.Helper()
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE icon_cache (key TEXT PRIMARY KEY, data_url TEXT NOT NULL)")
	exec("INSERT INTO icon_cache VALUES ('a','图标'), ('b','ascii')")
	exec("CREATE TABLE shortcuts (id INTEGER PRIMARY KEY, name TEXT, hotkey TEXT)")
	exec("INSERT INTO shortcuts VALUES (1,'synthetic','Ctrl+Alt+S')")
	exec(shortcutStyleSchema)
	exec("INSERT INTO shortcut_style VALUES (1,'custom-icon','target','folder')")
	iconCache.Store("portable-test", "synthetic")
	t.Cleanup(func() { iconCache.Delete("portable-test") })
	want := PortableIconStats{Entries: 2, Bytes: int64(len("图标ascii"))}
	if got, err := a.GetPortableIconCacheStats(); err != nil || got != want {
		t.Fatalf("stats: %+v %v", got, err)
	}
	if a.ClearPortableIconCache(false) == nil {
		t.Fatal("cleared without user confirmation")
	}
	exec("CREATE TRIGGER deny BEFORE DELETE ON icon_cache BEGIN SELECT RAISE(ABORT, 'blocked'); END")
	if a.ClearPortableIconCache(true) == nil {
		t.Fatal("ignored delete failure")
	}
	if _, ok := iconCache.Load("portable-test"); !ok {
		t.Fatal("evicted memory on failure")
	}
	if got, err := a.GetPortableIconCacheStats(); err != nil || got != want {
		t.Fatalf("changed DB on failure: %+v %v", got, err)
	}
	exec("DROP TRIGGER deny")
	if err := a.ClearPortableIconCache(true); err != nil {
		t.Fatal(err)
	}
	if _, ok := iconCache.Load("portable-test"); ok {
		t.Fatal("Go memory cache still populated")
	}
	if got, err := a.GetPortableIconCacheStats(); err != nil || got != (PortableIconStats{}) {
		t.Fatalf("stats after clear: %+v %v", got, err)
	}
	var other string
	if err := db.QueryRow(`SELECT name || hotkey || icon || target || directory
		FROM shortcuts JOIN shortcut_style ON shortcut_id=id`).Scan(&other); err != nil ||
		other != "syntheticCtrl+Alt+Scustom-icontargetfolder" || !maps.Equal(config, portableTestFiles(t)) {
		t.Fatalf("clearing icon cache affected other data: %q %v", other, err)
	}
}
