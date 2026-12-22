package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// resetAppListCache 把包级缓存里的应用列表摘出去、测试完放回，免得别的测试留下的列表串进判断。
func resetAppListCache(t *testing.T) {
	t.Helper()
	appListMu.Lock()
	ids, known, at := appListIDs, appListKnown, appListAt
	appListIDs, appListKnown, appListAt = nil, false, time.Time{}
	appListMu.Unlock()
	t.Cleanup(func() {
		appListMu.Lock()
		appListIDs, appListKnown, appListAt = ids, known, at
		appListMu.Unlock()
	})
}

// stubLiveAppIDs 把「应用列表里现存的条目」换成测试给的集合，测试结束后还原。
func stubLiveAppIDs(t *testing.T, ids map[string]bool, known bool) {
	t.Helper()
	original := liveAppIDs
	liveAppIDs = func() (map[string]bool, bool) { return ids, known }
	t.Cleanup(func() { liveAppIDs = original })
}

func TestAppsFolderID(t *testing.T) {
	cases := []struct {
		shortcut Shortcut
		want     string
	}{
		{Shortcut{ExePath: "x", Args: `shell:AppsFolder\Microsoft.WindowsExplorer`}, "Microsoft.WindowsExplorer"},
		{Shortcut{ExePath: `shell:appsfolder\com.squirrel.Discord.Discord`}, "com.squirrel.Discord.Discord"},
		{Shortcut{ExePath: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"}, "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"},
		// 文件路径和网址不是列表 ID：前者交给文件校验，后者无从校验。
		{Shortcut{ExePath: `C:\Tools\app.exe`, Args: `shell:AppsFolder\C:\Tools\app.exe`}, `C:\Tools\app.exe`},
		{Shortcut{ExePath: `C:\Tools\app.exe`}, ""},
		{Shortcut{ExePath: "https://example.com/"}, ""},
		{Shortcut{ExePath: "  ", Args: ""}, ""},
	}
	for _, tc := range cases {
		if got := appsFolderID(tc.shortcut); got != tc.want {
			t.Fatalf("appsFolderID(%+v) = %q, want %q", tc.shortcut, got, tc.want)
		}
	}
}

func TestAppListFileTarget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := appListFileTarget(file); !ok || got != file {
		t.Fatalf("存在的文件应直接返回路径，得到 %q %v", got, ok)
	}
	for _, target := range []string{
		filepath.Join(dir, "missing.exe"), // 文件已丢失
		dir,                               // 目录不是可启动的文件
		"Microsoft.WindowsExplorer",       // 应用包 ID
		`{00000000-0000-0000-0000-000000000000}\x.exe`, // 查不到的文件夹 GUID
		"",
	} {
		if got, ok := appListFileTarget(target); ok {
			t.Fatalf("%q 不应解析成可启动的文件，得到 %q", target, got)
		}
	}
}

func TestAppsFolderEntryAlive(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{"Microsoft.WindowsExplorer": true}
	if !appsFolderEntryAlive("Microsoft.WindowsExplorer", live, true) {
		t.Fatal("还在列表里的条目应判定为有效")
	}
	if appsFolderEntryAlive("Gone.App", live, true) {
		t.Fatal("列表里已经没有的应用包 ID 应判定为失效")
	}
	if !appsFolderEntryAlive(file, live, true) {
		t.Fatal("列表里没有但文件还在的条目应判定为有效（启动时直接打开文件）")
	}
	if !appsFolderEntryAlive("Gone.App", nil, false) {
		t.Fatal("拿不到列表时不应把任何条目判成失效")
	}
}

// 从应用列表扫进来的条目：应用卸载后列表里找不到它，失效检测应该能找出来。
func TestGetBrokenShortcutsFlagsRemovedAppListEntries(t *testing.T) {
	app := newShortcutFixture(t)
	stubLiveAppIDs(t, map[string]bool{"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App": true}, true)
	insertShortcut(t, app, 1, "计算器", "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", "uwp", 1)
	insertShortcut(t, app, 2, "Cortana", "Microsoft.549981C3F5F10_8wekyb3d8bbwe!App", "uwp", 2)

	// 开始菜单入口被挪走、程序文件还在的条目：列表里没有，但不算失效。
	file := filepath.Join(t.TempDir(), "tool.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, app, 3, "WinRAR", file, "uwp", 3)
	if _, err := app.db.Exec(`UPDATE shortcuts SET args = ? WHERE id = 3`, `shell:AppsFolder\`+file); err != nil {
		t.Fatal(err)
	}

	report, err := app.GetBrokenShortcuts()
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 1 || report.Gone != 1 || len(report.Items) != 1 || report.Items[0].Name != "Cortana" {
		t.Fatalf("report = %+v", report)
	}
}

// 拿不到应用列表（枚举失败 / 非 Windows）时不能把条目全判成失效，否则一键清理会删光所有应用。
func TestGetBrokenShortcutsKeepsAppListEntriesWhenListUnavailable(t *testing.T) {
	app := newShortcutFixture(t)
	stubLiveAppIDs(t, nil, false)
	insertShortcut(t, app, 1, "计算器", "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", "uwp", 1)
	insertShortcut(t, app, 2, "Cortana", "Microsoft.549981C3F5F10_8wekyb3d8bbwe!App", "uwp", 2)
	report, err := app.GetBrokenShortcuts()
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 0 || report.Gone != 0 {
		t.Fatalf("拿不到列表时不应报告失效，得到 %+v", report)
	}
}

// 启动前的拦截：列表里没有的条目判为已不存在；文件还在的不算；拿不到列表时什么都不拦。
func TestAppListEntryGone(t *testing.T) {
	resetAppListCache(t)
	file := filepath.Join(t.TempDir(), "tool.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	stubLiveAppIDs(t, map[string]bool{"Live.App": true}, true)
	if appListEntryGone("Live.App") {
		t.Fatal("还在列表里的条目不应被拦")
	}
	if appListEntryGone(file) {
		t.Fatal("列表里没有但文件还在的条目不应被拦")
	}
	if !appListEntryGone("Gone.App") {
		t.Fatal("列表里已经没有的条目应判为已不存在")
	}
	stubLiveAppIDs(t, nil, false)
	if appListEntryGone("Gone.App") {
		t.Fatal("拿不到列表时不应拦任何条目")
	}
}

// 缓存里有的条目必须直接放行，哪怕缓存已经过期：启动路径上不能等一两秒的枚举。
func TestAppListEntryGoneLetsCachedEntriesThroughWithoutEnumerating(t *testing.T) {
	resetAppListCache(t)
	appListMu.Lock()
	appListIDs, appListKnown, appListAt = map[string]bool{"Live.App": true}, true, time.Now().Add(-time.Hour)
	appListMu.Unlock()
	original := liveAppIDs
	liveAppIDs = func() (map[string]bool, bool) {
		t.Fatal("缓存里有的条目触发了枚举")
		return nil, false
	}
	t.Cleanup(func() { liveAppIDs = original })
	if appListEntryGone("Live.App") {
		t.Fatal("缓存里有的条目被拦了")
	}
}

func TestAppListLaunchArgs(t *testing.T) {
	const prefix = `shell:AppsFolder\`
	cases := []struct{ exePath, args, want string }{
		{"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", prefix + "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", prefix + "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"},
		// 行里没存 args（导入的残缺数据）：按条目 ID 现拼，不能掉到「把 ID 当文件路径启动」那条死路上。
		{"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", "", prefix + "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"},
		{"  Microsoft.WindowsExplorer  ", "  ", prefix + "Microsoft.WindowsExplorer"},
		{"", prefix + "Microsoft.WindowsExplorer", prefix + "Microsoft.WindowsExplorer"},
		{"", "", ""},
	}
	for _, tc := range cases {
		if got := appListLaunchArgs(tc.exePath, tc.args); got != tc.want {
			t.Fatalf("appListLaunchArgs(%q, %q) = %q, want %q", tc.exePath, tc.args, got, tc.want)
		}
	}
}

func TestCheckShortcutTarget(t *testing.T) {
	resetAppListCache(t)
	file := filepath.Join(t.TempDir(), "tool.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("GGDESK_TARGET_DIR", dir)
	stubLiveAppIDs(t, map[string]bool{"Live.App": true}, true)
	cases := []struct {
		name     string
		shortcut Shortcut
		ok       bool
		reason   string
		// windowsOnly：靠 Windows 自己展开 %变量%（App Paths 里的 REG_EXPAND_SZ），别的平台原样返回、不展开。
		windowsOnly bool
	}{
		{"文件还在", Shortcut{ExePath: file}, true, "file", false},
		{"文件丢了", Shortcut{ExePath: file + ".missing"}, false, "missing", false},
		{"只有 lnk 路径", Shortcut{LnkPath: file}, true, "file", false},
		{"连路径都没有", Shortcut{}, false, "missing", false},
		{"文件夹条目", Shortcut{ExePath: dir, SourceType: "folder"}, true, "file", false},
		{"非文件夹条目却指向目录", Shortcut{ExePath: dir}, false, "missing", false},
		{"环境变量路径展开后存在", Shortcut{ExePath: `%GGDESK_TARGET_DIR%`, SourceType: "folder"}, true, "file", true},
		{"环境变量路径展开后仍不存在", Shortcut{ExePath: `%GGDESK_TARGET_DIR%\nope.exe`}, false, "missing", false},
		{"网页地址不校验", Shortcut{ExePath: "https://example.com/", SourceType: "url"}, true, "url", false},
		{"应用列表里的条目还在", Shortcut{ExePath: "Live.App", SourceType: "uwp"}, true, "app", false},
		{"应用列表里的入口没了", Shortcut{ExePath: "Gone.App", Args: `shell:AppsFolder\Gone.App`, SourceType: "uwp"}, false, "gone", false},
		{"应用列表条目其实是文件", Shortcut{ExePath: file, SourceType: "uwp"}, true, "file", false},
	}
	for _, tc := range cases {
		if tc.windowsOnly && runtime.GOOS != "windows" {
			continue
		}
		got := checkShortcutTarget(tc.shortcut)
		if got.OK != tc.ok || got.Reason != tc.reason {
			t.Errorf("%s: checkShortcutTarget = %+v, want ok=%v reason=%s", tc.name, got, tc.ok, tc.reason)
		}
	}
	stubLiveAppIDs(t, nil, false)
	if got := checkShortcutTarget(Shortcut{ExePath: "Gone.App", SourceType: "uwp"}); !got.OK {
		t.Fatalf("拿不到应用列表时不应拦，得到 %+v", got)
	}
}

// 启动失效的应用列表条目：要在交给资源管理器之前拦下（它只会白弹一个窗口），
// 也不计入启动次数。行里没存 args 时同样要走这条路。
func TestLaunchShortcutRefusesGoneAppListEntry(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 有应用列表启动路径")
	}
	resetAppListCache(t)
	app := newShortcutFixture(t)
	stubLiveAppIDs(t, map[string]bool{"Live.App": true}, true)
	// 入库时 args 就是空的：启动参数得按条目 ID 现拼，再走应用列表的拦截。
	insertShortcut(t, app, 1, "Cortana", "Gone.App", "uwp", 1)
	const id = int64(1)

	err := app.LaunchShortcut(id)
	if err == nil || !strings.Contains(err.Error(), "应用入口已不存在") {
		t.Fatalf("应报应用入口已不存在，得到 %v", err)
	}
	var runCount int
	if err := app.db.QueryRow(`SELECT COALESCE(run_count, 0) FROM shortcuts WHERE id = ?`, id).Scan(&runCount); err != nil {
		t.Fatal(err)
	}
	if runCount != 0 {
		t.Fatalf("启动被拦下后不应计入启动次数，得到 %d", runCount)
	}
	if target, err := app.GetShortcutTarget(id); err != nil || !strings.EqualFold(target, `shell:AppsFolder\Gone.App`) {
		t.Fatalf("复制目标应按条目 ID 补出参数，得到 %q %v", target, err)
	}
}
