package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func collectionsFixture(t *testing.T) *App {
	t.Helper()
	// ResetDatabase deletes user_data.db before locating the new DB. Keep the
	// temporary project identifiable even during that gap.
	root := t.TempDir()
	t.Chdir(root)
	if err := os.Mkdir("config", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("config", "config.ini"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if projectRoot() != root || backupsDir() != filepath.Join(root, "data", "backups") {
		t.Fatal("expected isolated database and backups")
	}
	a := &App{plugins: &pluginStore{}}
	a.plugins.active.Store(&map[string]bool{"ggdesk.collections": true})
	t.Cleanup(func() {
		if db := a.currentDB(); db != nil {
			db.Close()
		}
	})
	if err := a.ensureDB(); err != nil {
		t.Fatal(err)
	}
	return a
}

func collectionExec(t *testing.T, a *App, stmt string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(stmt, args...); err != nil {
		t.Fatal(err)
	}
}

func collectionTag(t *testing.T, a *App, name string) string {
	t.Helper()
	tag, err := a.SaveCollectionTag("", name)
	if err != nil || tag.ID == "" || tag.Name != strings.TrimSpace(name) {
		t.Fatal(tag, err)
	}
	return tag.ID
}

func collectionSearch(t *testing.T, a *App, q string, want ...int64) {
	t.Helper()
	got, err := a.SearchTaggedShortcuts(q)
	if err != nil || got == nil {
		t.Fatal(got, err)
	}
	var ids []int64
	for _, s := range got {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("search %q: got %v, want %v", q, ids, want)
	}
}

func TestCollectionsGateAndLazySchema(t *testing.T) {
	a := collectionsFixture(t)
	a.plugins.active.Store(&map[string]bool{"ggdesk.notes": true})
	_, list := a.ListShortcutCollections()
	_, search := a.SearchTaggedShortcuts("")
	_, save := a.SaveCollectionTag("", "测试")
	for _, err := range []error{list, search, save, a.DeleteCollectionTag("x"), a.UpdateShortcutTags(nil, nil, nil)} {
		if !errors.Is(err, errPluginInactive) {
			t.Errorf("inactive plugin: %v", err)
		}
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name LIKE 'ext_collection_%'").Scan(&n); err != nil || n != 0 {
		t.Fatal("inactive plugin initialized tables", n, err)
	}
	a.plugins.active.Store(&map[string]bool{"ggdesk.collections": true})
	collectionSearch(t, a, "")
	s, err := a.ListShortcutCollections()
	if err != nil || s.Items == nil || s.Tags == nil || len(s.Items)+len(s.Tags) != 0 {
		t.Fatal(s, err)
	}
}

func TestCollectionsBatchAndSearch(t *testing.T) {
	a := collectionsFixture(t)
	dir := t.TempDir()
	link := filepath.Join(dir, "entry.lnk")
	if err := os.WriteFile(link, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	collectionExec(t, a, `INSERT INTO shortcuts(id,name,exe_path,lnk_path,source_type,category,is_pinned,aliases) VALUES
		(1,'Zulu','https://one.example','','url','阅读',1,'Z'),
		(2,'Beta','',?,'start_menu','开发',0,'B'),
		(3,'apple',?,'','folder','项目',0,'A'),
		(4,'missing',?,'','custom','缺失',0,''),
		(5,'empty','','','custom','缺失',0,''),
		(6,'untagged','https://six.example','','url','默认',0,''),
		(7,'unsupported','ggdesk:not-real','','system','默认',0,'')`, link, dir, filepath.Join(dir, "missing.exe"))
	one := collectionTag(t, a, "  开发_100%  ")
	two := collectionTag(t, a, "开发组")
	three := collectionTag(t, a, "ÄBC")
	if err := a.UpdateShortcutTags([]int64{1, 1, 2, 3, 4, 5, 7}, []string{one, two, one}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateShortcutTags([]int64{2}, []string{three}, nil); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "  ", 1, 3, 2)
	collectionSearch(t, a, "开发", 1, 3, 2)
	collectionSearch(t, a, " äb ", 2)
	collectionSearch(t, a, "Zulu")
	collectionSearch(t, a, "阅读")
	collectionSearch(t, a, "' OR 1=1 --")
	if err := a.UpdateShortcutTags([]int64{1, 2}, nil, []string{one}); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "%", 3)
	collectionSearch(t, a, "_", 3)
	collectionSearch(t, a, "开发组", 1, 3, 2)
	collectionSearch(t, a, "abc")
	s, err := a.ListShortcutCollections()
	if err != nil || len(s.Items) != 7 || len(s.Tags) != 3 {
		t.Fatal(s, err)
	}
	for _, row := range s.Items {
		switch item := row.Shortcut; item.ID {
		case 1:
			if row.Folder != "" || item.Category != "阅读" || !item.Pinned || !slices.Equal(row.TagIDs, []string{two}) {
				t.Fatal(row)
			}
		case 2:
			if row.Folder != dir || item.LnkPath != link || item.Aliases != "B" || len(row.TagIDs) != 2 || !slices.Contains(row.TagIDs, three) {
				t.Fatal(row)
			}
		case 3:
			if row.Folder != filepath.Dir(dir) || item.Category != "项目" {
				t.Fatal(row)
			}
		case 6:
			if row.TagIDs == nil || len(row.TagIDs) != 0 {
				t.Fatal(row)
			}
		}
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "sample" {
		t.Fatal("shortcut file changed", err)
	}
	if updated, err := a.SaveCollectionTag(two, "工具"); err != nil || updated.ID != two {
		t.Fatal(updated, err)
	}
	collectionSearch(t, a, "工具", 1, 3, 2)
	if err := a.DeleteCollectionTag(two); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "", 3, 2)
	collectionSearch(t, a, "工具")
}

func TestCollectionsValidationAndLifecycle(t *testing.T) {
	a := collectionsFixture(t)
	collectionExec(t, a, `INSERT INTO shortcuts(name,exe_path,source_type) VALUES
		('a','https://a.example','url'),('b','https://b.example','url')`)
	first := collectionTag(t, a, "Group")
	second := collectionTag(t, a, "其他")
	for _, name := range []string{"", "  ", " group  ", "a\nb", "a\x00b", strings.Repeat("长", 65)} {
		if _, err := a.SaveCollectionTag("", name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := a.SaveCollectionTag(second, "GROUP"); err == nil {
		t.Fatal("renamed to an existing tag")
	}
	if _, err := a.SaveCollectionTag("missing", "新名字"); err == nil {
		t.Fatal("updated stale tag")
	}
	if err := a.UpdateShortcutTags([]int64{1, 2}, []string{first}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteShortcut(2); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "", 1)
	view, err := a.ListShortcutCollections()
	if err != nil || len(view.Items) != 1 || view.Items[0].Shortcut.ID != 1 || len(view.Tags) != 2 {
		t.Fatal(view, err)
	}
	for _, err := range []error{
		a.UpdateShortcutTags(nil, []string{second}, nil),
		a.UpdateShortcutTags([]int64{1, 2}, []string{second}, []string{first}),
		a.UpdateShortcutTags([]int64{1, 99}, []string{second}, []string{first}),
		a.UpdateShortcutTags([]int64{1}, []string{second, "stale"}, []string{first}),
		a.UpdateShortcutTags([]int64{1}, []string{second}, []string{second}),
		a.UpdateShortcutTags([]int64{1}, []string{second}, []string{"stale"}),
	} {
		if err == nil {
			t.Fatal("accepted invalid batch")
		}
	}
	collectionSearch(t, a, "group", 1)
	collectionSearch(t, a, "其他")
	if err := a.UndoDeleteShortcut(2); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "group", 1, 2)
	collectionExec(t, a, "DELETE FROM shortcuts WHERE id=1")
	collectionExec(t, a, "INSERT INTO shortcuts(id,name,exe_path,source_type) VALUES (1,'c','https://c.example','url')")
	collectionSearch(t, a, "", 2)
}

func TestCollectionsTargetKinds(t *testing.T) {
	a := collectionsFixture(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.exe")
	if err := os.WriteFile(file, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	collectionExec(t, a, `INSERT INTO shortcuts(name,exe_path,source_type) VALUES
		('Web','https://search.example/items/%s','url'),
		('Empty','https://','url'),
		('App','','uwp'),
		('Path',?,'uwp'),
		('Missing',?,'uwp'),
		('Not a file',?,'custom')`, file, filepath.Join(dir, "missing.exe"), dir)
	id := collectionTag(t, a, "路径")
	if err := a.UpdateShortcutTags([]int64{1, 2, 3, 4, 5, 6}, []string{id}, nil); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "路径", 4, 1)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "路径", 1)
}

func TestCollectionsBackupRestoreReset(t *testing.T) {
	a := collectionsFixture(t)
	collectionExec(t, a, "INSERT INTO shortcuts(name,exe_path,source_type) VALUES ('a','https://a.example','url')")
	legacy, err := a.BackupDatabase()
	if err != nil {
		t.Fatal(err)
	}
	id := collectionTag(t, a, "存档")
	if err := a.UpdateShortcutTags([]int64{1}, []string{id}, nil); err != nil {
		t.Fatal(err)
	}
	backup, err := a.BackupDatabase()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ResetDatabase(); err != nil {
		t.Fatal(err)
	}
	collectionExec(t, a, "INSERT INTO shortcuts(name,exe_path,source_type) VALUES ('new','https://new.example','url')")
	state, err := a.ListShortcutCollections()
	if err != nil || len(state.Items) != 1 || state.Items[0].Shortcut.ID != 1 || len(state.Tags) != 0 {
		t.Fatal(state, err)
	}
	collectionTag(t, a, "新标签")
	if err := a.UpdateShortcutTags([]int64{1}, []string{id}, nil); err == nil {
		t.Fatal("stale tag ID survived reset")
	}
	collectionSearch(t, a, "")
	if err := a.RestoreBackup(backup.Path); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "存档", 1)
	if err := a.RestoreBackup(legacy.Path); err != nil {
		t.Fatal(err)
	}
	collectionSearch(t, a, "")
}
