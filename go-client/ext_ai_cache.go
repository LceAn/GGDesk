package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

const aiCacheLimit = 10000

func aiDigest(fields ...string) string {
	raw, _ := json.Marshal(fields)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// 分类集只看成员，不因界面调整顺序失效。密钥、路径、数据库编号不参与缓存。
func aiCacheScope(client *aiClient, preset, prompt string, categories []string) string {
	names := slices.Clone(categories)
	slices.Sort(names)
	return aiDigest(append([]string{client.endpoint, client.model, preset, aiSystemPrompt(names, prompt)}, names...)...)
}

func aiItemKey(item aiClassifyItem, category string) string {
	return aiDigest(item.Name, item.Program, category)
}

type aiClassifyGroup struct {
	item     aiClassifyItem
	targets  []Shortcut
	category string
}

// 一次查出本轮可用的记录。原分类和上次应用后的分类共用一条记录，第三种分类仍需重新判断。
func (a *App) aiCachedCategories(scope string, allowed map[string]bool) (map[string]string, error) {
	rows, err := a.db.Query("SELECT input, settled, category FROM ext_ai_cache WHERE scope = ? ORDER BY rowid", scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cache := make(map[string]string)
	for rows.Next() {
		var input, settled, category string
		if err := rows.Scan(&input, &settled, &category); err != nil {
			return nil, err
		}
		if allowed[category] {
			cache[input], cache[settled] = category, category
		}
	}
	return cache, rows.Err()
}

func groupAIShortcuts(shortcuts []Shortcut, cache map[string]string) (hits, pending []aiClassifyGroup) {
	byInput := make(map[string]int)
	for _, s := range shortcuts {
		item := aiClassifyItem{ID: s.ID, Name: s.Name, Program: aiProgramLabel(s), Category: s.Category}
		key := aiItemKey(item, item.Category)
		if category, ok := cache[key]; ok {
			hits = append(hits, aiClassifyGroup{item: item, targets: []Shortcut{s}, category: category})
		} else if index, ok := byInput[key]; ok {
			pending[index].targets = append(pending[index].targets, s)
		} else {
			byInput[key] = len(pending)
			pending = append(pending, aiClassifyGroup{item: item, targets: []Shortcut{s}})
		}
	}
	return hits, pending
}

// 按批提交，网络等待期间不占用数据库。已改名、手动改类、移除或更换目标的项不覆盖。
func (a *App) applyAIClassifications(groups []aiClassifyGroup, scope string) (int, error) {
	if len(groups) == 0 {
		return 0, nil
	}
	if !a.pluginActive("ggdesk.ai") {
		return 0, errPluginInactive
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	changed := 0
	for _, group := range groups {
		item, category := group.item, group.category
		if category == "" {
			continue
		}
		if scope != "" {
			_, err = tx.Exec(`INSERT OR REPLACE INTO ext_ai_cache (scope, input, settled, category)
				VALUES (?, ?, ?, ?)`, scope, aiItemKey(item, item.Category), aiItemKey(item, category), category)
			if err != nil {
				return 0, err
			}
		}
		if category == item.Category {
			continue
		}
		for _, s := range group.targets {
			result, err := tx.Exec(`UPDATE shortcuts SET category = ?
				WHERE id = ? AND deleted_at IS NULL AND name = ?
				AND COALESCE(exe_path, '') = ? AND COALESCE(lnk_path, '') = ?
				AND COALESCE(category, '默认') = ?
				AND (? = '默认' OR EXISTS (SELECT 1 FROM categories WHERE name = ?))`,
				category, s.ID, s.Name, s.ExePath, s.LnkPath, s.Category, category, category)
			if err != nil {
				return 0, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return 0, err
			}
			changed += int(n)
		}
	}
	if scope != "" {
		if _, err := tx.Exec(`DELETE FROM ext_ai_cache WHERE rowid <=
			(SELECT rowid FROM ext_ai_cache ORDER BY rowid DESC LIMIT 1 OFFSET ?)`, aiCacheLimit); err != nil {
			return 0, err
		}
	}
	if !a.pluginActive("ggdesk.ai") {
		return 0, errPluginInactive
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return changed, nil
}
