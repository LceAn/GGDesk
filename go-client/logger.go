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
	log.SetOutput(combinedWriter{file, os.Stderr})
	log.SetFlags(log.Ldate | log.Ltime)
}

// combinedWriter 依次写多个出口，单个出口失败不影响其它出口。
// 生产包是 GUI 子系统、没有控制台，stderr 句柄无效；io.MultiWriter 会在第一个出口
// 出错时直接放弃后面的出口，结果文件里一条日志都没有。
type combinedWriter []io.Writer

func (writers combinedWriter) Write(p []byte) (int, error) {
	for _, writer := range writers {
		_, _ = writer.Write(p)
	}
	return len(p), nil
}

// OpenConfigDir 用资源管理器打开配置目录（规则列表文件所在）。
func (a *App) OpenConfigDir() error {
	dir := configDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return execExplorer(dir)
}

// OpenLogsDir 用资源管理器打开日志目录。
func (a *App) OpenLogsDir() error {
	dir := filepath.Join(dataDir(), "logs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return execExplorer(dir)
}
