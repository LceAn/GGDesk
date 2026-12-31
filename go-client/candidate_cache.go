package main

import (
	"context"
	"database/sql"
	"sync"
)

// 每个应用只保留最后一个分类和排序的候选列表。不缓存查询词或搜索结果。
// 读取后不再修改该切片，因此排序可以在解锁后进行。
type candidateCache struct {
	mu    sync.Mutex
	stamp candidateStamp
	rows  []Shortcut
	loads uint64
}

type candidateStamp struct {
	session             string
	local, external     int64
	category, statement string
}

// data_version 仅可在同一物理连接内比较。临时表标记该连接的生命周期，
// 连接池重连、切换数据库或恢复备份后会获得新标记。total_changes 捕获本连接的写入。
func readCandidateStamp(ctx context.Context, c *sql.Conn, category, statement string) (candidateStamp, error) {
	var key candidateStamp
	key.category, key.statement = category, statement
	read := func() error {
		return c.QueryRowContext(ctx, `SELECT session,total_changes(),data_version
            FROM temp.ggdesk_search_session, pragma_data_version`).Scan(&key.session, &key.local, &key.external)
	}
	if err := read(); err != nil {
		if _, err = c.ExecContext(ctx, `CREATE TEMP TABLE IF NOT EXISTS ggdesk_search_session
            AS SELECT hex(randomblob(16)) AS session`); err != nil {
			return key, err
		}
		if err = read(); err != nil {
			return key, err
		}
	}
	return key, nil
}

func (cache *candidateCache) list(db *sql.DB, category, statement string, args ...any) ([]Shortcut, error) {
	if db == nil {
		return nil, sql.ErrConnDone
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stamp, stampErr := readCandidateStamp(ctx, conn, category, statement)
	if stampErr == nil && stamp == cache.stamp && cache.rows != nil {
		return cache.rows, nil
	}
	cache.rows = nil
	rows, err := scanShortcuts(conn.QueryContext(ctx, statement, args...))
	if err != nil {
		return nil, err
	}
	cache.loads++
	// 若临时表受限，仍可直接搜索。未知版本的结果不复用。
	if stampErr == nil {
		cache.stamp, cache.rows = stamp, rows
	}
	return rows, nil
}
