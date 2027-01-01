package main

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

type CollectionItem struct {
	Shortcut Shortcut `json:"shortcut"`
	Folder   string   `json:"folder"`
	TagIDs   []string `json:"tagIDs"`
}

type ShortcutCollections struct {
	Tags  []CollectionTag  `json:"tags"`
	Items []CollectionItem `json:"items"`
}

// 只解析库里已有的路径，不扫描目录、不解析 .lnk，也不将协议或应用 ID 当成文件夹。
func collectionFolder(s Shortcut) string {
	switch s.SourceType {
	case "system", "url", "desktop_shell":
		return ""
	}
	for _, path := range []string{s.ExePath, s.LnkPath} {
		path = strings.TrimSpace(path)
		if expanded, err := expandTargetPath(path); err == nil && filepath.IsAbs(expanded) {
			return filepath.Dir(filepath.Clean(expanded))
		}
	}
	return ""
}

// 在同一事务中读取快捷方式和标签，避免分两次请求读到不同的数据库快照。
func collectionShortcuts(tx *sql.Tx, filter string, args ...any) ([]Shortcut, error) {
	rows, err := tx.Query(shortcutSelect+" WHERE deleted_at IS NULL"+filter+
		" ORDER BY "+shortcutOrderBy("name")+", id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Shortcut{}
	for rows.Next() {
		var s Shortcut
		if err := rows.Scan(&s.ID, &s.Name, &s.ExePath, &s.LnkPath, &s.Args, &s.SourceType, &s.Category,
			&s.RunCount, &s.Pinned, &s.AddedAt, &s.LastRunAt, &s.Hotkey, &s.Aliases); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (a *App) ListShortcutCollections() (ShortcutCollections, error) {
	result := ShortcutCollections{Tags: []CollectionTag{}}
	err := a.withCollections(func(tx *sql.Tx) error {
		items, err := collectionShortcuts(tx, "")
		if err != nil {
			return err
		}
		result.Items = make([]CollectionItem, len(items))
		index := make(map[int64]int, len(items))
		for i, s := range items {
			index[s.ID] = i
			result.Items[i] = CollectionItem{Shortcut: s, Folder: collectionFolder(s), TagIDs: []string{}}
		}

		rows, err := tx.Query(`SELECT t.id,t.name,l.shortcut_id FROM ext_collection_tags t
			LEFT JOIN ext_collection_links l ON l.tag_id=t.id ORDER BY t.name_key`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var tag CollectionTag
			var shortcutID sql.NullInt64
			if err := rows.Scan(&tag.ID, &tag.Name, &shortcutID); err != nil {
				return err
			}
			if n := len(result.Tags); n == 0 || result.Tags[n-1].ID != tag.ID {
				result.Tags = append(result.Tags, tag)
			}
			if i, ok := index[shortcutID.Int64]; shortcutID.Valid && ok {
				result.Items[i].TagIDs = append(result.Items[i].TagIDs, tag.ID)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return ShortcutCollections{}, err
	}
	return result, nil
}

// SearchTaggedShortcuts 按标签名称字面匹配（包括 % 和 _）。IN 去重，空串匹配所有标签。
func (a *App) SearchTaggedShortcuts(query string) ([]Shortcut, error) {
	var items []Shortcut
	err := a.withCollections(func(tx *sql.Tx) error {
		var err error
		items, err = collectionShortcuts(tx, ` AND id IN (
			SELECT l.shortcut_id FROM ext_collection_tags t
			JOIN ext_collection_links l ON l.tag_id=t.id WHERE instr(t.name_key, ?) > 0
		)`, strings.ToLower(strings.TrimSpace(query)))
		return err
	})
	if err != nil {
		return nil, err
	}
	// 先释放主库的单连接，再做与启动器一致的本地目标检查。网页只检查格式，不联网。
	return slices.DeleteFunc(items, func(s Shortcut) bool {
		if s.ID <= 0 || strings.TrimSpace(s.Name) == "" {
			return true
		}
		if s.SourceType == "url" {
			target := fillSearchTemplate(strings.TrimSpace(firstNonEmpty(s.ExePath, s.LnkPath)), "")
			u, err := url.Parse(target)
			return err != nil || !looksLikeURL(target) || u.Hostname() == ""
		}
		if s.SourceType == "uwp" && appsFolderID(s) == "" {
			_, ok := appListFileTarget(s.ExePath)
			return !ok
		}
		return !checkShortcutTarget(s).OK
	}), nil
}
