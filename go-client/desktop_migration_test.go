package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The browser harness and the tests never call Explorer's visibility setter.
type simulatedDesktop struct {
	desktopCapture
	setCalls           []bool
	failHide, failShow bool
	beforeSet          func(bool)
}

func (d *simulatedDesktop) capture() (desktopCapture, error) {
	c := d.desktopCapture
	c.Items = append([]desktopEntry(nil), c.Items...)
	return c, nil
}

func (d *simulatedDesktop) hidden() (bool, error) { return d.Hidden, nil }

func (d *simulatedDesktop) setHidden(hide bool) error {
	if d.beforeSet != nil {
		d.beforeSet(hide)
	}
	d.setCalls = append(d.setCalls, hide)
	if (hide && d.failHide) || (!hide && d.failShow) {
		return errors.New("simulated shell unavailable")
	}
	d.Hidden = hide
	return nil
}

func testDesktopAt(dir string) *simulatedDesktop {
	return &simulatedDesktop{desktopCapture: desktopCapture{Items: []desktopEntry{
		{Name: "工作资料", Path: filepath.Join(dir, "工作资料"), Kind: "folder", Position: &desktopXY{12, 12}},
		{Name: "项目计划.txt", Path: filepath.Join(dir, "项目计划.txt"), Kind: "desktop_file", Position: &desktopXY{12, 92}},
		{Name: "计算器", Path: filepath.Join(dir, "计算器.lnk"), Kind: "desktop_link", Position: &desktopXY{12, 172}},
		{Name: "项目主页", Path: filepath.Join(dir, "项目主页.url"), Kind: "desktop_link", Position: &desktopXY{12, 252}},
		{Name: "回收站", Path: "shell:::{645FF040-5081-101B-9F08-00AA002F954E}", Kind: "desktop_shell", Position: &desktopXY{12, 332}},
	}}}
}

func migrationFixture(t *testing.T) (*App, *simulatedDesktop) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "library.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	d := testDesktopAt(dir)
	a := &App{db: db, dbPath: path, migration: d}
	a.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Rules: defaultScanRules(), Lists: defaultScanLists()}, nil
	}
	if err := a.initSchema(); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.Items[0].Path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Items[1].Path, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, a, 1, "个人资料", d.Items[0].Path, "folder", 1)
	return a, d
}

func TestDesktopMigrationPreservesLaunchTargets(t *testing.T) {
	a, d := migrationFixture(t)
	launched := stubLaunchTarget(t, nil)
	p, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.MigrateDesktop(p.Token)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || len(rows) != len(d.Items) {
		t.Fatal(rows, err)
	}
	wanted := make(map[string]bool)
	for _, e := range d.Items {
		wanted[e.Path] = true
	}
	for _, row := range rows {
		if err := a.LaunchShortcut(row.ID); err != nil {
			t.Fatal(row, err)
		}
	}
	for _, target := range *launched {
		if !wanted[target] {
			t.Fatalf("unexpected or duplicate launch: %q", target)
		}
		delete(wanted, target)
	}
	if len(wanted) != 0 {
		t.Fatal("missing launch targets", wanted)
	}
	if r, err := a.RestoreDesktopMigration(s.Token); err != nil || r.Removed != 4 {
		t.Fatal("normal use prevented restore", r, err)
	}
}

func TestDesktopMigrationCommittedBeforeHideAndUndoAfterRestart(t *testing.T) {
	a, d := migrationFixture(t)
	p, err := a.PreviewDesktopMigration()
	if err != nil || p.Total != 5 || p.Existing != 1 || len(d.setCalls) != 0 {
		t.Fatal(p, err)
	}
	if n, err := a.GetOverview(); err != nil || n.Total != 1 || n.Desktop.Active {
		t.Fatal(n, err)
	}
	d.beforeSet = func(hide bool) {
		snap, err := currentDesktopSnapshot(a.db)
		if err != nil || snap == nil || snap.Added != 4 || snap.Total != 5 || snap.Entries[0].Position == nil || snap.Pending != hide {
			t.Fatal("snapshot missing before visibility change", snap, err)
		}
	}
	s, err := a.MigrateDesktop(p.Token)
	if err != nil || s.Added != 4 || !s.Active || s.Pending || !d.Hidden {
		t.Fatal(s, err)
	}
	if _, err := a.MigrateDesktop(p.Token); err == nil {
		t.Fatal("active snapshot was replaced")
	}
	if err := a.ResetDatabase(); err == nil {
		t.Fatal("reset discarded restore data")
	}
	if err := a.RestoreBackup("unused"); err == nil {
		t.Fatal("restore replaced active snapshot")
	}
	if _, err := a.RestoreDesktopMigration("stale"); err == nil || !d.Hidden {
		t.Fatal("wrong snapshot restored")
	}
	insertShortcut(t, a, 99, "后来添加", "another.exe", "manual", 9)
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", a.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a = &App{db: db, dbPath: a.dbPath, migration: d}
	if err := a.initSchema(); err != nil {
		t.Fatal(err)
	}
	overview, err := a.GetOverview()
	if err != nil || overview.Total != 6 || overview.Desktop.Token != s.Token {
		t.Fatal(overview, err)
	}
	group, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true})
	if err != nil || len(group) != 5 {
		t.Fatal(group, err)
	}
	for _, r := range group {
		if r.ID == 99 || (r.ID == 1 && r.Name != "个人资料") {
			t.Fatal("overwrote existing grouping", r)
		}
		if r.SourceType == "desktop_shell" && !checkShortcutTarget(r).OK {
			t.Fatal("shell item marked invalid")
		}
	}
	filtered, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true, Query: "项目计划"})
	if err != nil || len(filtered) != 1 || filtered[0].Name != "项目计划.txt" {
		t.Fatal(filtered, err)
	}
	report, err := a.RestoreDesktopMigration(s.Token)
	if err != nil || report.Removed != 4 || d.Hidden || len(d.setCalls) != 2 {
		t.Fatal(report, err, d)
	}
	overview, err = a.GetOverview()
	if err != nil || overview.Total != 2 || overview.Desktop.Active {
		t.Fatal(overview, err)
	}
	if _, err := a.RestoreDesktopMigration(s.Token); err == nil || len(d.setCalls) != 2 {
		t.Fatal("replay restored twice")
	}
	if b, err := os.ReadFile(d.Items[1].Path); err != nil || string(b) != "untouched" {
		t.Fatal("unexpected file write")
	}
	if n, err := a.ListShortcuts(ShortcutFilter{DesktopOnly: true}); err != nil || len(n) != 0 {
		t.Fatal("stale virtual group")
	}
}

func TestDesktopMigrationFailuresLeaveRecoverableState(t *testing.T) {
	a, d := migrationFixture(t)
	p, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	d.Items[0].Name = "工作文件"
	if _, err = a.MigrateDesktop(p.Token); err == nil || len(d.setCalls) > 0 {
		t.Fatal("stale preview not rejected")
	}
	d.Items[0].Name = "工作资料"
	if _, err = a.db.Exec("CREATE TRIGGER test_failure BEFORE INSERT ON shortcuts WHEN NEW.source_type='desktop_link' BEGIN SELECT RAISE(ABORT,'simulated disk error'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.MigrateDesktop(p.Token); err == nil || len(d.setCalls) > 0 {
		t.Fatal("hidden after partial db write")
	}
	if o, err := a.GetOverview(); err != nil || o.Total != 1 || o.Desktop.Active {
		t.Fatal(o, err)
	}
	if _, err = a.db.Exec("DROP TRIGGER test_failure"); err != nil {
		t.Fatal(err)
	}
	d.failHide = true
	if _, err = a.MigrateDesktop(p.Token); err == nil || d.Hidden {
		t.Fatal("failed hide not surfaced")
	}
	if o, err := a.GetOverview(); err != nil || o.Total != 1 || o.Desktop.Active {
		t.Fatal(o, err)
	}
	d.failShow = true
	if _, err = a.MigrateDesktop(p.Token); err == nil {
		t.Fatal("double failure not reported")
	}
	active, err := a.GetDesktopMigrationState()
	if err != nil || !active.Active || !active.Pending {
		t.Fatal("lost recovery", active, err)
	}
	d.failShow = false
	if r, err := a.RestoreDesktopMigration(active.Token); err != nil || r.Removed != 4 {
		t.Fatal(r, err)
	}
	d.failHide = false
	s, err := a.MigrateDesktop(p.Token)
	if err != nil {
		t.Fatal(err)
	}
	d.failShow = true
	if _, err = a.RestoreDesktopMigration(s.Token); err == nil || !d.Hidden {
		t.Fatal("restore should have failed")
	}
	if o, err := a.GetOverview(); err != nil || o.Total != 5 || !o.Desktop.Active {
		t.Fatal(o, err)
	}
	d.failShow = false
	if r, err := a.RestoreDesktopMigration(s.Token); err != nil || r.Removed != 4 || d.Hidden {
		t.Fatal(r, err)
	}
}

func TestDesktopMigrationHiddenAndEdited(t *testing.T) {
	a, d := migrationFixture(t)
	d.Hidden = true
	p, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.MigrateDesktop(p.Token)
	if err != nil || !s.WasHidden || len(d.setCalls) > 0 {
		t.Fatal(s, err)
	}
	if _, err = a.db.Exec("UPDATE shortcuts SET exe_path='user-changed.exe' WHERE source_type='desktop_file'"); err != nil {
		t.Fatal(err)
	}
	report, err := a.RestoreDesktopMigration(s.Token)
	if err != nil || report.Removed != 3 || report.Kept != 1 || !d.Hidden || len(d.setCalls) > 0 {
		t.Fatal(report, err)
	}
	d.Items = nil
	if _, err := a.PreviewDesktopMigration(); err == nil {
		t.Error("accepted empty desktop")
	}
}

func TestDesktopMigrationConcurrent(t *testing.T) {
	a, d := migrationFixture(t)
	p, err := a.PreviewDesktopMigration()
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := a.MigrateDesktop(p.Token); results <- err }()
	}
	wg.Wait()
	if (<-results == nil) == (<-results == nil) || len(d.setCalls) != 1 {
		t.Fatal("expected exactly one commit")
	}
}
