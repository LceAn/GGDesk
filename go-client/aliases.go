package main

import (
	"database/sql"
	"errors"
	"strings"
)

// aliasRankPenalty 是「别名命中」相对「名称命中」降的档数：名称命中的程度是 1~4，
// 别名命中的排在所有名称命中之后，但内部仍按同样的从准到模糊排列。
const aliasRankPenalty = 4

// maxAliasLength 限制一条快捷方式的别名总长度：别名会进拼音索引，太长只会拖慢搜索。
const maxAliasLength = 200

// UpdateShortcutAliases 设置一条快捷方式的搜索别名；留空表示清除。
// 别名和名称一起参与搜索：直接输入（wx、weixin）、拼音首字母和连写都认。
func (a *App) UpdateShortcutAliases(id int64, aliases string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	normalized, err := normalizeAliases(aliases)
	if err != nil {
		return err
	}
	result, err := a.db.Exec(`UPDATE shortcuts SET aliases = ? WHERE id = ?`, normalized, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// normalizeAliases 把用户输入的别名整理成落库的形式：逗号、分号、竖线、换行都当分隔符，
// 统一成单个空格分隔，去掉空项；超出长度上限时报错，而不是悄悄截断。
func normalizeAliases(aliases string) (string, error) {
	normalized := strings.Join(splitAliasWords(aliases), " ")
	if len([]rune(normalized)) > maxAliasLength {
		return "", errors.New("别名太长，请控制在 200 个字符以内")
	}
	return normalized, nil
}

// splitAliasWords 把别名按分隔符（逗号、分号、竖线、换行、空白）切成一个个词。
func splitAliasWords(aliases string) []string {
	return strings.FieldsFunc(aliases, func(r rune) bool {
		switch r {
		case ',', '，', ';', '；', '|', '\n', '\r', '\t', ' ':
			return true
		}
		return false
	})
}

// shortcutMatchRank 返回查询词命中一条快捷方式的程度（越小越靠前，0 表示不命中）。
// 先看名称；名称不命中再看别名，别名命中排在所有名称命中之后。
func shortcutMatchRank(s Shortcut, folded string) int {
	if rank := buildNameIndex(s.Name).matchRank(folded); rank > 0 {
		return rank
	}
	// 每个别名各自匹配，避免把两个无关的别名连成一个词。
	best := 0
	for _, alias := range splitAliasWords(s.Aliases) {
		if rank := buildNameIndex(alias).matchRank(folded); rank > 0 && (best == 0 || rank < best) {
			best = rank
		}
	}
	if best > 0 {
		return best + aliasRankPenalty
	}
	return 0
}
