package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type CollectionTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// 标签跟随主库快照。随机 ID 避免重置后旧页面把标签写给恰好同号的新记录。
// 主库没有全局开启 foreign_keys：只在物理删除时清理关联，软删除允许撤销。
const collectionSchema = `
CREATE TABLE IF NOT EXISTS ext_collection_tags (
	id TEXT PRIMARY KEY NOT NULL DEFAULT (lower(hex(randomblob(16)))),
	name TEXT NOT NULL,
	name_key TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS ext_collection_links (
	shortcut_id INTEGER NOT NULL,
	tag_id TEXT NOT NULL,
	PRIMARY KEY (shortcut_id, tag_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ext_collection_by_tag ON ext_collection_links(tag_id, shortcut_id);
CREATE TRIGGER IF NOT EXISTS ext_collection_remove_shortcut AFTER DELETE ON shortcuts
BEGIN
	DELETE FROM ext_collection_links WHERE shortcut_id = OLD.id;
END;
CREATE TRIGGER IF NOT EXISTS ext_collection_remove_tag AFTER DELETE ON ext_collection_tags
BEGIN
	DELETE FROM ext_collection_links WHERE tag_id = OLD.id;
END;`

func (a *App) withCollections(fn func(*sql.Tx) error) error {
	if err := a.requireExtension("ggdesk.collections"); err != nil {
		return err
	}
	if err := a.ensureDB(); err != nil {
		return err
	}
	db := a.currentDB()
	if db == nil {
		return errors.New("数据库已关闭")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 还原旧版备份后表可能再次不存在，不能用进程级 once。
	if _, err := tx.Exec(collectionSchema); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

var errCollectionChanged = errors.New("快捷方式或标签已变更，请刷新后再试")

// SaveCollectionTag 创建（空 ID）或重命名标签，不改快捷方式的分类。
func (a *App) SaveCollectionTag(id, name string) (CollectionTag, error) {
	tag := CollectionTag{ID: id, Name: strings.TrimSpace(name)}
	err := a.withCollections(func(tx *sql.Tx) error {
		if tag.Name == "" || !utf8.ValidString(tag.Name) || utf8.RuneCountInString(tag.Name) > 64 ||
			strings.IndexFunc(tag.Name, unicode.IsControl) >= 0 {
			return errors.New("标签名称需为 1 至 64 个字符，不能包含控制字符")
		}
		key := strings.ToLower(tag.Name)
		var duplicate bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM ext_collection_tags WHERE name_key=? AND id<>?)", key, id).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return errors.New("已有同名标签")
		}
		if id == "" {
			return tx.QueryRow("INSERT INTO ext_collection_tags(name,name_key) VALUES(?,?) RETURNING id", tag.Name, key).Scan(&tag.ID)
		}
		err := tx.QueryRow("UPDATE ext_collection_tags SET name=?,name_key=? WHERE id=? RETURNING id", tag.Name, key, id).Scan(&tag.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return errCollectionChanged
		}
		return err
	})
	if err != nil {
		return CollectionTag{}, err
	}
	return tag, nil
}

func (a *App) DeleteCollectionTag(id string) error {
	return a.withCollections(func(tx *sql.Tx) error {
		result, err := tx.Exec("DELETE FROM ext_collection_tags WHERE id=?", id)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err == nil && n == 0 {
			return errCollectionChanged
		}
		return err
	})
}

// UpdateShortcutTags 只提交有变化的标签。批量编辑时，未触碰的部分选中项保持原样。
func (a *App) UpdateShortcutTags(shortcutIDs []int64, add, remove []string) error {
	return a.withCollections(func(tx *sql.Tx) error {
		if len(shortcutIDs) == 0 || len(add)+len(remove) == 0 {
			return errors.New("请选择快捷方式和需要更改的标签")
		}
		changes := make(map[string]bool)
		for _, id := range add {
			changes[id] = true
		}
		for _, id := range remove {
			if changes[id] {
				return errors.New("不能同时添加和移除同一个标签")
			}
			changes[id] = false
		}

		// 一批快捷方式只绑定一个参数，避免大列表触发 SQLite 参数个数上限。
		ids := slices.Clone(shortcutIDs)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		selection := string(raw)
		var count int
		if err := tx.QueryRow(`SELECT count(*) FROM shortcuts
			WHERE deleted_at IS NULL AND id IN (SELECT value FROM json_each(?))`, selection).Scan(&count); err != nil {
			return err
		}
		if ids[0] <= 0 || count != len(ids) {
			return errCollectionChanged
		}
		for id, attach := range changes {
			var exists bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM ext_collection_tags WHERE id=?)", id).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return errCollectionChanged
			}
			stmt := "DELETE FROM ext_collection_links WHERE tag_id=? AND shortcut_id IN (SELECT value FROM json_each(?))"
			if attach {
				stmt = "INSERT OR IGNORE INTO ext_collection_links(tag_id,shortcut_id) SELECT ?,value FROM json_each(?)"
			}
			if _, err := tx.Exec(stmt, id, selection); err != nil {
				return err
			}
		}
		return nil
	})
}
