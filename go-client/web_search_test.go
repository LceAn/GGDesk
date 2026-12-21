package main

import (
	"strings"
	"testing"
)

// 搜索模板：http / https 网址里带 {q}（或 {query}、{searchTerms}、%s）才算。
func TestSearchTemplateHelpers(t *testing.T) {
	for _, target := range []string{
		"https://www.bing.com/search?q={q}",
		"https://example.com/s?wd=%s",
		"https://example.com/?q={query}",
		"https://example.com/?q={searchTerms}",
		"http://x.test/?q={Q}",
	} {
		if !hasSearchTemplate(target) {
			t.Fatalf("hasSearchTemplate(%q) = false", target)
		}
	}
	for _, target := range []string{"", "https://example.com/", `C:\x\{q}.txt`, "ftp://x/{q}", "shell:AppsFolder\\x"} {
		if hasSearchTemplate(target) {
			t.Fatalf("hasSearchTemplate(%q) = true", target)
		}
	}
	if got := normalizeSearchTemplate("https://a.b/s?wd=%s&q={query}&t={searchTerms}"); got != "https://a.b/s?wd={q}&q={q}&t={q}" {
		t.Fatalf("normalizeSearchTemplate = %q", got)
	}
	if got := fillSearchTemplate("https://www.bing.com/search?q={q}", "微信 开发"); got != "https://www.bing.com/search?q=%E5%BE%AE%E4%BF%A1%20%E5%BC%80%E5%8F%91" {
		t.Fatalf("fillSearchTemplate = %q（空格要编码成 %%20，不是 +）", got)
	}
	if got := fillSearchTemplate("https://a.b/s?wd=%s", "a&b"); got != "https://a.b/s?wd=a%26b" {
		t.Fatalf("fillSearchTemplate = %q", got)
	}
	if got := fillSearchTemplate("https://a.b/s?q={q}", ""); got != "https://a.b/s?q=" {
		t.Fatalf("空的内容把占位符去掉：%q", got)
	}
}

// 关键字 = 别名里的每一项 + 不含空白的名称；都转小写、去重。
func TestSearchKeywords(t *testing.T) {
	cases := []struct {
		name, aliases string
		want          string
	}{
		{"GitHub 搜索", "gh; github", "gh github"},
		{"bilibili", "", "bilibili"},
		{"GitHub 搜索", "", ""},
		{"Bing", "bing BING", "bing"},
		{"淘宝", "tb tb", "tb 淘宝"},
		{"  ", "gh", "gh"},
	}
	for _, c := range cases {
		if got := strings.Join(searchKeywords(c.name, c.aliases), " "); got != c.want {
			t.Fatalf("searchKeywords(%q, %q) = %q, want %q", c.name, c.aliases, got, c.want)
		}
	}
}

// 关键字的检查：一个词、没有空白、只含字母数字中文 - _，统一小写。
func TestNormalizeSearchKeyword(t *testing.T) {
	for keyword, want := range map[string]string{
		"  GH ": "gh", "Bing": "bing", "淘宝": "淘宝", "zhi-hu_2": "zhi-hu_2", "bili": "bili",
	} {
		got, err := normalizeSearchKeyword(keyword)
		if err != nil || got != want {
			t.Fatalf("normalizeSearchKeyword(%q) = %q, %v, want %q", keyword, got, err, want)
		}
	}
	for _, keyword := range []string{"", "   ", "two words", "a\tb", "g h", "x/y", "关键词!", strings.Repeat("长", maxSearchKeywordLength+1)} {
		if _, err := normalizeSearchKeyword(keyword); err == nil {
			t.Fatalf("normalizeSearchKeyword(%q) 应当报错", keyword)
		}
	}
}

func webSearchFixture(t *testing.T) *App {
	t.Helper()
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app, "默认")
	return app
}

// 添加关键字搜索 = 一条网址带 {q} 的网页快捷方式，别名就是关键字；ListWebSearches 把有模板、有关键字的都列出来。
func TestAddWebSearchCreatesKeywordShortcut(t *testing.T) {
	app := webSearchFixture(t)

	created, err := app.AddWebSearch("", "GH", "https://github.com/search?q=%s")
	if err != nil {
		t.Fatalf("AddWebSearch: %v", err)
	}
	if created.SourceType != "url" || created.ExePath != "https://github.com/search?q={q}" || created.Aliases != "gh" {
		t.Fatalf("stored as %+v", created)
	}
	// 名称留空时用关键字当名称。
	if created.Name != "gh" {
		t.Fatalf("name = %q, want 关键字", created.Name)
	}
	if stored, err := app.getShortcut(created.ID); err != nil || stored.Category == "" {
		t.Fatalf("getShortcut = %+v, %v", stored, err)
	}

	named, err := app.AddWebSearch("GitHub 仓库", "gh2", "https://github.com/search?q={query}&type=repositories")
	if err != nil {
		t.Fatalf("AddWebSearch: %v", err)
	}
	if named.Name != "GitHub 仓库" || named.ExePath != "https://github.com/search?q={q}&type=repositories" {
		t.Fatalf("named = %+v", named)
	}
	// 普通的网页快捷方式（没有占位符）不算；用「添加快捷方式」加的带占位符的网址也算关键字搜索：
	// 名称是一个词的，名称就是关键字；名称是网址本身的（没起名）不算，要用别名。
	if _, err := app.AddManualShortcut("Example", "https://example.com/", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AddManualShortcut("文档站", "https://docs.example.com/search?q={q}", ""); err != nil {
		t.Fatal(err)
	}
	bare, err := app.AddManualShortcut("", "https://www.zhihu.com/search?type=content&q={q}", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.UpdateShortcutAliases(bare.ID, "zh zhihu"); err != nil {
		t.Fatal(err)
	}

	list, err := app.ListWebSearches()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, item := range list {
		lines = append(lines, item.Name+"="+strings.Join(item.Keywords, ",")+" "+item.URL)
	}
	want := []string{
		"gh=gh https://github.com/search?q={q}",
		"GitHub 仓库=gh2 https://github.com/search?q={q}&type=repositories",
		"文档站=文档站 https://docs.example.com/search?q={q}",
		"https://www.zhihu.com/search?type=content&q={q}=zh,zhihu https://www.zhihu.com/search?type=content&q={q}",
	}
	if len(lines) != len(want) {
		t.Fatalf("ListWebSearches = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("ListWebSearches[%d] = %q, want %q", i, lines[i], want[i])
		}
	}
}

// 添加关键字搜索的检查：网址要带占位符，关键字要合规、不能和已有的撞。
func TestAddWebSearchValidatesInput(t *testing.T) {
	app := webSearchFixture(t)

	for _, target := range []string{"", "https://github.com/search", "ftp://x/?q={q}", `C:\{q}`} {
		if _, err := app.AddWebSearch("x", "gh", target); err == nil || !strings.Contains(err.Error(), "{q}") {
			t.Fatalf("AddWebSearch(target %q) = %v, want 提示带 {q}", target, err)
		}
	}
	for _, keyword := range []string{"", " ", "two words", "x/y"} {
		if _, err := app.AddWebSearch("x", keyword, "https://github.com/search?q={q}"); err == nil {
			t.Fatalf("AddWebSearch(keyword %q) 应当报错", keyword)
		}
	}
	if _, err := app.AddWebSearch("x", "gh", "https://github.com/search?q={q}"); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := app.AddWebSearch("另一个", "GH", "https://example.com/s?q={q}"); err == nil || !strings.Contains(err.Error(), "gh") {
		t.Fatalf("撞关键字应当报错：%v", err)
	}
	// 同一个网址也不能加两遍（关键字不同也不行）。
	if _, err := app.AddWebSearch("y", "gh3", "https://github.com/search?q={q}"); err == nil || !strings.Contains(err.Error(), "已在快捷页") {
		t.Fatalf("同一个网址加了两次：%v", err)
	}
}

// 直接打开一条关键字搜索（点磁贴、按热键）：占位符去掉，打开的是这个网站的搜索页。
func TestLaunchShortcutFillsSearchTemplate(t *testing.T) {
	app := webSearchFixture(t)
	var launched []string
	original := launchTarget
	launchTarget = func(target, args string) error {
		launched = append(launched, target+"|"+args)
		return nil
	}
	t.Cleanup(func() { launchTarget = original })

	created, err := app.AddWebSearch("Bing 搜索", "bing", "https://www.bing.com/search?q=%s")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.LaunchShortcut(created.ID); err != nil {
		t.Fatalf("LaunchShortcut: %v", err)
	}
	if len(launched) != 1 || launched[0] != "https://www.bing.com/search?q=|" {
		t.Fatalf("launched = %q", launched)
	}
	after, err := app.getShortcut(created.ID)
	if err != nil || after.RunCount != 1 {
		t.Fatalf("after = %+v, %v", after, err)
	}
}
