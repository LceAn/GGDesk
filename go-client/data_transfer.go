package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ExportReport / ImportReport 描述一次数据迁移的结果。
type ExportReport struct {
	Path       string `json:"path"`
	Shortcuts  int    `json:"shortcuts"`
	Categories int    `json:"categories"`
	Cancelled  bool   `json:"cancelled"`
}

type ImportReport struct {
	Added      int  `json:"added"`
	Skipped    int  `json:"skipped"`
	Categories int  `json:"categories"`
	Cancelled  bool `json:"cancelled"`
}

// exportPayload 是导出文件的顶层结构；ImportedShortcut 刻意只保留可迁移字段。
type exportPayload struct {
	Version    string           `json:"version"`
	ExportedAt string           `json:"exportedAt"`
	Shortcuts  []ImportShortcut `json:"shortcuts"`
	Categories []string         `json:"categories"`
}

type ImportShortcut struct {
	Name       string `json:"name"`
	ExePath    string `json:"exePath"`
	LnkPath    string `json:"lnkPath"`
	Args       string `json:"args"`
	SourceType string `json:"sourceType"`
	Category   string `json:"category"`
	RunCount   int    `json:"runCount"`
	Pinned     bool   `json:"pinned"`
	LastRunAt  string `json:"lastRunAt"`
	Aliases    string `json:"aliases"`
}

// parseImportPayload 校验并解析导出文件内容；独立出来便于对畸形输入做测试。
func parseImportPayload(data []byte) (exportPayload, error) {
	var payload exportPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return payload, fmt.Errorf("文件不是有效的 GGDesk 导出文件: %w", err)
	}
	if len(payload.Shortcuts) == 0 && len(payload.Categories) == 0 {
		return payload, errors.New("导出文件里没有可导入的数据")
	}
	return payload, nil
}

// ExportData 把快捷方式与分类导出为 JSON（不含设置与规则，避免覆盖目标机器的个性化配置）。
func (a *App) ExportData() (ExportReport, error) {
	if err := a.ensureDB(); err != nil {
		return ExportReport{}, err
	}
	if a.ctx == nil {
		return ExportReport{}, errors.New("应用尚未就绪")
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "导出 GGDesk 数据",
		DefaultFilename: fmt.Sprintf("ggdesk-export-%s.json", time.Now().Format("20060102-150405")),
		Filters:         []wailsruntime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil {
		return ExportReport{}, err
	}
	if strings.TrimSpace(path) == "" {
		return ExportReport{Cancelled: true}, nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}

	shortcuts, err := a.ListShortcuts(ShortcutFilter{SortBy: "name"})
	if err != nil {
		return ExportReport{}, err
	}
	categories, err := a.GetCategories(false)
	if err != nil {
		return ExportReport{}, err
	}
	payload := exportPayload{
		Version:    appVersion,
		ExportedAt: time.Now().Format(time.RFC3339),
		Shortcuts:  make([]ImportShortcut, 0, len(shortcuts)),
		Categories: categories,
	}
	for _, s := range shortcuts {
		payload.Shortcuts = append(payload.Shortcuts, ImportShortcut{
			Name:       s.Name,
			ExePath:    s.ExePath,
			LnkPath:    s.LnkPath,
			Args:       s.Args,
			SourceType: s.SourceType,
			Category:   s.Category,
			RunCount:   s.RunCount,
			Pinned:     s.Pinned,
			LastRunAt:  s.LastRunAt,
			Aliases:    s.Aliases,
		})
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ExportReport{}, err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return ExportReport{}, err
	}
	return ExportReport{Path: path, Shortcuts: len(payload.Shortcuts), Categories: len(categories)}, nil
}

// ImportData 从 JSON 合并导入：目标已存在的跳过，新目标插入；分类自动补齐。
func (a *App) ImportData() (ImportReport, error) {
	if err := a.ensureDB(); err != nil {
		return ImportReport{}, err
	}
	if a.ctx == nil {
		return ImportReport{}, errors.New("应用尚未就绪")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:   "导入 GGDesk 数据",
		Filters: []wailsruntime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil {
		return ImportReport{}, err
	}
	if strings.TrimSpace(path) == "" {
		return ImportReport{Cancelled: true}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ImportReport{}, err
	}
	payload, err := parseImportPayload(data)
	if err != nil {
		return ImportReport{}, err
	}
	return a.mergeImportPayload(payload)
}

// mergeImportPayload 是导入的入库部分（选文件之后）：目标已存在的跳过，新目标插入，分类自动补齐。
func (a *App) mergeImportPayload(payload exportPayload) (ImportReport, error) {
	existing, err := a.existingTargets()
	if err != nil {
		return ImportReport{}, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return ImportReport{}, err
	}
	defer tx.Rollback()

	report := ImportReport{}
	seenCategories := map[string]bool{}
	// "全部"是虚拟筛选标签，导入数据里出现时映射回默认分类。
	mapReserved := func(name string) string {
		if clean := cleanCategory(name); clean != "" && clean != reservedCategoryName {
			return clean
		}
		return defaultCategory
	}
	for _, raw := range payload.Categories {
		if name := mapReserved(raw); !seenCategories[name] {
			seenCategories[name] = true
		}
	}
	for _, item := range payload.Shortcuts {
		if category := mapReserved(item.Category); !seenCategories[category] {
			seenCategories[category] = true
		}
	}
	for name := range seenCategories {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, name); err != nil {
			return report, err
		}
	}
	report.Categories = len(seenCategories)

	for _, item := range payload.Shortcuts {
		key := normalizeTarget(item.ExePath)
		if key == "" {
			key = normalizeTarget(item.LnkPath)
		}
		if key == "" || existing[key] {
			report.Skipped++
			continue
		}
		// 导出文件里带着这一版已经不认识的系统命令（比如从更新的版本导出）：加进来也执行不了，跳过。
		if item.SourceType == "system" && !isSystemCommandID(item.ExePath) {
			report.Skipped++
			continue
		}
		category := mapReserved(item.Category)
		name := strings.TrimSpace(item.Name)
		if name == "" {
			report.Skipped++
			continue
		}
		runCount := item.RunCount
		if runCount < 0 {
			runCount = 0
		}
		aliases, _ := normalizeAliases(item.Aliases)
		if _, err := tx.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, args, category, run_count, is_pinned, last_run_at, added_at, sort_order, aliases)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts), ?)`,
			name, strings.TrimSpace(item.ExePath), strings.TrimSpace(item.LnkPath),
			strings.TrimSpace(item.SourceType), strings.TrimSpace(item.Args),
			category, runCount, item.Pinned, strings.TrimSpace(item.LastRunAt), time.Now().Format(time.RFC3339), aliases); err != nil {
			return report, err
		}
		existing[key] = true
		report.Added++
	}
	if err := tx.Commit(); err != nil {
		return report, err
	}
	return report, nil
}
