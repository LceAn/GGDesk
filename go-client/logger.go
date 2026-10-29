package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

// setupFileLogging 把标准日志同时写进 data/logs，生产环境没有控制台，
// 这是排障的唯一出口。按天分文件，append 模式。
func setupFileLogging() {
	dir := filepath.Join(dataDir(), "logs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	file, err := os.OpenFile(
		filepath.Join(dir, "ggdesk-"+time.Now().Format("20060102")+".log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
	log.SetFlags(log.Ldate | log.Ltime)
}

// OpenLogsDir 用资源管理器打开日志目录。
func (a *App) OpenLogsDir() error {
	dir := filepath.Join(dataDir(), "logs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return execExplorer(dir)
}
