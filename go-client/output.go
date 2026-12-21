package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type OutputShortcut struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Path   string `json:"path"`
}

type GenerateReport struct {
	OutputPath string   `json:"outputPath"`
	Created    int      `json:"created"`
	Added      int      `json:"added"`
	Failures   []string `json:"failures"`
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

// lnkJob 描述一个待创建的 .lnk：PowerShell 清单里的条目。
type lnkJob struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Target string `json:"target"`
	Args   string `json:"args"`
}

func (a *App) GenerateShortcutsFromScan(results []ScanResult, outputPath string, addToDB bool) (GenerateReport, error) {
	if err := a.ensureDB(); err != nil {
		return GenerateReport{}, err
	}
	out := a.ResolveOutputPath(outputPath)
	if err := os.MkdirAll(out, 0755); err != nil {
		return GenerateReport{}, err
	}
	report := GenerateReport{OutputPath: out, Failures: []string{}}

	// 先把所有选中项整理成清单；同名 .lnk 加序号后缀，
	// 否则两个同名程序会互相覆盖，DB 里多条目指向同一个文件。
	// selectedResults 与 jobs 一一对应，失败回填时按下标取回原始结果。
	jobs := []lnkJob{}
	selectedResults := []ScanResult{}
	usedNames := map[string]bool{}
	for _, result := range results {
		if !result.Selected {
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
			Target: result.ExePath,
			Args:   uwpArgs(result),
		})
		selectedResults = append(selectedResults, result)
	}
	if len(jobs) == 0 {
		return report, nil
	}

	// 一次 PowerShell 调用批量创建：逐个起进程在 300 项时要花 1-2 分钟。
	failures, err := createShortcutFilesBatch(jobs)
	if err != nil {
		return report, err
	}
	for i, job := range jobs {
		if failure, failed := failures[i]; failed {
			report.Failures = append(report.Failures, job.Name+": "+failure)
			continue
		}
		report.Created++
		if addToDB {
			result := selectedResults[i]
			result.LnkPath = job.Path
			if result.Category == "" {
				result.Category = SuggestCategory(result.Name, result.ExePath, result.SourceType)
			}
			if err := a.upsertShortcut(result); err != nil {
				report.Failures = append(report.Failures, job.Name+" 入库失败: "+err.Error())
			} else {
				report.Added++
			}
		}
	}
	return report, nil
}

// createShortcutFilesBatch 用单次 PowerShell 调用批量创建 .lnk。
// 返回 map：job 下标 -> 失败原因（成功项无条目）。
func createShortcutFilesBatch(jobs []lnkJob) (map[int]string, error) {
	result := map[int]string{}
	if len(jobs) == 0 {
		return result, nil
	}
	if runtime.GOOS != "windows" {
		return nil, errors.New("当前只支持在 Windows 生成 .lnk 快捷方式")
	}
	payload, err := json.Marshal(jobs)
	if err != nil {
		return nil, err
	}
	manifest, err := os.CreateTemp("", "ggdesk-lnk-*.json")
	if err != nil {
		return nil, err
	}
	manifestPath := manifest.Name()
	defer os.Remove(manifestPath)
	if _, err := manifest.Write(payload); err != nil {
		manifest.Close()
		return nil, err
	}
	if err := manifest.Close(); err != nil {
		return nil, err
	}

	script := `
$ErrorActionPreference = "Continue"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$shell = New-Object -ComObject WScript.Shell
$items = Get-Content -LiteralPath $env:GGDESK_MANIFEST -Raw -Encoding UTF8 | ConvertFrom-Json
$failures = @()
$index = 0
foreach ($item in $items) {
  try {
    $shortcut = $shell.CreateShortcut($item.path)
    if ($item.args -ne "") {
      $shortcut.TargetPath = "explorer.exe"
      $shortcut.Arguments = $item.args
      $shortcut.IconLocation = "explorer.exe,0"
    } else {
      $shortcut.TargetPath = $item.target
      if (Test-Path -LiteralPath $item.target) {
        $shortcut.WorkingDirectory = Split-Path -Parent $item.target
        $shortcut.IconLocation = $item.target
      }
    }
    $shortcut.Save()
  } catch {
    $failures += @{ index = $index; error = $_.Exception.Message }
  }
  $index += 1
}
$failures | ConvertTo-Json -Compress
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	hideCmdWindow(cmd)
	cmd.Env = append(os.Environ(), "GGDESK_MANIFEST="+manifestPath)
	// stdout 只放失败清单 JSON；stderr 单独收集，避免警告文本混进 JSON 导致解析失败被当成「全部成功」。
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return nil, errors.New("创建快捷方式失败：" + detail)
	}

	text := strings.TrimSpace(string(out))
	if text == "" {
		return result, nil
	}
	var list []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		var one struct {
			Index int    `json:"index"`
			Error string `json:"error"`
		}
		if err2 := json.Unmarshal([]byte(text), &one); err2 == nil {
			result[one.Index] = one.Error
		}
		return result, nil
	}
	for _, item := range list {
		result[item.Index] = item.Error
	}
	return result, nil
}

func (a *App) upsertShortcut(result ScanResult) error {
	exePath := strings.TrimSpace(result.ExePath)
	lnkPath := strings.TrimSpace(result.LnkPath)
	if exePath == "" && lnkPath == "" {
		return errors.New("快捷方式目标为空")
	}
	category := cleanCategory(result.Category)
	if category == "" {
		category = SuggestCategory(result.Name, exePath, result.SourceType)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, category); err != nil {
		return err
	}
	var id int64
	// 排除软删除行，且避免 exe_path 为空时误匹配其他空路径记录。
	if exePath != "" {
		err = tx.QueryRow(`SELECT id FROM shortcuts WHERE LOWER(exe_path) = LOWER(?) AND deleted_at IS NULL`, exePath).Scan(&id)
	} else {
		err = tx.QueryRow(`SELECT id FROM shortcuts WHERE LOWER(lnk_path) = LOWER(?) AND deleted_at IS NULL`, lnkPath).Scan(&id)
	}
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, args, category, added_at, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts))`,
			result.Name, exePath, lnkPath, result.SourceType, uwpArgs(result), category, time.Now().Format(time.RFC3339))
	} else if err == nil {
		_, err = tx.Exec(`UPDATE shortcuts SET name = ?, lnk_path = ?, source_type = ?, args = ?, category = ? WHERE id = ?`,
			result.Name, lnkPath, result.SourceType, uwpArgs(result), category, id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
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
