package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

type BackupReport struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (a *App) BackupDatabase() (BackupReport, error) {
	if err := a.ensureDB(); err != nil {
		return BackupReport{}, err
	}
	backupDir := filepath.Join(dataDir(), "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return BackupReport{}, err
	}
	// WAL 模式下最近提交可能还在 -wal 文件里；直接拷主文件会得到
	// 缺少最新写入的旧快照。先 checkpoint 合并再拷贝。
	if _, err := a.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return BackupReport{}, err
	}
	name := "user_data_" + time.Now().Format("20060102_150405") + ".db"
	dest := filepath.Join(backupDir, name)
	if err := copyFile(a.dbPath, dest); err != nil {
		return BackupReport{}, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return BackupReport{}, err
	}
	return BackupReport{Path: dest, Size: info.Size()}, nil
}

// AutoBackupDatabase 与手动备份相同，但文件名带 auto_ 前缀，
// 备份列表里能区分"系统定期备份"与"我手动备份的"。
func (a *App) AutoBackupDatabase() (BackupReport, error) {
	if err := a.ensureDB(); err != nil {
		return BackupReport{}, err
	}
	backupDir := filepath.Join(dataDir(), "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return BackupReport{}, err
	}
	if _, err := a.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return BackupReport{}, err
	}
	dest := filepath.Join(backupDir, "auto_"+time.Now().Format("20060102_150405")+".db")
	if err := copyFile(a.dbPath, dest); err != nil {
		return BackupReport{}, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return BackupReport{}, err
	}
	return BackupReport{Path: dest, Size: info.Size()}, nil
}

func (a *App) ResetDatabase() error {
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

// RestoreBackup 用指定备份覆盖当前数据库，恢复后重新打开连接。
// WAL/SHM 是旧库的未合并写入，必须一并清掉，否则会污染恢复出来的数据。
func (a *App) RestoreBackup(path string) error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return errors.New("备份文件不存在")
	}

	a.mu.Lock()
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
	dbPath := a.dbPath
	a.mu.Unlock()
	if dbPath == "" {
		return errors.New("数据库路径未知")
	}

	if err := copyFile(path, dbPath); err != nil {
		return err
	}
	for _, side := range []string{dbPath + "-wal", dbPath + "-shm"} {
		if err := os.Remove(side); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	clearIconMemoryCache()
	if err := a.ensureDB(); err != nil {
		return err
	}
	// 库换了，注册着的热键也跟着换成备份里的那一份。
	a.syncHotkeys()
	return nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}
