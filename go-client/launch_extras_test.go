package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 记录 launchTarget 收到的目标，而不是真的把程序开起来。
func stubLaunchTarget(t *testing.T, fail func(target string) error) *[]string {
	t.Helper()
	var launched []string
	original := launchTarget
	launchTarget = func(target, args string) error {
		if fail != nil {
			if err := fail(target); err != nil {
				return err
			}
		}
		launched = append(launched, target)
		return nil
	}
	t.Cleanup(func() { launchTarget = original })
	return &launched
}

// 启动整个分类：按手动排序的顺序逐个启动，一条失败不影响其余；要确认的系统命令跳过。
func TestLaunchCategoryLaunchesEverythingExceptDestructiveCommands(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "工作")
	insertShortcut(t, app, 1, "乙", "b.exe", "custom", 2)
	insertShortcut(t, app, 2, "甲", "a.exe", "custom", 1)
	insertShortcut(t, app, 3, "坏的", "missing-target", "custom", 3)
	insertShortcut(t, app, 4, "别的分类", "other.exe", "custom", 4)
	app.db.Exec(`UPDATE shortcuts SET category = '工作' WHERE id IN (1, 2, 3)`)
	if _, err := app.AddSystemCommands([]string{"shutdown", "lock"}); err != nil {
		t.Fatal(err)
	}
	app.db.Exec(`UPDATE shortcuts SET category = '工作', sort_order = 4 WHERE name = '关机'`)
	app.db.Exec(`UPDATE shortcuts SET category = '工作', sort_order = 0 WHERE name = '锁定'`)

	launched := stubLaunchTarget(t, func(target string) error {
		if target == "missing-target" {
			return errors.New("找不到目标")
		}
		return nil
	})
	ranSystem := stubSystemCommandRunner(t)
	report, err := app.LaunchCategory("工作")
	if err != nil {
		t.Fatal(err)
	}
	// 锁定（系统命令，不需要确认）排在最前；关机被跳过，没有启动任何东西。
	if report.Launched != 3 || report.Skipped != 1 || len(report.Failed) != 1 || !strings.Contains(report.Failed[0], "坏的") {
		t.Fatalf("report = %+v", report)
	}
	if strings.Join(*ranSystem, ",") != "lock" {
		t.Fatalf("system commands ran = %v, want [lock]", *ranSystem)
	}
	if strings.Join(*launched, ",") != "a.exe,b.exe" {
		t.Fatalf("launched = %v, want [a.exe b.exe]（按手动排序）", *launched)
	}
	for _, id := range []int64{1, 2, 6} {
		if row, _ := app.getShortcut(id); row.RunCount != 1 {
			t.Fatalf("#%d 启动次数 = %d, want 1", id, row.RunCount)
		}
	}
	// 被跳过的关机没有执行。
	if row, _ := app.getShortcut(5); row.RunCount != 0 || row.Name != "关机" {
		t.Fatalf("关机不该被一起执行：%+v", row)
	}
	if row, _ := app.getShortcut(3); row.RunCount != 0 {
		t.Fatal("失败的条目不该计入启动次数")
	}

	// 空分类 / 不存在的分类：什么都不做。
	*launched = nil
	report, err = app.LaunchCategory("不存在的分类")
	if err != nil || report.Launched != 0 || len(*launched) != 0 {
		t.Fatalf("report = %+v, launched = %v, err = %v", report, *launched, err)
	}
}

// OpenURL 只放行 http / https：别的协议（file:、ms-settings:、javascript:）不该从搜索框随手打开。
func TestOpenURLAcceptsOnlyWebAddresses(t *testing.T) {
	launched := stubLaunchTarget(t, nil)
	app := &App{}
	for _, url := range []string{"https://example.com/a?b=1", "http://例子.测试/", "  https://example.com  "} {
		if err := app.OpenURL(url); err != nil {
			t.Fatalf("OpenURL(%q): %v", url, err)
		}
	}
	if len(*launched) != 3 || (*launched)[2] != "https://example.com" {
		t.Fatalf("launched = %v", *launched)
	}
	*launched = nil
	for _, url := range []string{"", "file:///C:/Windows/win.ini", "ms-settings:display", "javascript:alert(1)", "ftp://example.com/", "example.com", "shell:RecycleBinFolder"} {
		if err := app.OpenURL(url); err == nil {
			t.Fatalf("OpenURL(%q) 应当被拒绝", url)
		}
	}
	if len(*launched) != 0 {
		t.Fatalf("被拒绝的网址不该启动任何东西：%v", *launched)
	}
}

// LaunchShortcut 的普通启动路径走 launchTarget（测试里是记录器）。
func TestLaunchShortcutUsesLaunchTarget(t *testing.T) {
	app := newShortcutFixture(t)
	link := filepath.Join(t.TempDir(), "Demo.lnk")
	if err := os.WriteFile(link, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, app, 1, "Demo", "InvalidAppAlias", "custom", 1)
	app.db.Exec(`UPDATE shortcuts SET lnk_path = ? WHERE id = 1`, link)
	launched := stubLaunchTarget(t, nil)
	if err := app.LaunchShortcut(1); err != nil {
		t.Fatal(err)
	}
	// LaunchShortcut 用的是 exe_path（这里是个别名），.lnk 只是失效时的备用目标（见 shortcutFileTarget）。
	if len(*launched) != 1 || (*launched)[0] != "InvalidAppAlias" {
		t.Fatalf("launched = %v", *launched)
	}
}
