package main

import (
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
)

// nameIndex 是一条快捷方式名称的几种可检索写法，供「连写 / 拼音」搜索使用：
// 启动页打字不经过输入法，中文名只能靠拼音命中（wx / weixin → 微信），
// 英文名也顺手支持去掉空格的连写（gitbash → Git Bash）。
type nameIndex struct {
	squashed string   // 只留字母和数字并转小写：Visual Studio Code → visualstudiocode
	acronym  string   // 各英文单词首字母：Visual Studio Code → vsc
	full     []string // 全拼连写，含多音字组合：网易云音乐 → wangyiyunyinyue
	initials []string // 拼音首字母连写：网易云音乐 → wyyy
}

// maxPinyinVariants 限制多音字组合的数量，长名字不会指数爆炸。
const maxPinyinVariants = 16

// 连写匹配的最短长度：再短的话子序列匹配几乎命中所有名字。
const minSubsequenceQuery = 4

// nameIndexCache 按名称缓存索引；名称总共几十到几百个，重命名后旧条目留着也无妨。
var nameIndexCache sync.Map

func buildNameIndex(name string) nameIndex {
	if cached, ok := nameIndexCache.Load(name); ok {
		return cached.(nameIndex)
	}
	index := buildNameIndexUncached(name)
	nameIndexCache.Store(name, index)
	return index
}

func buildNameIndexUncached(name string) nameIndex {
	index := nameIndex{full: []string{""}, initials: []string{""}}
	args := pinyin.NewArgs()
	args.Heteronym = true
	wordBoundary := true
	var squashed, acronym strings.Builder
	for _, r := range name {
		switch {
		case unicode.Is(unicode.Han, r):
			readings := pinyin.SinglePinyin(r, args)
			if len(readings) == 0 {
				readings = []string{""}
			}
			leads := make([]string, 0, len(readings))
			for _, reading := range readings {
				leads = append(leads, reading[:1])
			}
			index.full = extendVariants(index.full, readings)
			index.initials = extendVariants(index.initials, leads)
			wordBoundary = true
		case r < utf8.RuneSelf && isSearchAlnum(byte(r)):
			char := lowerSearchByte(byte(r))
			squashed.WriteByte(char)
			if wordBoundary && isSearchLetter(char) {
				acronym.WriteByte(char)
			}
			wordBoundary = false
			index.full = extendVariants(index.full, []string{string(char)})
			index.initials = extendVariants(index.initials, []string{string(char)})
		default:
			// 空格、标点、符号都算词边界，本身不参与匹配。
			wordBoundary = true
		}
	}
	index.squashed = squashed.String()
	index.acronym = acronym.String()
	return index
}

// extendVariants 把每个已有组合接上新的读音选项，总数封顶。
func extendVariants(base, options []string) []string {
	next := make([]string, 0, len(base)*len(options))
	for _, prefix := range base {
		for _, option := range options {
			next = append(next, prefix+option)
			if len(next) >= maxPinyinVariants {
				return next
			}
		}
	}
	return next
}

func isSearchAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isSearchLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func lowerSearchByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// foldSearchQuery 把输入折成可比较的形式：转小写、去掉空格。只认字母和数字，
// 含其它字符（比如直接用输入法打出来的中文）时返回空，表示不走连写 / 拼音匹配。
func foldSearchQuery(query string) string {
	if query == "" {
		return ""
	}
	var folded strings.Builder
	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case c == ' ' || c == '\t':
		case isSearchAlnum(c):
			folded.WriteByte(lowerSearchByte(c))
		default:
			return ""
		}
	}
	return folded.String()
}

// matchRank 返回连写 / 拼音查询词命中名称的程度，数字越小越靠前，0 表示不命中。
//   - 1：去空格写法或全拼以查询词开头（gitbash、weix）
//   - 2：英文单词首字母或拼音首字母以查询词开头（vsc、wx）
//   - 3：以上任意写法包含查询词
//   - 4：查询词是去空格写法的子序列（vscode → Visual Studio Code）
func (index nameIndex) matchRank(query string) int {
	switch {
	case strings.HasPrefix(index.squashed, query), hasPrefix(index.full, query):
		return 1
	case strings.HasPrefix(index.acronym, query), hasPrefix(index.initials, query):
		return 2
	case strings.Contains(index.squashed, query), hasContains(index.full, query), hasContains(index.initials, query):
		return 3
	case len(query) >= minSubsequenceQuery && isSubsequence(query, index.squashed):
		return 4
	}
	return 0
}

func hasPrefix(variants []string, query string) bool {
	for _, variant := range variants {
		if strings.HasPrefix(variant, query) {
			return true
		}
	}
	return false
}

func hasContains(variants []string, query string) bool {
	for _, variant := range variants {
		if strings.Contains(variant, query) {
			return true
		}
	}
	return false
}

// isSubsequence 判断 query 的字符是否按顺序出现在 target 中（不要求连续）。
func isSubsequence(query, target string) bool {
	if len(query) > len(target) {
		return false
	}
	at := 0
	for i := 0; i < len(target) && at < len(query); i++ {
		if target[i] == query[at] {
			at++
		}
	}
	return at == len(query)
}

// rankedShortcut 是一条连写 / 拼音命中的结果及其命中程度。
type rankedShortcut struct {
	rank     int
	shortcut Shortcut
}

// sortRanked 按命中程度稳定排序，同级别保持原有的排序方式。
func sortRanked(items []rankedShortcut) {
	sort.SliceStable(items, func(i, j int) bool { return items[i].rank < items[j].rank })
}
