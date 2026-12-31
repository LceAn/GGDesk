package main

import (
	"math"
	"sort"
	"strings"
	"time"
)

// 只使用已有的本机计数和最后启动时间。每隔两周权重减半，
// 对数压缩总次数，避免很久没开的旧应用长期占据首位。
func usageScore(s Shortcut, now time.Time) float64 {
	if s.RunCount <= 0 {
		return 0
	}
	last, err := time.ParseInLocation(time.DateTime, s.LastRunAt, now.Location())
	if err != nil {
		last, err = time.Parse(time.RFC3339, s.LastRunAt)
	}
	age := now.Sub(last)
	if err != nil || age < -5*time.Minute {
		// 旧库可能只有计数，或从别的时区导入了未来日期。
		return 1e-9
	}
	days := math.Max(0, age.Hours()/24)
	return math.Max(1e-8, math.Log2(1+float64(s.RunCount))*math.Exp2(-days/14))
}

// smartMatchRank 将明确的名称和别名放在前面，路径或分类只作兜底。
// 返回 0 表示不匹配。同一档里才比较置顶状态和习惯分。
func smartMatchRank(s Shortcut, query, folded string) int {
	if query == "" {
		return 1
	}
	name := strings.ToLower(s.Name)
	if name == query {
		return 1
	}
	aliases := splitAliasWords(s.Aliases)
	for _, alias := range aliases {
		if strings.EqualFold(alias, query) {
			return 2
		}
	}
	if strings.HasPrefix(name, query) {
		return 3
	}
	if strings.Contains(name, query) {
		return 4
	}
	for _, alias := range aliases {
		if strings.Contains(strings.ToLower(alias), query) {
			return 5
		}
	}
	if folded != "" {
		if rank := shortcutMatchRank(s, folded); rank > 0 {
			return 5 + rank
		}
	}
	if strings.Contains(strings.ToLower(s.ExePath), query) || strings.Contains(strings.ToLower(s.Category), query) {
		return 14
	}
	return 0
}

func literalMatch(s Shortcut, query string) bool {
	return strings.Contains(strings.ToLower(s.Name), query) ||
		strings.Contains(strings.ToLower(s.ExePath), query) ||
		strings.Contains(strings.ToLower(s.Category), query) ||
		strings.Contains(strings.ToLower(s.Aliases), query)
}

func filterAndRank(rows []Shortcut, query, folded string, smart bool, now time.Time) []Shortcut {
	// 已按用户选择的名称、添加时间、热度或手动顺序读出。
	// 普通搜索只对拼音补充项分档，直接命中保持原顺序。
	if !smart {
		var groups [1 + 2*aliasRankPenalty][]int
		count := 0
		for i, s := range rows {
			rank := 0
			if !literalMatch(s, query) {
				rank = shortcutMatchRank(s, folded)
				if rank == 0 {
					continue
				}
			}
			groups[rank] = append(groups[rank], i)
			count++
		}
		if len(groups[0]) == len(rows) {
			// 结果可能被调用方修改，不能泄露缓存底层切片。
			return append([]Shortcut{}, rows...)
		}
		result := make([]Shortcut, 0, count)
		for _, indices := range groups {
			for _, i := range indices {
				result = append(result, rows[i])
			}
		}
		return result
	}
	type match struct {
		index, rank int
		score       float64
	}
	matches := make([]match, 0, len(rows))
	for i, s := range rows {
		if rank := smartMatchRank(s, query, folded); rank > 0 {
			matches = append(matches, match{i, rank, usageScore(s, now)})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if rows[a.index].Pinned != rows[b.index].Pinned {
			return rows[a.index].Pinned
		}
		return a.score > b.score
	})
	result := make([]Shortcut, 0, len(matches))
	for _, m := range matches {
		result = append(result, rows[m.index])
	}
	return result
}
