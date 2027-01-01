package main

import (
	"GGDeskGo/internal/plugin"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	settingDesktopPanels = "desktop_fence_panels"
	maxPanelItems        = 60
)

// 位置以桌面客户区像素保存。用单独的标记区分从未拖过和拖到 (0,0)。
type DesktopTileOption struct {
	Scale   int    `json:"scale,omitempty"`
	Style   string `json:"style,omitempty"`
	Visible bool   `json:"visible,omitempty"`
	Locked  bool   `json:"locked,omitempty"`
	Placed  bool   `json:"placed,omitempty"`
	X       int    `json:"x,omitempty"`
	Y       int    `json:"y,omitempty"`
}

func (t DesktopTileOption) scale() int {
	if t.Scale == 75 || t.Scale == 125 {
		return t.Scale
	}
	return 100
}

func (p DesktopPanelSettings) tileSize(kind string, grid FenceGrid, pad int) (cols, rows, width, height int) {
	cols, rows = widgetCellSize(kind)
	percent := p.Tiles[kind].scale()
	width = (cols*grid.SpacingX - 2*pad) * percent / 100
	height = (rows*grid.SpacingY - 2*pad) * percent / 100
	cols = (width + 2*pad + grid.SpacingX - 1) / grid.SpacingX
	rows = (height + 2*pad + grid.SpacingY - 1) / grid.SpacingY
	return
}

type DesktopPanelSettings struct {
	registry *desktopRegistry
	Source   string                       `json:"source"`
	Sources  map[string]string            `json:"sources,omitempty"`
	Tiles    map[string]DesktopTileOption `json:"tiles"`
}

// 旧版本的原生标识保留，社区插件统一使用插件 ID 作为命名空间。
var panelTitles = map[string]string{
	"recent": "最近使用", "pinned": "已置顶", "documents": "文档", "images": "图片",
	"media": "影音", "archives": "压缩包", "folders": "文件夹",
}

func parseDesktopPanels(raw string) DesktopPanelSettings {
	var settings DesktopPanelSettings
	if json.Unmarshal([]byte(raw), &settings) != nil {
		settings = DesktopPanelSettings{}
	}
	tiles := make(map[string]DesktopTileOption)
	for kind, item := range settings.Tiles {
		if panelTitles[kind] != "" || isWidgetKind(kind) || plugin.ValidKey(kind) {
			tiles[kind] = item
		}
	}
	settings.Tiles = tiles
	return settings
}

func (p DesktopPanelSettings) kinds() []string {
	var kinds []string
	if p.registry == nil {
		return nil
	}
	for _, kind := range p.registry.order {
		if p.Tiles[kind].Visible {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (p DesktopPanelSettings) arrange(settings DesktopWidgetSettings, grid FenceGrid, icons []DesktopIcon, boxes []FenceBox) []FenceWidget {
	kinds := append(p.registry.allowWidgets(settings).enabledKinds(), p.kinds()...)
	if len(kinds) == 0 || grid.Width <= 0 || grid.Height <= 0 || grid.SpacingX <= 0 || grid.SpacingY <= 0 {
		return nil
	}
	var positioned []FenceWidget
	var free []string
	reserved := append([]FenceBox(nil), boxes...)
	// 手动拖过的先占位。切换分辨率时只收回屏幕内，不改写原来的位置。
	for _, kind := range kinds {
		t := p.Tiles[kind]
		if !t.Placed {
			free = append(free, kind)
			continue
		}
		pad := int(math.Round(widgetPad / 2 * fenceScale(grid)))
		cols, rows, w, h := p.tileSize(kind, grid, pad)
		w, h = min(grid.Width, w), min(grid.Height, h)
		if w < widgetMinSize || h < widgetMinSize {
			continue
		}
		x, y := clampPanelPoint(t.X, t.Y, grid.Width, grid.Height, w, h)
		positioned = append(positioned, FenceWidget{Kind: kind, Title: tileTitle(kind), X: x, Y: y, W: w, H: h, Cols: cols, Rows: rows,
			Col: floorDiv(x-grid.OriginX, grid.SpacingX), Row: floorDiv(y-grid.OriginY, grid.SpacingY), Locked: t.Locked})
		reserved = append(reserved, FenceBox{X: x, Y: y, W: w, H: h})
	}
	auto := p.placeWidgets(free, settings.Position, grid, icons, reserved)
	for i := range auto {
		auto[i].Locked = p.Tiles[auto[i].Kind].Locked
	}
	all := append(positioned, auto...)
	for i := range all {
		w := &all[i]
		spec := p.registry.definition(w.Kind)
		if spec.Title != "" {
			w.Title = spec.Title
		}
		w.Style = desktopStyle(p.Tiles[w.Kind].Style)
		w.scalePercent = p.Tiles[w.Kind].scale()
		w.Template = spec.Type
		w.date = spec.Date
		if spec.UTCOffset != nil {
			w.fixedZone, w.offsetMinutes = true, *spec.UTCOffset
		}
	}
	return all
}

func clampPanelPoint(x, y, width, height, w, h int) (int, int) {
	return max(0, min(width-w, x)), max(0, min(height-h, y))
}

func tileTitle(kind string) string {
	if title := panelTitles[kind]; title != "" {
		return title
	}
	return widgetTitles[kind]
}

// 只把显示名和条数送去预览。路径和快捷方式 id 只在本机绘制与打开时使用。
type panelItem struct {
	Name, Path       string
	Link, SourceType string
	ShortcutID       int64
	NotesID          string
	iconRevision     uint64
	modified         time.Time
}

const tileRows = 5

// 桌面和预览使用相同的实际高度。自动放置沿下边缘收紧，手动位置始终以左上角为锚。
func compactPanelTiles(widgets []FenceWidget, items map[string][]panelItem, p DesktopPanelSettings, grid FenceGrid) {
	for i := range widgets {
		w := &widgets[i]
		if w.isWidget() {
			continue
		}
		w.header = w.H / 5
		w.line = max(1, (w.H-w.header-w.H/16)/tileRows)
		rows := max(2, min(tileRows, len(items[w.Kind])))
		shrink := (tileRows - rows) * w.line
		w.H -= shrink
		if saved := p.Tiles[w.Kind]; saved.Placed {
			w.X, w.Y = clampPanelPoint(saved.X, saved.Y, grid.Width, grid.Height, w.W, w.H)
		} else {
			w.Y += shrink
		}
	}
}

func matchesPanelFile(name string, folder bool, t plugin.Tile) bool {
	if folder {
		return t.Type == "folders"
	}
	if t.Type != "files" {
		return false
	}
	return slices.Contains(t.Extensions, strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), "."))
}

func (p DesktopPanelSettings) sourceFor(kind string) string {
	if id, _, ok := strings.Cut(kind, ":"); ok {
		return p.Sources[id]
	}
	return p.Source
}

func (p DesktopPanelSettings) contents(dirs []string, shortcuts func(string) ([]panelItem, error)) (map[string][]panelItem, map[string]string) {
	items := map[string][]panelItem{}
	issues := map[string]string{}
	var files []string
	cache := map[string][]panelItem{}
	errs := map[string]error{}
	for _, kind := range p.kinds() {
		source := p.registry.definition(kind).Type
		switch source {
		case "folders", "files":
			files = append(files, kind)
		case "recent", "pinned", "notes", "tasks":
			if shortcuts == nil {
				continue
			}
			list, read := cache[source]
			if !read {
				list, errs[source] = shortcuts(source)
				cache[source] = list
			}
			if errs[source] != nil {
				issues[kind] = "快捷方式读取失败"
				if source == "notes" || source == "tasks" {
					issues[kind] = "便签数据读取失败"
				}
			} else {
				items[kind] = list
			}
		}
	}
	if len(files) == 0 {
		return items, issues
	}
	// 每个插件独立选择目录；相同来源只浅扫描一次。
	groups := map[string][]string{}
	for _, kind := range files {
		sources := dirs
		if path := p.sourceFor(kind); path != "" {
			sources = []string{path}
		}
		for _, dir := range sources {
			groups[dir] = append(groups[dir], kind)
		}
	}
	read := map[string]bool{}
	for dir, keys := range groups {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, k := range keys {
			read[k] = true
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") || strings.EqualFold(name, "desktop.ini") || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			var info os.FileInfo
			for _, kind := range keys {
				if !matchesPanelFile(name, entry.IsDir(), p.registry.definition(kind)) {
					continue
				}
				if info == nil {
					info, err = entry.Info()
					if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
						break
					}
				}
				items[kind] = append(items[kind], panelItem{Name: name, Path: filepath.Join(dir, name), modified: info.ModTime()})
			}
		}
	}
	for _, kind := range files {
		if !read[kind] {
			issues[kind] = "来源目录不可用"
			continue
		}
		list := items[kind]
		sort.Slice(list, func(i, j int) bool {
			if list[i].modified.Equal(list[j].modified) {
				return list[i].Path < list[j].Path
			}
			return list[i].modified.After(list[j].modified)
		})
		if len(list) > maxPanelItems {
			items[kind] = list[:maxPanelItems:maxPanelItems]
		}
	}
	return items, issues
}

func (a *App) panelShortcuts(kind string) ([]panelItem, error) {
	if kind == "notes" || kind == "tasks" {
		items, err := a.notePanelItems(kind)
		for i := range items {
			items[i].SourceType = kind
		}
		return items, err
	}
	db := a.currentDB()
	if db == nil {
		return nil, errors.New("快捷方式库尚未就绪")
	}
	const fields = "SELECT id,name,COALESCE(exe_path,''),COALESCE(lnk_path,''),COALESCE(source_type,'') FROM shortcuts WHERE deleted_at IS NULL AND "
	query := fields + "COALESCE(last_run_at,'') != '' ORDER BY last_run_at DESC, id DESC LIMIT ?"
	if kind == "pinned" {
		query = fields + "is_pinned=1 ORDER BY sort_order,LOWER(name) LIMIT ?"
	}
	rows, err := db.Query(query, maxPanelItems)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []panelItem
	for rows.Next() {
		var item panelItem
		if err := rows.Scan(&item.ShortcutID, &item.Name, &item.Path, &item.Link, &item.SourceType); err != nil {
			return nil, err
		}
		item.iconRevision = a.styleRevision.Load()
		result = append(result, item)
	}
	return result, rows.Err()
}

func (a *App) openPanelItem(item panelItem) error {
	if item.NotesID != "" {
		if err := a.requireExtension("ggdesk.notes"); err != nil {
			return err
		}
		if item.SourceType == "tasks" {
			return a.completePanelTask(item.NotesID)
		}
		a.openViewFromTray("ggdesk.notes:" + item.NotesID)
		return nil
	}
	if item.ShortcutID > 0 {
		shortcut, err := a.getShortcut(item.ShortcutID)
		if err != nil {
			return errors.New("快捷方式已被移除")
		}
		if shortcut.SourceType == "system" {
			command, ok := lookupSystemCommand(shortcut.ExePath)
			if !ok {
				return errors.New("找不到系统命令")
			}
			if command.Confirm {
				return a.confirmPanelCommand(shortcut)
			}
		}
		return a.LaunchShortcut(item.ShortcutID)
	}
	return a.OpenPath(item.Path)
}
