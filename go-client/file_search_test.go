package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hitNames(hits []FileHit) []string {
	names := make([]string, 0, len(hits))
	for _, hit := range hits {
		names = append(names, hit.Name)
	}
	return names
}

// 文件搜索结果和搜索词的贴近程度：完全相等 > 开头 > 每个词都是某个词的开头 > 包含 > 每个词都出现 > 其余。
func TestFileHitScoreTiers(t *testing.T) {
	cases := []struct {
		name, query string
		tier        int
	}{
		{"README", "readme", 0},
		{"readme", "README", 0},
		{"readme.md", "readme", 1},
		{"annual-report-2024.xlsx", "an re", 2},
		{"年度总结 2024.docx", "年 2024", 2},
		{"notes readme.txt", "readme", 3},
		{"notes readme.txt", "otes eadme", 4},
		{"x.txt", "zzz", 5},
		{"x.txt", "", 5},
	}
	for _, c := range cases {
		folded := strings.ToLower(c.query)
		if got := fileHitScore(c.name, folded, strings.Fields(folded)).tier; got != c.tier {
			t.Fatalf("fileHitScore(%q, %q) = %d, want %d", c.name, c.query, got, c.tier)
		}
	}
}

// 排序：先按贴近程度，同一档里在 Everything 里打开过的在前，再是名字短的、路径浅的。
func TestRankFileHitsPrefersCloseNames(t *testing.T) {
	hits := []FileHit{
		{Name: "readme_long_old.txt", Path: `C:\a\b\c`},
		{Name: "my readme today.docx", Path: `C:\z`, RunCount: 3},
		{Name: "notes-readme.txt", Path: `C:\y`},
		{Name: "Readme.md", Path: `C:\proj`, RunCount: 9},
		{Name: "README", Path: `C:\x`, IsFolder: true},
	}
	want := []string{"README", "Readme.md", "readme_long_old.txt", "my readme today.docx", "notes-readme.txt"}
	if got := hitNames(rankFileHits(hits, "readme", 10)); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
	// 同样贴近、运行次数相同时：名字短的在前；名字一样长时路径浅的在前；
	// 一样深时 64 位系统上 System32 里的原生版本排在 SysWOW64 的 32 位副本前面。
	same := []FileHit{
		{Name: "calc.exe", Path: `C:\Windows\SysWOW64`},
		{Name: "calc.exe", Path: `C:\Windows\System32`},
		{Name: "plan-a.txt", Path: `C:\a\b\c\d`},
		{Name: "plan-b.txt", Path: `C:\a`},
		{Name: "plan-longer.txt", Path: `C:\`},
	}
	ranked := rankFileHits(same, "calc", 10)
	if len(ranked) != len(same) || ranked[0].Name != "calc.exe" || ranked[1].Name != "calc.exe" ||
		ranked[0].Path != `C:\Windows\System32` || ranked[1].Path != `C:\Windows\SysWOW64` {
		t.Fatalf("System32 应当排在 SysWOW64 前面：%+v", ranked[:min(2, len(ranked))])
	}
	if !inSysWOW64(`C:\Windows\SysWOW64\x.exe`) || !inSysWOW64(`D:\Win\SysWOW64`) || inSysWOW64(`C:\Windows\System32`) || inSysWOW64(`C:\SysWOW64Backup`) {
		t.Fatal("inSysWOW64 判断不对")
	}
	same = same[2:]
	want = []string{"plan-b.txt", "plan-a.txt", "plan-longer.txt"}
	if got := hitNames(rankFileHits(same, "plan", 10)); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if limited := rankFileHits(hits, "readme", 2); len(limited) != 2 || limited[0].Name != "README" {
		t.Fatalf("limit 没生效：%v", hitNames(limited))
	}
	if got := rankFileHits(hits, "nothing", 10); len(got) != len(hits) {
		t.Fatalf("都不贴近时也要把候选原样给出：%v", hitNames(got))
	}
	if got := rankFileHits(nil, "x", 5); len(got) != 0 {
		t.Fatalf("没有候选时应当返回空：%v", hitNames(got))
	}
}

// SearchFiles：空的搜索词不问后端；结果的条数按上限截取；后端不可用时把原因带回。
func TestSearchFilesLimitsAndErrors(t *testing.T) {
	original := searchFilesBackend
	t.Cleanup(func() { searchFilesBackend = original })
	app := &App{}

	asked := 0
	searchFilesBackend = func(query string, limit int) ([]FileHit, int, error) {
		asked++
		return nil, 0, errFileSearchUnavailable
	}
	result, err := app.SearchFiles("   ", 8)
	if err != nil || len(result.Items) != 0 || asked != 0 {
		t.Fatalf("空的搜索词不该问后端：result = %+v, err = %v, asked = %d", result, err, asked)
	}
	if _, err := app.SearchFiles("ggdesk", 8); err == nil || err.Error() != errFileSearchUnavailable.Error() {
		t.Fatalf("后端不可用的原因应当带回：%v", err)
	}

	hits := []FileHit{{Name: "x.txt", Full: "x"}}
	for i := 0; i < maxFileSearchResults+10; i++ {
		hits = append(hits, FileHit{Name: strings.Repeat("x", i+2) + ".txt", Full: "x"})
	}
	searchFilesBackend = func(query string, limit int) ([]FileHit, int, error) {
		return hits, len(hits), nil
	}
	result, err = app.SearchFiles("x", 500)
	if err != nil || len(result.Items) != maxFileSearchResults || result.Total != len(hits) {
		t.Fatalf("result = %+v (len %d), err = %v", result, len(result.Items), err)
	}
	if strings.Join(hitNames(result.Items[:3]), "|") != "x.txt|xx.txt|xxx.txt" {
		t.Fatalf("最贴近的应当排在最前：%v", hitNames(result.Items[:3]))
	}
}

// OpenPath 只认本机磁盘上还在的文件 / 文件夹，启动交给和快捷方式同一个落点。
func TestOpenPathOpensExistingPathsOnly(t *testing.T) {
	var launched []string
	original := launchTarget
	launchTarget = func(target, args string) error {
		launched = append(launched, target+"|"+args)
		return nil
	}
	t.Cleanup(func() { launchTarget = original })
	app := &App{}

	file := filepath.Join(t.TempDir(), "打开 我.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{file, filepath.Dir(file), "  " + file + "  "} {
		if err := app.OpenPath(target); err != nil {
			t.Fatalf("OpenPath(%q): %v", target, err)
		}
	}
	if len(launched) != 3 || launched[2] != file+"|" {
		t.Fatalf("launched = %q", launched)
	}
	for _, bad := range []string{"", "https://example.com/x", "ms-settings:display", "relative.txt"} {
		if err := app.OpenPath(bad); err == nil || err.Error() != "只能打开本机磁盘上的文件或文件夹" {
			t.Fatalf("OpenPath(%q) = %v", bad, err)
		}
	}
	missing := filepath.Join(t.TempDir(), "已经不在了.txt")
	if err := app.OpenPath(missing); err == nil || !strings.Contains(err.Error(), "已经不在了") {
		t.Fatalf("OpenPath(missing) = %v", err)
	}
	if len(launched) != 3 {
		t.Fatalf("不该启动的也启动了：%q", launched)
	}
}
