package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

type BackupReport struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (a *App) BackupDatabase() (BackupReport, error) {
	return a.backupDatabase("user_data_")
}

func (a *App) AutoBackupDatabase() (BackupReport, error) {
	return a.backupDatabase("auto_")
}

func (a *App) backupDatabase(prefix string) (BackupReport, error) {
	if err := a.ensureDB(); err != nil {
		return BackupReport{}, err
	}
	dir := backupsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return BackupReport{}, err
	}
	name := prefix + time.Now().Format("20060102_150405")
	tmp, err := os.CreateTemp(dir, name+"_*.tmp")
	if err != nil {
		return BackupReport{}, err
	}
	path := tmp.Name()
	defer os.Remove(path)
	if err := tmp.Close(); err != nil {
		return BackupReport{}, err
	}
	if err := databaseSnapshot(a.currentDB(), path, false); err != nil {
		return BackupReport{}, err
	}
	if err := checkBackup(path); err != nil {
		return BackupReport{}, err
	}
	dest := path[:len(path)-len(".tmp")] + ".db"
	if err := os.Rename(path, dest); err != nil {
		return BackupReport{}, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return BackupReport{}, err
	}
	return BackupReport{Path: dest, Size: info.Size()}, nil
}

// 通过 SQLite 自身的备份事务读写完整快照，包括仍在 WAL 中的提交。
func databaseSnapshot(db *sql.DB, path string, restore bool) error {
	if db == nil {
		return errors.New("数据库未打开")
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(driverConn any) error {
		driver, ok := driverConn.(interface {
			NewBackup(string) (*sqlite.Backup, error)
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("数据库驱动不支持备份")
		}
		start := driver.NewBackup
		if restore {
			start = driver.NewRestore
		}
		job, err := start(path)
		if err != nil {
			return err
		}
		_, stepErr := job.Step(-1)
		return errors.Join(stepErr, job.Finish())
	})
}

func checkBackup(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow("PRAGMA integrity_check(1)").Scan(&result); err != nil {
		return fmt.Errorf("备份校验失败：%w", err)
	}
	if result != "ok" {
		return fmt.Errorf("备份校验失败：%s", result)
	}
	var tables int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('shortcuts','categories')").Scan(&tables); err != nil {
		return err
	}
	if tables != 2 {
		return errors.New("这不是 GGDesk 的快捷方式备份")
	}
	return nil
}

func (a *App) ResetDatabase() error {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	if err := a.checkDesktopBeforeDBChange(); err != nil {
		return err
	}
	a.mu.Lock()
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
	dbPath := a.dbPath
	if dbPath == "" {
		dbPath = userDatabasePath()
	}
	a.mu.Unlock()

	for _, target := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	clearIconMemoryCache()
	if err := a.ensureDB(); err != nil {
		return err
	}
	// 库换成了空库，原来那些快捷方式的热键一并注销。
	a.syncHotkeys()
	return nil
}

// 先在临时副本上校验并完成旧版迁移，成功后才更新当前库，不手动删除 WAL。
func (a *App) RestoreBackup(path string) error {
	a.desktopMoveMu.Lock()
	defer a.desktopMoveMu.Unlock()
	if err := a.checkDesktopBeforeDBChange(); err != nil {
		return err
	}
	if err := a.ensureDB(); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("备份文件不存在或为空")
	}
	active, err := os.Stat(userDatabasePath())
	if err != nil {
		return err
	}
	if os.SameFile(info, active) {
		return errors.New("不能用当前数据库覆盖自身")
	}
	dir, err := os.MkdirTemp("", "ggdesk-restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, "restore.db")
	source, err := sql.Open("sqlite", path+"?_pragma=query_only(1)")
	if err != nil {
		return err
	}
	err = databaseSnapshot(source, staged, false)
	source.Close()
	if err != nil {
		return fmt.Errorf("读取备份失败：%w", err)
	}
	if err := checkBackup(staged); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", staged)
	if err != nil {
		return err
	}
	tmp := &App{db: db}
	err = tmp.initSchema()
	if err == nil {
		_, err = tmp.GetOverview()
	}
	if err == nil {
		_, err = tmp.ListShortcuts(ShortcutFilter{})
	}
	if err := errors.Join(err, db.Close()); err != nil {
		return fmt.Errorf("备份格式不兼容：%w", err)
	}
	if err := databaseSnapshot(a.currentDB(), staged, true); err != nil {
		return err
	}
	clearIconMemoryCache()
	a.syncHotkeys()
	return nil
}
