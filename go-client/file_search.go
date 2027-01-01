package main

import (
	"errors"
	"os"
	"sort"
	"strings"
	"unicode"
)

// 文件搜索：快捷页里找不到的东西，多半是个文件。按名字找文件交给 Everything（voidtools）的索引，毫秒级出结果。
// Everything 没有在运行时这一项就不可用：界面上安静地退回原来的行为，不弹错误。

var errFileSearchUnavailable = errors.New("文件搜索不可用")

// FileHit 是文件搜索结果里的一项。
type FileHit struct {
	Name     string `json:"name"`
	Path     string `json:"path"` // 所在文件夹；磁盘根（C:）是空串
	Full     string `json:"full"` // 完整路径
	IsFolder bool   `json:"isFolder"`
	IsDrive  bool   `json:"isDrive"`

	RunCount uint32 `json:"-"` // 在 Everything 里被打开过的次数（排序用）
	Modified uint64 `json:"-"` // 最后修改时间（FILETIME，排序用）
}

// FileSearchResult 是一次文件搜索的结果：排好序的前几项，加上一共匹配到多少。
type FileSearchResult struct {
	Items []FileHit `json:"items"`
	Total int       `json:"total"`
}

const (
	// maxFileSearchResults 是一次最多返回给界面的条数：启动页一屏放得下、看过来也不费劲。
	maxFileSearchResults = 24
	// fileSearchCandidates 是向 Everything 要的候选数：它默认按名称升序给，要得多一些才排得出更贴近的。
	fileSearchCandidates = 500
)

// searchFilesBackend 按名字查索引，返回候选（至多 limit 个）和一共匹配到多少；不可用时返回错误。
// Windows 上是 Everything；别的平台没有实现。
var searchFilesBackend = func(query string, limit int) ([]FileHit, int, error) {
	return nil, 0, errFileSearchUnavailable
}

// SearchFiles 按文件名查找，返回最贴近搜索词的前几项。Everything 没有在运行、版本太旧、权限不同连不上时返回错误。
func (a *App) SearchFiles(query string, limit int) (FileSearchResult, error) {
	if !a.pluginActive("ggdesk.files") {
		return FileSearchResult{}, errPluginInactive
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return FileSearchResult{Items: []FileHit{}}, nil
	}
	limit = max(1, min(limit, maxFileSearchResults))
	hits, total, err := searchFilesBackend(query, fileSearchCandidates)
	if err != nil {
		return FileSearchResult{}, err
	}
	return FileSearchResult{Items: rankFileHits(hits, query, limit), Total: total}, nil
}

// OpenPath 打开文件搜索结果里的一个文件或文件夹：和在资源管理器里双击一样（文件用默认程序打开，
// 文件夹在资源管理器里打开）。只认本机磁盘和网络共享上的路径。
func (a *App) OpenPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" || !looksLikeFilesystemPath(path) || looksLikeURL(path) || looksLikeURI(path) {
		return errors.New("只能打开本机磁盘上的文件或文件夹")
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("文件已经不在了（可能刚被移动、重命名或删除），请重新搜索")
	}
	return launchTarget(path, "")
}

// fileHitRank 是一个候选和搜索词的贴近程度：tier 越小越贴近。
type fileHitRank struct {
	tier    int
	nameLen int
}

// rankFileHits 给候选排序并截取前 limit 个。Everything 按名称升序给结果，对启动器没有意义
// （搜 readme 的前几百个全在系统目录里按字母排）；这里按「名字有多贴近搜索词」排：
//   - 完全相等；
//   - 以搜索词开头；
//   - 搜索词的每个词都是名称里某个词的开头（an re 找到 annual-report）；
//   - 名称里包含搜索词；
//   - 搜索词的每个词都出现在名称里；
//   - 其余（只在路径里匹配到的）。
//
// 同一档里在 Everything 里打开过的排前面（运行次数多的），再是名字短的、路径浅的，最后按路径。
// inSysWOW64 判断路径是不是落在 SysWOW64 里（32 位兼容副本所在的目录）：64 位系统上同名文件
// System32 里的是原生版本，排在它前面。
func inSysWOW64(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, `\syswow64`) || strings.Contains(lower, `\syswow64\`)
}

func rankFileHits(hits []FileHit, query string, limit int) []FileHit {
	folded := strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(folded)
	type scored struct {
		hit   FileHit
		rank  fileHitRank
		depth int
		wow64 bool // 在 SysWOW64 里：同样的名次往后排
	}
	ranked := make([]scored, 0, len(hits))
	for _, hit := range hits {
		ranked = append(ranked, scored{
			hit:   hit,
			rank:  fileHitScore(hit.Name, folded, words),
			depth: strings.Count(hit.Path, `\`) + strings.Count(hit.Path, "/"),
			wow64: inSysWOW64(hit.Path),
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.rank.tier != b.rank.tier {
			return a.rank.tier < b.rank.tier
		}
		if a.hit.RunCount != b.hit.RunCount {
			return a.hit.RunCount > b.hit.RunCount
		}
		if a.rank.nameLen != b.rank.nameLen {
			return a.rank.nameLen < b.rank.nameLen
		}
		if a.depth != b.depth {
			return a.depth < b.depth
		}
		if a.wow64 != b.wow64 {
			return !a.wow64
		}
		return a.hit.Full < b.hit.Full
	})
	result := make([]FileHit, 0, min(limit, len(ranked)))
	for _, item := range ranked {
		if len(result) >= limit {
			break
		}
		result = append(result, item.hit)
	}
	return result
}

// fileHitScore 算一个文件名和搜索词贴近到哪一档（见 rankFileHits）。
func fileHitScore(name, folded string, words []string) fileHitRank {
	lower := strings.ToLower(name)
	if folded == "" {
		return fileHitRank{tier: 5, nameLen: len(lower)}
	}
	switch {
	case lower == folded:
		return fileHitRank{tier: 0, nameLen: len(lower)}
	case strings.HasPrefix(lower, folded):
		return fileHitRank{tier: 1, nameLen: len(lower)}
	}
	// 名称按非字母数字切段：annual-report-2024 → [annual report 2024]。
	parts := nameWords(lower)
	if len(words) > 1 && everyWordMatches(words, parts, strings.HasPrefix) {
		return fileHitRank{tier: 2, nameLen: len(lower)}
	}
	if strings.Contains(lower, folded) {
		return fileHitRank{tier: 3, nameLen: len(lower)}
	}
	if len(words) > 1 && everyWordMatches(words, parts, strings.Contains) {
		return fileHitRank{tier: 4, nameLen: len(lower)}
	}
	return fileHitRank{tier: 5, nameLen: len(lower)}
}

// nameWords 把名称按非字母数字切成小写的词。
func nameWords(lower string) []string {
	return strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// everyWordMatches 判断搜索词的每一个词是否都能在名称的词里找到一个满足 match 的。
func everyWordMatches(words, parts []string, match func(part, word string) bool) bool {
	if len(parts) == 0 {
		return false
	}
	for _, word := range words {
		found := false
		for _, part := range parts {
			if match(part, word) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
