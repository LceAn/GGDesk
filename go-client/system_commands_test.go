package main

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

var systemCommandIDPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// 会丢数据或打断工作的动作：界面必须先确认。多一个（锁屏也问）烦人，少一个（关机不问）危险。
var destructiveSystemCommands = []string{"shutdown", "restart", "restart-advanced", "logoff", "empty-recycle-bin"}

func TestSystemCommandLibraryIsWellFormed(t *testing.T) {
	if len(systemCommandLibrary) == 0 {
		t.Fatal("系统命令库是空的")
	}
	seen := map[string]bool{}
	confirming := map[string]bool{}
	groups := []string{}
	for _, cmd := range systemCommandLibrary {
		if !systemCommandIDPattern.MatchString(cmd.ID) {
			t.Fatalf("ID %q 只能由小写字母、数字和连字符组成（它同时是落库标识和搜索别名）", cmd.ID)
		}
		if seen[cmd.ID] {
			t.Fatalf("ID 重复：%s", cmd.ID)
		}
		seen[cmd.ID] = true
		if strings.TrimSpace(cmd.Name) == "" || strings.TrimSpace(cmd.Group) == "" {
			t.Fatalf("%s 缺少名称或分组：%+v", cmd.ID, cmd)
		}
		if (cmd.Action == "") == (cmd.Target == "") {
			t.Fatalf("%s 必须二选一：要么有原生动作，要么有启动目标：%+v", cmd.ID, cmd)
		}
		if cmd.Action != "" && (cmd.Args != "" || cmd.Hidden) {
			t.Fatalf("%s 是原生动作，不该带参数或隐藏窗口：%+v", cmd.ID, cmd)
		}
		if cmd.Hidden && !strings.HasPrefix(cmd.Target, system32Dir+`\shutdown.exe`) {
			t.Fatalf("%s 要隐藏窗口，但只有 shutdown.exe 这类后台命令才该隐藏", cmd.ID)
		}
		if cmd.Confirm {
			confirming[cmd.ID] = true
		}
		// 分组在库里的顺序是连续的：对话框按这个顺序画。
		if len(groups) == 0 || groups[len(groups)-1] != cmd.Group {
			for _, group := range groups {
				if group == cmd.Group {
					t.Fatalf("分组「%s」被别的分组隔开了（%s 附近）", cmd.Group, cmd.ID)
				}
			}
			groups = append(groups, cmd.Group)
		}
	}
	for _, id := range destructiveSystemCommands {
		if !confirming[id] {
			t.Fatalf("%s 会丢数据，必须标记 Confirm", id)
		}
	}
	if len(confirming) != len(destructiveSystemCommands) {
		t.Fatalf("需要确认的命令 = %v, want %v", confirming, destructiveSystemCommands)
	}
}

func TestLookupSystemCommand(t *testing.T) {
	if cmd, ok := lookupSystemCommand("sys:lock"); !ok || cmd.ID != "lock" || cmd.Action != "lock" {
		t.Fatalf("sys:lock = %+v, %v", cmd, ok)
	}
	if _, ok := lookupSystemCommand("  SYS:LOCK  "); !ok {
		t.Fatal("写法不区分大小写，前后空白也该容忍")
	}
	for _, target := range []string{"", "sys:", "sys:nope", `C:\Windows\sys:lock.exe`, "lock", "system:lock"} {
		if _, ok := lookupSystemCommand(target); ok {
			t.Fatalf("lookupSystemCommand(%q) 应当失败", target)
		}
	}
	if !isSystemCommandID("sys:shutdown") || isSystemCommandID("sys:gone") {
		t.Fatal("isSystemCommandID 判断不对")
	}
}

// 记录 runSystemCommand 收到的命令，而不是真的执行（里面有关机）。
func stubSystemCommandRunner(t *testing.T) *[]string {
	t.Helper()
	var ran []string
	original := runSystemCommand
	runSystemCommand = func(cmd SystemCommand) error {
		ran = append(ran, cmd.ID)
		return nil
	}
	t.Cleanup(func() { runSystemCommand = original })
	return &ran
}

func TestAddSystemCommandsInsertsEachRowOnce(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	added, err := app.AddSystemCommands([]string{"lock", "settings", "lock", "nope", "  sys:run  "})
	if err != nil {
		t.Fatal(err)
	}
	if added != 3 {
		t.Fatalf("added = %d, want 3（重复的和不存在的不算）", added)
	}
	row, err := app.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if row.Name != "锁定" || row.SourceType != "system" || row.ExePath != "sys:lock" || row.Category != systemCommandCategory {
		t.Fatalf("row = %+v", row)
	}
	if row.Aliases == "" {
		t.Fatal("别名该带上英文叫法，搜 lock 才能找到「锁定」")
	}
	// 按英文别名搜得到。
	names := shortcutNamesByQuery(t, app, "lock")
	if len(names) != 1 || names[0] != "锁定" {
		t.Fatalf("query lock = %v, want [锁定]", names)
	}
	if exists, err := app.TargetExists("sys:lock"); err != nil || !exists {
		t.Fatalf("TargetExists(sys:lock) = %v, %v; want true", exists, err)
	}
	// 分类建好了，之后不用再建。
	var count int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM categories WHERE name = ?`, systemCommandCategory).Scan(&count); err != nil || count != 1 {
		t.Fatalf("categories = %d, %v; want 1", count, err)
	}
	if added, err := app.AddSystemCommands([]string{"lock", "settings", "run"}); err != nil || added != 0 {
		t.Fatalf("再加一次 added = %d, %v; want 0", added, err)
	}
	if added, err := app.AddSystemCommands(nil); err != nil || added != 0 {
		t.Fatalf("空列表 added = %d, %v; want 0", added, err)
	}
}

func shortcutNamesByQuery(t *testing.T, app *App, query string) []string {
	t.Helper()
	rows, err := app.ListShortcuts(ShortcutFilter{Query: query})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, row := range rows {
		names = append(names, row.Name)
	}
	return names
}

func TestLaunchShortcutRunsSystemCommandAndCountsIt(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	ran := stubSystemCommandRunner(t)
	if _, err := app.AddSystemCommands([]string{"lock", "taskmgr"}); err != nil {
		t.Fatal(err)
	}
	if err := app.LaunchShortcut(1); err != nil {
		t.Fatal(err)
	}
	if strings.Join(*ran, ",") != "lock" {
		t.Fatalf("ran = %v, want [lock]", *ran)
	}
	row, _ := app.getShortcut(1)
	if row.RunCount != 1 || row.LastRunAt == "" {
		t.Fatalf("执行过一次该计入启动次数：%+v", row)
	}
	// 执行失败：错误原样返回，也不计入启动次数。
	runSystemCommand = func(SystemCommand) error { return errors.New("系统拒绝") }
	if err := app.LaunchShortcut(2); err == nil || err.Error() != "系统拒绝" {
		t.Fatalf("err = %v, want 系统拒绝", err)
	}
	if row, _ = app.getShortcut(2); row.RunCount != 0 {
		t.Fatalf("失败的执行不该计入：%+v", row)
	}
	// 定义已经不在库里的命令（降级、手改数据库）：说清楚，不要当成找不到文件。
	app.db.Exec(`UPDATE shortcuts SET exe_path = 'sys:nope' WHERE id = 2`)
	if err := app.LaunchShortcut(2); err == nil || !strings.Contains(err.Error(), "已不再支持") {
		t.Fatalf("err = %v, want 已不再支持", err)
	}
}

func TestSystemCommandsAreGuardedEverywhere(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	if _, err := app.AddSystemCommands([]string{"lock"}); err != nil {
		t.Fatal(err)
	}
	// 目标检查：定义还在就能执行；不在了给出专门的提示。
	if check := checkShortcutTarget(Shortcut{SourceType: "system", ExePath: "sys:lock"}); !check.OK || check.Reason != "system" {
		t.Fatalf("check = %+v", check)
	}
	if check := checkShortcutTarget(Shortcut{SourceType: "system", ExePath: "sys:gone"}); check.OK || check.Reason != "unsupported" {
		t.Fatalf("check = %+v, want unsupported", check)
	}
	// 失效检测不看系统命令。
	report, err := app.GetBrokenShortcuts()
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 0 {
		t.Fatalf("系统命令不该被报成失效条目：%+v", report.Items)
	}
	// 目标不能改、不能管理员启动、没有文件位置、没有可复制的路径。
	if err := app.UpdateShortcutTarget(1, `C:\Windows\notepad.exe`, ""); err == nil {
		t.Fatal("系统命令的目标不该能改")
	}
	if err := app.LaunchShortcutAsAdmin(1); err == nil {
		t.Fatal("系统命令不该能管理员启动")
	}
	if err := app.OpenFileLocation(1); err == nil {
		t.Fatal("系统命令没有文件位置")
	}
	if _, err := app.GetShortcutTarget(1); err == nil {
		t.Fatal("系统命令没有可复制的目标路径")
	}
	// 手动添加也不收 sys: 写法：系统命令只能从命令库里加，保证执行方式由定义决定。
	if _, err := app.AddManualShortcut("假命令", "sys:lock", ""); err == nil || !strings.Contains(err.Error(), "添加系统命令") {
		t.Fatalf("err = %v", err)
	}
}

func TestSystemCommandsStayOutOfClassificationAndDedup(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	if _, err := app.AddSystemCommands([]string{"shutdown", "abort-shutdown", "settings-update", "taskmgr"}); err != nil {
		t.Fatal(err)
	}
	// 关机里有「工具」的英文 system……关键词规则会把它分到「系统工具」，这没问题；这里要保证它不被改到别的分类去。
	app.db.Exec(`UPDATE shortcuts SET category = '我的命令' WHERE id IN (1, 2)`)
	if _, err := app.AutoClassify(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		row, _ := app.getShortcut(id)
		if row.Category != "我的命令" {
			t.Fatalf("#%d 自动分类后变成 %q，系统命令不该参与", id, row.Category)
		}
	}
	// 关机 / 取消关机名字相近，但不是重复项。
	result, err := app.AnalyzeDuplicates(0.6)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range result.Groups {
		for _, item := range group.Items {
			if item.SourceType == "system" {
				t.Fatalf("系统命令不该进重复项：%+v", group)
			}
		}
	}
}

func TestImportSkipsUnknownSystemCommands(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	payload := exportPayload{
		Version:    appVersion,
		Shortcuts:  []ImportShortcut{{Name: "旧命令", ExePath: "sys:gone", SourceType: "system"}, {Name: "锁定", ExePath: "sys:lock", SourceType: "system", Aliases: "lock"}},
		Categories: []string{systemCommandCategory},
	}
	report, err := app.mergeImportPayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 1 || report.Skipped != 1 {
		t.Fatalf("report = %+v, want 1 added / 1 skipped", report)
	}
	names := shortcutNamesByQuery(t, app, "")
	if len(names) != 1 || names[0] != "锁定" {
		t.Fatalf("imported = %v, want [锁定]", names)
	}
}

func TestLooksLikeURI(t *testing.T) {
	yes := []string{"ms-settings:", "ms-settings:display", "ms-screenclip:", "mailto:a@b.c", "MS-SETTINGS:x", "x+y-z.1:abc", "  ms-settings:sound  "}
	// 盘符路径是文件，有所在目录；「协议:」的写法没有（shell: / sys: 也是同一种形态）。
	no := []string{"", "c", "c:", "c:" + `\Windows`, "c:/x", `C:\x\y.msc`, "1abc:x", "ms settings:x"}
	for _, target := range yes {
		if !looksLikeURI(target) {
			t.Fatalf("looksLikeURI(%q) 应当为真", target)
		}
	}
	for _, target := range no {
		if looksLikeURI(target) {
			t.Fatalf("looksLikeURI(%q) 应当为假", target)
		}
	}
}
