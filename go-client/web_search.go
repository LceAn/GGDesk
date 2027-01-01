package main

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 关键字搜索：网址里带着占位符的网页快捷方式。搜索框里输入「关键字 内容」，第一格就是「在这个网站里搜内容」
// （Flow Launcher 的 Web Searches、Listary 的关键字搜索都是这个用法）。
//
// 没有另外建表：它就是一条普通的网页快捷方式（source_type = "url"），网址里的 {q} 标出搜索内容放哪儿，
// 别名就是它的关键字。所以搜索、设热键、移动分类、导入导出都照旧；关键字 + 内容时才多出一个直达结果，
// 直接点这条快捷方式打开的是这个网站的搜索页（占位符去掉）。

// maxSearchTemplateLength 限制搜索网址的长度。
const maxSearchTemplateLength = 2000

// searchPlaceholderPattern 匹配搜索网址里的占位符：{q}，以及浏览器搜索插件里的写法 {query}、{searchTerms}、%s。
// %s 不是合法的百分号编码，正常网址里不会出现，可以放心当成占位符。
var searchPlaceholderPattern = regexp.MustCompile(`(?i)\{q\}|\{query\}|\{searchterms\}|%s`)

// normalizeSearchTemplate 把各种占位符写法统一成 {q}。
func normalizeSearchTemplate(target string) string {
	return searchPlaceholderPattern.ReplaceAllString(target, "{q}")
}

// hasSearchTemplate 判断一个目标是不是搜索模板：http / https 网址，并且带着占位符。
func hasSearchTemplate(target string) bool {
	return looksLikeURL(target) && searchPlaceholderPattern.MatchString(target)
}

// fillSearchTemplate 把搜索模板里的占位符换成搜索内容（URL 编码）。query 为空时占位符原样去掉。
func fillSearchTemplate(template, query string) string {
	return strings.ReplaceAll(normalizeSearchTemplate(template), "{q}", queryURLEscape(query))
}

// queryURLEscape 做搜索内容的 URL 编码：空格编码成 %20（和前端的 encodeURIComponent 一致，不是表单的 +）。
func queryURLEscape(query string) string {
	return strings.ReplaceAll(url.QueryEscape(query), "+", "%20")
}

// WebSearch 是一条「关键字搜索」：一个网站和它认的关键字。
type WebSearch struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"` // 全部小写：别名里的每一项，加上不含空白的名称
	URL      string   `json:"url"`      // 搜索模板，占位符已经统一成 {q}
}

// searchKeywords 返回一条网页快捷方式可以作为关键字匹配的词：别名里的每一项；名称本身不含空白时也算一个。
// 不带别名、名称里又有空白的（「GitHub 搜索」）没有关键字，只能按普通快捷方式搜到。
// 「添加快捷方式」加的网址如果没起名，名称就是网址本身，那不配当关键字。
func searchKeywords(name, aliases string) []string {
	keywords := []string{}
	seen := map[string]bool{}
	add := func(word string) {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" || seen[word] {
			return
		}
		seen[word] = true
		keywords = append(keywords, word)
	}
	for _, alias := range splitAliasWords(aliases) {
		add(alias)
	}
	if name = strings.TrimSpace(name); !strings.ContainsAny(name, " \t\r\n") && !looksLikeURL(name) {
		add(name)
	}
	return keywords
}

// ListWebSearches 列出全部关键字搜索，供搜索框匹配「关键字 内容」。
func (a *App) ListWebSearches() ([]WebSearch, error) {
	if !a.pluginActive("ggdesk.web") {
		return nil, errPluginInactive
	}
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	rows, err := a.db.Query(`SELECT id, name, exe_path, COALESCE(aliases, '') FROM shortcuts WHERE source_type = 'url'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WebSearch{}
	for rows.Next() {
		var id int64
		var name, target, aliases string
		if err := rows.Scan(&id, &name, &target, &aliases); err != nil {
			return nil, err
		}
		if !hasSearchTemplate(target) {
			continue
		}
		keywords := searchKeywords(name, aliases)
		if len(keywords) == 0 {
			continue
		}
		list = append(list, WebSearch{ID: id, Name: name, Keywords: keywords, URL: normalizeSearchTemplate(target)})
	}
	return list, rows.Err()
}

// maxSearchKeywordLength 限制关键字长度。
const maxSearchKeywordLength = 40

// normalizeSearchKeyword 检查并整理关键字：一个词（中间不能有空白），字母、数字、中文、- 和 _，统一转小写。
func normalizeSearchKeyword(keyword string) (string, error) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	length := utf8.RuneCountInString(keyword)
	if length == 0 {
		return "", errors.New("关键字不能为空")
	}
	if length > maxSearchKeywordLength {
		return "", fmt.Errorf("关键字太长，请控制在 %d 个字符以内", maxSearchKeywordLength)
	}
	for _, r := range keyword {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			continue
		}
		return "", errors.New("关键字只能包含字母、数字、中文、- 和 _，并且中间不能有空格")
	}
	return keyword, nil
}

// AddWebSearch 添加一条关键字搜索：一条网址带 {q} 的网页快捷方式，别名就是关键字。
// 名称留空时用关键字当名称。
func (a *App) AddWebSearch(name, keyword, target string) (Shortcut, error) {
	if !a.pluginActive("ggdesk.web") {
		return Shortcut{}, errPluginInactive
	}
	if err := a.ensureDB(); err != nil {
		return Shortcut{}, err
	}
	target = strings.TrimSpace(target)
	if !hasSearchTemplate(target) {
		return Shortcut{}, errors.New("网址要以 http:// 或 https:// 开头，并用 {q} 标出搜索内容的位置，例如 https://www.bing.com/search?q={q}")
	}
	if len(target) > maxSearchTemplateLength {
		return Shortcut{}, errors.New("网址太长")
	}
	target = normalizeSearchTemplate(target)
	keyword, err := normalizeSearchKeyword(keyword)
	if err != nil {
		return Shortcut{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = keyword
	}
	// 关键字不能和已有的关键字搜索撞车：撞了的话输入「关键字 内容」不知道该去哪个网站搜。
	existing, err := a.ListWebSearches()
	if err != nil {
		return Shortcut{}, err
	}
	for _, item := range existing {
		if slices.Contains(item.Keywords, keyword) {
			return Shortcut{}, fmt.Errorf("关键字“%s”已经被“%s”占用，换一个试试", keyword, item.Name)
		}
	}
	// 同一个网址不加第二遍（和「添加快捷方式」一样）。
	known, err := a.existingTargets()
	if err != nil {
		return Shortcut{}, err
	}
	if known[normalizeTarget(target)] {
		return Shortcut{}, errors.New("该网址已在快捷页中")
	}
	return a.insertManualShortcut(name, target, "", "url", keyword, "")
}

// insertManualShortcut 把一条手动指定的目标落库：名称留空时按目标取名，分类没指定时按关键词规则推荐。
// aliases 是这条的别名（关键字搜索用它存关键字），可以留空。
func (a *App) insertManualShortcut(name, exePath, lnkPath, sourceType, aliases, category string) (Shortcut, error) {
	if a.db == nil {
		return Shortcut{}, errors.New("数据库没有准备好")
	}
	base := firstNonEmpty(exePath, lnkPath)
	name = strings.TrimSpace(name)
	if name == "" {
		if sourceType == "url" {
			name = base
		} else {
			name = strings.TrimSuffix(filepath.Base(base), filepath.Ext(base))
		}
	}
	if len([]rune(name)) > 120 {
		return Shortcut{}, errors.New("名称不能超过 120 个字符")
	}
	category = cleanCategory(category)
	if category == "" || category == defaultCategory {
		if suggested := SuggestCategory(name, base, sourceType); suggested != "" {
			category = suggested
		} else {
			category = defaultCategory
		}
	}
	result, err := a.db.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, args, category, added_at, sort_order, aliases)
		VALUES (?, ?, ?, ?, '', ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts), ?)`,
		name, exePath, lnkPath, sourceType, category, time.Now().Format(time.RFC3339), aliases)
	if err != nil {
		return Shortcut{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Shortcut{}, err
	}
	if _, err := a.db.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
		return Shortcut{}, err
	}
	return a.getShortcut(id)
}
