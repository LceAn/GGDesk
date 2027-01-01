package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func scanFixture(t *testing.T) *App {
	t.Helper()
	a := newShortcutFixture(t)
	createCategoriesFixture(t, a, "默认")
	a.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Rules: defaultScanRules(), Lists: defaultScanLists()}, nil
	}
	return a
}

func TestScanRequiresWorkingSource(t *testing.T) {
	a := scanFixture(t)
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "App.exe"))
	for _, path := range []string{"", "  ", filepath.Join(root, "missing"), filepath.Join(root, "App.exe")} {
		if _, err := a.ScanPrograms(ScanOptions{CustomPath: path}); err == nil {
			t.Errorf("no source error for %q", path)
		}
	}
}

func TestScanExtensionMatching(t *testing.T) {
	for _, v := range []string{"exe", "*.exe", ".EXE", "lnk;EXE", "exe，lnk"} {
		rules := parseTargetExtensions(v)
		if !matchesExtension(rules, ".exe") || matchesExtension(rules, ".dll") || matchesExtension(rules, "") {
			t.Errorf("wrong match for %q", v)
		}
	}
}

func TestScanDirectoryIdentityAndPortableRoot(t *testing.T) {
	a := scanFixture(t)
	root := filepath.Join(t.TempDir(), "Portable")
	for _, s := range []string{"Alpha.exe", "Beta.exe", "Work/Editor/Editor.exe", "Work/Editor/EditorHelper.exe", "Home/Editor/Editor.exe", "Home/Editor/setup.exe", "node_modules/Ignore.exe", "x86/runtime.exe"} {
		mustWrite(t, filepath.Join(root, s))
	}
	results, err := a.ScanPrograms(ScanOptions{CustomPath: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("same name at different targets must coexist, got %d entries, want 4", len(results))
	}
	for _, r := range results {
		if !r.Selected || r.Status != "新增" || r.Name == "Portable" || strings.Contains(r.ExePath, "Helper") {
			t.Errorf("unexpected row: %+v", r)
		}
	}
	n, err := a.AddScanResults(results)
	if err != nil || n != 4 {
		t.Fatalf("insert=%d err=%v", n, err)
	}
	again, err := a.ScanPrograms(ScanOptions{CustomPath: root})
	if err != nil || len(again) != 4 {
		t.Fatal(err, len(again))
	}
	for _, r := range again {
		if r.Status != "已存在" || r.Selected {
			t.Error("wrong rescan status", r.Name)
		}
	}
}

func TestScanDoesNotRewriteExistingOrMergeLaunchProfiles(t *testing.T) {
	a := scanFixture(t)
	target := filepath.Join(t.TempDir(), "Browser.exe")
	input := []ScanResult{
		{Name: "工作", ExePath: target, Args: "--profile=Work", Category: "浏览器", Selected: true},
		{Name: "个人", ExePath: target, Args: "--profile=Personal", Category: "浏览器", Selected: true},
		{Name: "重复项", ExePath: strings.ToUpper(target), Args: "--profile=Work", Category: "多余分类", Selected: true},
	}
	n, err := a.AddScanResults(input)
	if err != nil || n != 2 {
		t.Errorf("first import: got %d, want 2: %v", n, err)
	}
	input[0].Name = "被覆盖"
	n, err = a.AddScanResults(input)
	if err != nil || n != 0 {
		t.Errorf("second import: got %d, want 0: %v", n, err)
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM shortcuts WHERE name IN ('工作','个人')").Scan(&count); err != nil || count != 2 {
		t.Errorf("lost profile names: %d %v", count, err)
	}
	if err := a.db.QueryRow("SELECT COUNT(*) FROM categories WHERE name='多余分类'").Scan(&count); err != nil || count != 0 {
		t.Error("created a category for a duplicate")
	}
}

func TestScanMoreThanThreeHundred(t *testing.T) {
	a := scanFixture(t)
	root := t.TempDir()
	for i := 0; i < 315; i++ {
		mustWrite(t, filepath.Join(root, fmt.Sprintf("App-%d", i), "Main.exe"))
	}
	items, err := a.ScanPrograms(ScanOptions{CustomPath: root})
	if err != nil || len(items) != 315 {
		t.Fatalf("discovered %d/315: %v", len(items), err)
	}
	items, err = a.ScanPrograms(ScanOptions{CustomPath: root, Limit: 7})
	if err != nil || len(items) != 7 {
		t.Fatalf("limit 7: got %d: %v", len(items), err)
	}
}

func TestScanCancelAndRestart(t *testing.T) {
	a := scanFixture(t)
	root := t.TempDir()
	for i := 0; i < 80; i++ {
		mustWrite(t, filepath.Join(root, fmt.Sprintf("App%d.exe", i)))
	}
	options := ScanOptions{CustomPath: root, RequestID: "test"}
	batches := 0
	var last ScanProgress
	a.scanEvent = func(name string, data any) {
		switch name {
		case scanEventName:
			last = data.(ScanProgress)
		case scanResultEventName:
			entries := data.(map[string]any)
			if entries["requestId"] != "test" {
				t.Error("wrong batch id")
			}
			batches += len(entries["items"].([]ScanResult))
			if _, err := a.ScanPrograms(options); err == nil {
				t.Fatal("concurrent scan allowed")
			}
			a.CancelScan()
		}
	}
	report, err := a.ScanProgramsReport(options)
	if err != nil || last.RequestID != "test" || !last.Done || !last.Cancelled || batches == 0 || batches >= 80 || batches != len(report.Items) || last.Found != batches {
		t.Fatalf("invalid partial results: progress=%+v batches=%d err=%v", last, batches, err)
	}
	a.scanEvent = nil
	fresh, err := a.ScanProgramsReport(options)
	if err != nil || !fresh.Progress.Done || fresh.Progress.Cancelled || fresh.Progress.Found != 80 {
		t.Fatalf("cancelled state leaked into next run: %v %v", fresh, err)
	}
}

func TestScanCategoryFollowsProgramAndLibrary(t *testing.T) {
	a := scanFixture(t)
	root := filepath.Join(t.TempDir(), "github", "git", "dev")
	file := filepath.Join(root, "Calc.exe")
	mustWrite(t, file)
	options := ScanOptions{CustomPath: " \"" + root + "\" "}
	items, err := a.ScanPrograms(options)
	if err != nil || len(items) != 1 || items[0].Category != "系统工具" {
		t.Fatalf("folder affected category: %+v, %v", items, err)
	}
	items[0].Category = "财务"
	if n, err := a.AddScanResults(items); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	items, err = a.ScanPrograms(options)
	if err != nil || len(items) != 1 || items[0].Category != "财务" || items[0].Selected {
		t.Fatalf("lost category: %+v %v", items, err)
	}
	if alt, err := a.ScanCandidate("备用", file); err != nil || alt.Category != "财务" || alt.Status != "已存在" {
		t.Fatal(alt, err)
	}
}

func TestScanPreferredExeOnlyWithinCandidates(t *testing.T) {
	a := scanFixture(t)
	root := t.TempDir()
	dir := filepath.Join(root, "Editor")
	main, alt := filepath.Join(dir, "Editor.exe"), filepath.Join(dir, "EditorHelper.exe")
	mustWrite(t, main)
	mustWrite(t, alt)
	options := ScanOptions{CustomPath: root, PreferredExes: map[string]string{dir: alt}}
	items, err := a.ScanPrograms(options)
	if err != nil || len(items) != 1 || items[0].ExePath != alt || !items[0].CanIgnoreDir {
		t.Fatal(items, err)
	}
	options.PreferredExes[dir] = filepath.Join(root, "other.exe")
	items, err = a.ScanPrograms(options)
	if err != nil || len(items) != 1 || items[0].ExePath != main {
		t.Fatal(items, err)
	}
}

func TestScanExcludesUninstallCommandsButKeepsRealApps(t *testing.T) {
	for _, tc := range []struct {
		exe, args string
		want      bool
	}{
		{"uninst.exe", "", true}, {"unins001.exe", "", true}, {"uninstall.exe", "", true},
		{"product.exe", "--uninstall", true}, {"msiexec.exe", "/X{demo}", true},
		{"GeekUninstaller.exe", "", false}, {"RevoUninstaller.exe", "", false},
		{"msiexec.exe", "/i TEST", false}, {"UninstallTool.exe", "", false},
	} {
		if isUninstallEntry(tc.exe, tc.args) != tc.want {
			t.Error(tc)
		}
	}
	a := scanFixture(t)
	root := t.TempDir()
	for _, file := range []string{"uninst.exe", "RevoUninstaller.exe", "PhotoEditorPortable2026.12.34/Editor.exe", "c421fc3f42914392a9bd97a782f79580/cache.exe"} {
		mustWrite(t, filepath.Join(root, file))
	}
	result, err := a.ScanPrograms(ScanOptions{CustomPath: root})
	if err != nil || len(result) != 2 {
		t.Fatal(result, err)
	}
	a.readSettings = func() (SettingsBundle, error) {
		rules := defaultScanRules()
		rules["exclude_uninstallers"] = "false"
		return SettingsBundle{Rules: rules, Lists: defaultScanLists()}, nil
	}
	result, err = a.ScanPrograms(ScanOptions{CustomPath: root})
	if err != nil || len(result) != 3 {
		t.Fatal(result, err)
	}
}
