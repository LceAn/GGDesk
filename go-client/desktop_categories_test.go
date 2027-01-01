package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDesktopCategoryEvidence(t *testing.T) {
	for _, c := range []struct{ name, path, kind, target, want string }{
		{"G", "G.lnk", "desktop_link", "C:/GitHub/Chrome/chrome.exe", "浏览器"},
		{"用途未知", "文件.lnk", "desktop_link", "C:/GitHub/Docs/unknown.exe", "其他应用"},
		{"项目计划", "计划.pdf", "desktop_file", "", "文档"},
		{"Git资料", "Git资料", "folder", "", "文件夹"},
		{"此电脑", "shell:::{computer}", "desktop_shell", "", "系统工具"},
		{"微信", "微信.lnk", "desktop_link", "", "通讯"},
		{"Blender", "Blender.url", "desktop_link", "", "设计"},
		{"Steam", "Steam.lnk", "desktop_link", "", "游戏"},
		{"站点", "站点.url", "desktop_link", "", "网址"},
		{"计算器", "calc.lnk", "desktop_link", "calc.exe", "系统工具"},
		{"百度网盘", "百度网盘.lnk", "desktop_link", "", "云盘"},
		{"我的照片", "照片.lnk", "desktop_link", "C:/a/photo.png", "图片"},
		{"Obsidian", "Obsidian.lnk", "desktop_link", "", "办公"},
		{"ChatGPT", "chatgpt.lnk", "desktop_link", "C:/chrome.exe", "AI 工具"},
		{"Qoder IDE", "Qoder IDE.lnk", "desktop_link", "", "开发"},
	} {
		if got := desktopEntryCategory(desktopEntry{Name: c.name, Path: c.path, Kind: c.kind}, c.target); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDesktopVisibilityIndependent(t *testing.T) {
	for _, wasHidden := range []bool{false, true} {
		for _, visible := range []bool{false, true} {
			a, d := migrationFixture(t)
			d.Hidden = wasHidden
			p, err := a.PreviewDesktopMigration()
			if err != nil {
				t.Fatal(err)
			}
			s, err := a.MigrateDesktopWithVisibility(p.Token, visible)
			if err != nil || s.WasHidden != wasHidden || d.Hidden == visible {
				t.Fatal(s, d.Hidden, err)
			}
			for _, v := range []bool{false, true, visible} {
				if err = a.SetDesktopIconsVisible(v); err != nil {
					t.Fatal(err)
				}
				if got, err := a.GetDesktopIconsVisible(); err != nil || got != v {
					t.Fatal(got, err)
				}
				if after, err := a.GetDesktopMigrationState(); err != nil || after != s {
					t.Fatal("visibility affected the snapshot", after, err)
				}
				if list, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true}); err != nil || len(list) != 5 {
					t.Fatal("visibility changed library", err)
				}
			}
			if r, err := a.RestoreDesktopMigration(s.Token); err != nil || r.Removed != 4 || d.Hidden != wasHidden {
				t.Fatal(r, err, d.Hidden)
			}
			if err = a.SetDesktopIconsVisible(true); err != nil {
				t.Fatal(err)
			}
			d.failHide = true
			if err = a.SetDesktopIconsVisible(false); err == nil || d.Hidden {
				t.Fatal("missing Explorer error")
			}
			if after, err := a.GetDesktopMigrationState(); err != nil || after.Active {
				t.Fatal(after, err)
			}
		}
	}
}

func TestDesktopMigrationCategoryOwnership(t *testing.T) {
	a, _ := migrationFixture(t)
	if _, err := a.CreateCategory("系统工具"); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateShortcutCategory(1, "个人"); err != nil {
		t.Fatal(err)
	}
	p, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Entries {
		if e.ID == 1 && e.Category != "个人" || e.Category == "" || e.Category == defaultCategory {
			t.Fatal("missing classification", e)
		}
	}
	s, err := a.MigrateDesktopWithVisibility(p.Token, true)
	if err != nil {
		t.Fatal(err)
	}
	group, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || len(group) != 5 {
		t.Fatal(err)
	}
	for _, row := range group {
		if row.Category == defaultCategory || row.ID == 1 && row.Category != "个人" {
			t.Fatal(row)
		}
	}
	insertShortcut(t, a, 90, "后加的书签", "new.url", "manual", 42)
	if err := a.UpdateShortcutCategory(90, "网址"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.RestoreDesktopMigration(s.Token); err != nil {
		t.Fatal(err)
	}
	cats, err := a.GetCategories(false)
	joined := strings.Join(cats, " ")
	if err != nil || strings.Contains(joined, "文档") || !strings.Contains(joined, "系统工具") || !strings.Contains(joined, "网址") || !strings.Contains(joined, "个人") {
		t.Fatal("incorrect category cleanup", cats, err)
	}
}

func TestDesktopLegacyUpgrade(t *testing.T) {
	a, _ := migrationFixture(t)
	preview, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.MigrateDesktop(preview.Token)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := currentDesktopSnapshot(a.db)
	if err != nil {
		t.Fatal(err)
	}
	var added []int64
	snap.Classified = false
	snap.CreatedCategories = nil
	for i, e := range snap.Entries {
		if e.Added {
			added = append(added, e.ID)
		}
		snap.Entries[i].Category = ""
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE desktop_migration SET snapshot=?", raw); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE shortcuts SET category=? ", defaultCategory); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("DELETE FROM categories WHERE name<>?", defaultCategory); err != nil {
		t.Fatal(err)
	}
	if err = a.UpdateShortcutCategory(added[1], "保留"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE shortcuts SET args='--edited' WHERE id=?", added[2]); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE shortcuts SET deleted_at='removed' WHERE id=?", added[3]); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("CREATE TRIGGER fail_upgrade BEFORE INSERT ON categories BEGIN SELECT RAISE(ABORT,'full disk'); END"); err != nil {
		t.Fatal(err)
	}
	if err = upgradeDesktopCategories(a.db); err == nil {
		t.Fatal("expected failure")
	}
	var first string
	if err = a.db.QueryRow("SELECT category FROM shortcuts WHERE id=?", added[0]).Scan(&first); err != nil || first != defaultCategory {
		t.Fatal("partial write", first, err)
	}
	if _, err = a.db.Exec("DROP TRIGGER fail_upgrade"); err != nil {
		t.Fatal(err)
	}
	if err = a.initSchema(); err != nil {
		t.Fatal(err)
	}
	after, err := currentDesktopSnapshot(a.db)
	if err != nil || !after.Classified || after.Token != s.Token || after.Available != 4 {
		t.Fatal("lost snapshot", after, err)
	}
	items, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || len(items) != 4 {
		t.Fatal(items, err)
	}
	for _, item := range items {
		switch item.ID {
		case added[0]:
			if item.Category == defaultCategory {
				t.Fatal(item)
			}
		case added[1]:
			if item.Category != "保留" {
				t.Fatal(item)
			}
		default:
			if item.Category != defaultCategory {
				t.Fatal("changed an existing or edited target", item)
			}
		}
	}
	if err = a.UpdateShortcutCategory(added[0], defaultCategory); err != nil {
		t.Fatal(err)
	}
	if err = a.initSchema(); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow("SELECT category FROM shortcuts WHERE id=?", added[0]).Scan(&first); err != nil || first != defaultCategory {
		t.Fatal("classified twice", first, err)
	}
	if r, err := a.RestoreDesktopMigration(s.Token); err != nil || r.Removed != 2 || r.Kept != 2 {
		t.Fatal("restore", r, err)
	}
}
