package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type OutputShortcut struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Path   string `json:"path"`
}

type GenerateReport struct {
	OutputPath    string   `json:"outputPath"`
	Created       int      `json:"created"`
	Added         int      `json:"added"`
	Failures      []string `json:"failures"`
	FailedIndices []int    `json:"failedIndices"`
	Archived      int      `json:"archived,omitempty"`
	ArchiveID     string   `json:"archiveId,omitempty"`
	ArchiveError  string   `json:"archiveError,omitempty"`
}

func (a *App) ResolveOutputPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return desktopDefaultOutputPath()
	}
	return filepath.Clean(path)
}

func (a *App) SaveOutputPath(path string) error {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return err
	}
	bundle.Settings["output_path"] = strings.TrimSpace(path)
	return a.SaveSettingsBundle(bundle)
}

// OpenOutputDir 用资源管理器打开 .lnk 输出目录（未配置时用默认桌面目录）。
func (a *App) OpenOutputDir() error {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return err
	}
	dir := a.ResolveOutputPath(bundle.Settings["output_path"])
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return execExplorer(dir)
}

func (a *App) PreviewOutputShortcuts(path string) ([]OutputShortcut, error) {
	resolved := a.ResolveOutputPath(path)
	if _, err := os.Stat(resolved); os.IsNotExist(err) {
		return []OutputShortcut{}, nil
	}
	if runtime.GOOS == "windows" {
		return previewWindowsShortcuts(resolved)
	}
	entries, err := os.ReadDir(resolved)
	if err != nil {
		return nil, err
	}
	items := []OutputShortcut{}
	for _, entry := range entries {
		if !entry.IsDir() {
			items = append(items, OutputShortcut{Name: entry.Name(), Target: filepath.Join(resolved, entry.Name()), Path: filepath.Join(resolved, entry.Name())})
		}
	}
	return items, nil
}

type lnkJob struct {
	Name, Path, Target, Args string
}

func (a *App) GenerateShortcutsFromScan(results []ScanResult, outputPath string, addToDB bool) (GenerateReport, error) {
	if err := a.ensureDB(); err != nil {
		return GenerateReport{}, err
	}
	out := a.ResolveOutputPath(outputPath)
	if err := os.MkdirAll(out, 0755); err != nil {
		return GenerateReport{}, err
	}
	report := GenerateReport{OutputPath: out, Failures: []string{}, FailedIndices: []int{}}

	// 先把所有选中项整理成清单；同名 .lnk 加序号后缀，
	// 否则两个同名程序会互相覆盖，DB 里多条目指向同一个文件。
	// selectedResults 与 jobs 一一对应，失败回填时按下标取回原始结果。
	jobs := []lnkJob{}
	selectedResults := []ScanResult{}
	var indices []int
	usedNames := map[string]bool{}
	entries, err := os.ReadDir(out)
	if err != nil {
		return report, err
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if strings.HasSuffix(name, ".lnk") {
			usedNames[strings.TrimSuffix(name, ".lnk")] = true
		}
	}
	for index, result := range results {
		if !result.Selected {
			continue
		}
		target, args := strings.TrimSpace(result.ExePath), strings.TrimSpace(result.Args)
		if result.SourceType == "uwp" && uwpArgs(result) != "" {
			target, args = "explorer.exe", uwpArgs(result)
		}
		if target == "" {
			report.Failures = append(report.Failures, result.Name+": 目标为空")
			report.FailedIndices = append(report.FailedIndices, index)
			continue
		}
		name := strings.TrimSpace(result.Name)
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(result.ExePath), filepath.Ext(result.ExePath))
		}
		base := sanitizeFilename(name)
		finalName := uniqueLnkName(base, usedNames)
		usedNames[strings.ToLower(finalName)] = true
		jobs = append(jobs, lnkJob{
			Name:   name,
			Path:   filepath.Join(out, finalName+".lnk"),
			Target: target,
			Args:   args,
		})
		selectedResults = append(selectedResults, result)
		indices = append(indices, index)
	}
	if len(jobs) == 0 {
		return report, nil
	}

	failures, err := createShortcutFilesBatch(jobs)
	if err != nil {
		return report, err
	}
	var added []ScanResult
	for i, job := range jobs {
		if failure, failed := failures[i]; failed {
			report.Failures = append(report.Failures, job.Name+": "+failure)
			report.FailedIndices = append(report.FailedIndices, indices[i])
			continue
		}
		report.Created++
		if addToDB {
			result := selectedResults[i]
			result.LnkPath = job.Path
			added = append(added, result)
		}
	}
	a.archiveGenerated(&report, jobs, failures)
	if len(added) > 0 {
		report.Added, err = a.AddScanResults(added)
		if err != nil {
			return report, fmt.Errorf("已生成 %d 个文件，加入启动页失败：%w", report.Created, err)
		}
	}
	return report, nil
}

func (a *App) upsertShortcut(result ScanResult) error {
	if strings.TrimSpace(result.ExePath) == "" && strings.TrimSpace(result.LnkPath) == "" {
		return errors.New("快捷方式目标为空")
	}
	result.Selected = true
	_, err := a.AddScanResults([]ScanResult{result})
	return err
}

func previewWindowsShortcuts(path string) ([]OutputShortcut, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	lnkNames := []string{}
	lnkPaths := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
			continue
		}
		lnkNames = append(lnkNames, entry.Name())
		lnkPaths = append(lnkPaths, filepath.Join(path, entry.Name()))
	}
	if len(lnkPaths) == 0 {
		return []OutputShortcut{}, nil
	}
	// 直接复用纯 Go COM 批量解析，不拉起 PowerShell 子进程，零黑框且无中文编码问题。
	targets := resolveShortcutsBatch(lnkPaths)
	items := make([]OutputShortcut, 0, len(lnkPaths))
	for i, lnkPath := range lnkPaths {
		target := strings.TrimSpace(targets[i])
		if target == "" {
			target = "无法读取目标"
		}
		items = append(items, OutputShortcut{
			Name:   lnkNames[i],
			Target: target,
			Path:   lnkPath,
		})
	}
	return items, nil
}

// uniqueLnkName 在 used 里查重，重名加 " (2)"、" (3)" 序号；不修改 used（调用方负责登记）。
func uniqueLnkName(base string, used map[string]bool) string {
	final := base
	for suffix := 2; used[strings.ToLower(final)]; suffix++ {
		final = fmt.Sprintf("%s (%d)", base, suffix)
	}
	return final
}

// windowsReservedNames 是不可作文件名的设备名；"CON.lnk" 之类会写入失败。
var windowsReservedNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

func sanitizeFilename(value string) string {
	value = strings.TrimSpace(value)
	replacer := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	value = replacer.Replace(value)
	// 去掉尾部点与空格（Windows 会静默丢弃，导致名字与预期不符）。
	value = strings.TrimRight(value, ". ")
	if windowsReservedNames[strings.ToLower(strings.TrimSuffix(value, filepath.Ext(value)))] {
		value = "_" + value
	}
	if value == "" {
		return "shortcut"
	}
	return value
}
