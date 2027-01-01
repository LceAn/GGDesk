package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const portableExtensionID = "ggdesk.portable"

type PortableRulesPreview struct {
	File   string        `json:"file"`
	Token  string        `json:"token"`
	Before PortableRules `json:"before"`
	After  PortableRules `json:"after"`
}

type PortableIconStats struct {
	Entries int64 `json:"entries"`
	Bytes   int64 `json:"bytes"`
}

type PortableRulesSummary struct {
	Version int            `json:"version"`
	Rules   int            `json:"rules"`
	Lists   map[string]int `json:"lists"`
}

func (a *App) GetPortableRulesSummary() (PortableRulesSummary, error) {
	if err := a.requireExtension(portableExtensionID); err != nil {
		return PortableRulesSummary{}, err
	}
	configMu.Lock()
	defer configMu.Unlock()
	doc, err := readPortableRules(configDir())
	if err != nil {
		return PortableRulesSummary{}, err
	}
	counts := make(map[string]int, len(doc.Lists))
	for key, values := range doc.Lists {
		counts[key] = len(values)
	}
	return PortableRulesSummary{Version: doc.Version, Rules: len(doc.Rules), Lists: counts}, nil
}

func portableFilter() []wailsruntime.FileFilter {
	return []wailsruntime.FileFilter{{DisplayName: "GGDesk 扫描规则 (*.json)", Pattern: "*.json"}}
}

func (a *App) ExportPortableRules() (string, error) {
	if err := a.requireExtension(portableExtensionID); err != nil {
		return "", err
	}
	if a.ctx == nil {
		return "", errors.New("应用尚未就绪")
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "导出扫描规则和名单",
		DefaultFilename: "GGDesk-rules-" + time.Now().Format("20060102-150405") + ".json",
		Filters:         portableFilter(),
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := a.requireExtension(portableExtensionID); err != nil {
		return "", err
	}
	return exportPortableRules(filepath.Clean(path))
}

func exportPortableRules(path string) (string, error) {
	addExtension := filepath.Ext(path) == ""
	if addExtension {
		path += ".json"
	} else if !strings.EqualFold(filepath.Ext(path), ".json") {
		return "", errors.New("请使用 .json 文件名")
	}
	if err := checkBookmarkPath(path); err != nil {
		return "", err
	}
	configMu.Lock()
	doc, err := readPortableRules(configDir())
	configMu.Unlock()
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	if len(raw) > portableMaxBytes {
		return "", errPortableSize
	}
	if !addExtension {
		if err := writePluginFile(filepath.Dir(path), path, raw); err != nil {
			return "", err
		}
		return filepath.Base(path), nil
	}
	// The dialog did not confirm overwriting the auto-suffixed name.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return "", errors.New("同名 JSON 文件已存在，请重新选择导出文件名")
	}
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(raw)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return filepath.Base(path), nil
}

func (a *App) PreviewPortableRules() (PortableRulesPreview, error) {
	if err := a.requireExtension(portableExtensionID); err != nil {
		return PortableRulesPreview{}, err
	}
	if a.ctx == nil {
		return PortableRulesPreview{}, errors.New("应用尚未就绪")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "选择扫描规则文件", Filters: portableFilter(),
	})
	if err != nil || path == "" {
		return PortableRulesPreview{}, err
	}
	if err := a.requireExtension(portableExtensionID); err != nil {
		return PortableRulesPreview{}, err
	}
	return previewPortableRules(filepath.Clean(path))
}

func previewPortableRules(path string) (PortableRulesPreview, error) {
	var preview PortableRulesPreview
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return preview, errors.New("请选择 .json 规则文件")
	}
	if err := checkBookmarkPath(path); err != nil {
		return preview, err
	}
	file, err := os.Open(path)
	if err != nil {
		return preview, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return preview, errors.New("请选择普通规则文件")
	}
	if info.Size() > portableMaxBytes {
		return preview, errPortableSize
	}
	raw, err := io.ReadAll(io.LimitReader(file, portableMaxBytes+1))
	if err != nil {
		return preview, err
	}
	after, err := decodePortableRules(raw)
	if err != nil {
		return preview, err
	}
	configMu.Lock()
	defer configMu.Unlock()
	before, err := readPortableRules(configDir())
	if err != nil {
		return preview, err
	}
	return PortableRulesPreview{
		File: filepath.Base(path), Token: portableToken(before, after), Before: before, After: after,
	}, nil
}

// Bind the confirmation to both normalized snapshots, not a path the caller
// could change or a mutable file that must be opened a second time.
func portableToken(before, after PortableRules) string {
	raw, _ := json.Marshal([2]PortableRules{before, after})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (a *App) ApplyPortableRules(after PortableRules, token string, confirmed bool) error {
	if err := a.requireExtension(portableExtensionID); err != nil {
		return err
	}
	if !confirmed || token == "" {
		return errors.New("请先预览并确认导入")
	}
	if err := after.normalize(); err != nil {
		return err
	}
	configMu.Lock()
	defer configMu.Unlock()
	dir := configDir()
	before, err := readPortableRules(dir)
	if err != nil {
		return err
	}
	if token != portableToken(before, after) {
		return errors.New("规则或名单已变更，请重新预览")
	}
	if err := a.requireExtension(portableExtensionID); err != nil {
		return err
	}
	return commitPortableRules(dir, before, after, os.Rename)
}

func (a *App) GetPortableIconCacheStats() (PortableIconStats, error) {
	var stats PortableIconStats
	if err := a.requireExtension(portableExtensionID); err != nil {
		return stats, err
	}
	db := a.currentDB()
	if db == nil {
		return stats, errors.New("图标缓存尚未就绪")
	}
	// Logical payload size in bytes, not the shared SQLite file's page count.
	err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(length(CAST(data_url AS BLOB))), 0) FROM icon_cache`).
		Scan(&stats.Entries, &stats.Bytes)
	return stats, err
}

func (a *App) ClearPortableIconCache(confirmed bool) error {
	if err := a.requireExtension(portableExtensionID); err != nil {
		return err
	}
	if !confirmed {
		return errors.New("请先确认清理图标缓存")
	}
	db := a.currentDB()
	if db == nil {
		return errors.New("图标缓存尚未就绪")
	}
	if _, err := db.Exec("DELETE FROM icon_cache"); err != nil {
		return err
	}
	clearIconMemoryCache()
	return nil
}
