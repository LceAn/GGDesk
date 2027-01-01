//go:build windows

package main

import (
	"GGDeskGo/internal/plugin"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) connectDesktopPanels() {
	s := a.fence
	s.listShortcuts = a.panelShortcuts
	s.loadTileIcon = func(item panelItem) string {
		if item.NotesID != "" {
			return ""
		}
		if item.ShortcutID > 0 && a.extensionEnabled("ggdesk.customize") {
			if icon, _ := a.ShortcutIconOverride(item.ShortcutID); icon != "" {
				return icon
			}
		}
		return a.GetIconBase64(item.Path, item.Link, item.SourceType, item.Name)
	}
	s.openItem = func(item panelItem) {
		if err := a.openPanelItem(item); err != nil {
			s.setLastError(err)
			if a.ctx != nil {
				showMainWindow(a.ctx, a.popupPositionSetting())
				wailsruntime.EventsEmit(a.ctx, "desktop:error", err.Error())
			}
		} else if item.ShortcutID > 0 && a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "desktop:launched")
		}
		_ = s.refresh()
	}
	s.onBluetooth = func(snapshot BluetoothSnapshot) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "widgets:bluetooth", snapshot)
		}
	}
	s.onPosition = func(kind string, x, y int) {
		if a.ctx != nil {
			wailsruntime.EventsEmit(a.ctx, "desktop:moved", kind, x, y)
		}
	}
}

func (a *App) notesChanged() {
	if a.fence == nil || a.ctx == nil {
		return
	}
	s := a.fence
	s.mu.Lock()
	show := s.panels.Tiles["ggdesk.notes:tasks"].Visible || s.panels.Tiles["ggdesk.notes:notes"].Visible
	s.mu.Unlock()
	if show && a.extensionEnabled("ggdesk.notes") {
		go s.refresh()
	}
}

func (s *desktopFenceService) setRegistry(r *desktopRegistry) {
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.panels.registry = r
	s.mu.Unlock()
	s.start()
}

func (s *desktopFenceService) hasTiles() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.widgets.enabledKinds()) > 0 || len(s.panels.kinds()) > 0
}

func (s *desktopFenceService) panelContents(p DesktopPanelSettings) (map[string][]panelItem, map[string]string) {
	var dirs []string
	for _, kind := range p.kinds() {
		if t := p.registry.definition(kind).Type; (t == "files" || t == "folders") && p.sourceFor(kind) == "" {
			dirs = desktopDirs()
			break
		}
	}
	return p.contents(dirs, s.listShortcuts)
}

// 发布后不再修改 tiles map，桌面刷新和设置预览可共享同一份只读快照。
func (s *desktopFenceService) editPanels(edit func(*DesktopPanelSettings) error) error {
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	if s.saveSetting == nil {
		return errFenceUnsupported
	}
	s.mu.Lock()
	p := s.panels
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return errFenceLayerNotRunning
	}
	p.Tiles = maps.Clone(p.Tiles)
	if p.Tiles == nil {
		p.Tiles = map[string]DesktopTileOption{}
	}
	if err := edit(&p); err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	s.saveSetting(settingDesktopPanels, string(raw))
	s.mu.Lock()
	s.panels = p
	visible := s.enabled && len(s.specs) > 0 || len(p.kinds()) > 0 || len(s.widgets.enabledKinds()) > 0
	s.mu.Unlock()
	if visible {
		s.startLayer()
		s.startPolling()
		return s.refresh()
	}
	s.stopPolling()
	s.mu.Lock()
	s.lastKey = ""
	s.mu.Unlock()
	s.stopLayer()
	return nil
}

func (s *desktopFenceService) updatePanel(kind, action string, value bool) error {
	return s.editPanels(func(p *DesktopPanelSettings) error {
		if !p.registry.supports(kind) {
			return errors.New("图块不存在或插件未启用")
		}
		t := p.Tiles[kind]
		switch action {
		case "visible":
			if isWidgetKind(kind) {
				return errors.New("请用小组件设置更改显示状态")
			}
			t.Visible = value
		case "locked":
			// 锁定自动摆放的格子时也记住它的位置，防止其他格子的增减改变它。
			if value && !t.Placed {
				s.mu.Lock()
				for _, w := range s.displayed {
					if w.Kind == kind {
						t.Placed, t.X, t.Y = true, w.X, w.Y
						break
					}
				}
				s.mu.Unlock()
			}
			t.Locked = value
		case "reset":
			t.Locked, t.Placed, t.X, t.Y = false, false, 0, 0
		default:
			return errors.New("未知的桌面操作")
		}
		p.Tiles[kind] = t
		return nil
	})
}

func (s *desktopFenceService) rememberTile(kind string, x, y int) {
	err := s.placeTile(kind, x, y)
	if err == nil && s.onPosition != nil {
		s.onPosition(kind, x, y)
	}
}

func (s *desktopFenceService) placeTile(kind string, x, y int) error {
	return s.editPanels(func(p *DesktopPanelSettings) error {
		t := p.Tiles[kind]
		visible := t.Visible
		if isWidgetKind(kind) {
			s.mu.Lock()
			visible = slices.Contains(s.widgets.enabledKinds(), kind)
			s.mu.Unlock()
		}
		if t.Locked || !p.registry.supports(kind) || !visible {
			return errors.New("格子已锁定或隐藏")
		}
		t.Placed, t.X, t.Y = true, x, y
		p.Tiles[kind] = t
		return nil
	})
}

func (s *desktopFenceService) setTileScale(kind string, percent int) error {
	return s.editPanels(func(p *DesktopPanelSettings) error {
		if !p.registry.supports(kind) {
			return errors.New("图块不存在或插件未启用")
		}
		t := p.Tiles[kind]
		t.Scale = percent
		p.Tiles[kind] = t
		return nil
	})
}

func (s *desktopFenceService) setTileStyle(kind, style string) error {
	if desktopStyle(style) != style {
		return errors.New("未知桌面样式")
	}
	return s.editPanels(func(p *DesktopPanelSettings) error {
		keys := []string{kind}
		if strings.HasPrefix(kind, "plugin:") && p.registry != nil {
			keys = nil
			id := strings.TrimPrefix(kind, "plugin:")
			for k := range p.registry.tiles {
				if (id == plugin.Panels && panelTitles[k] != "") || (id == plugin.Widgets && isWidgetKind(k)) || strings.HasPrefix(k, id+":") {
					keys = append(keys, k)
				}
			}
		}
		if len(keys) == 0 {
			return errors.New("请先启用插件")
		}
		for _, key := range keys {
			if !p.registry.supports(key) {
				return errors.New("图块不存在或插件未启用")
			}
			t := p.Tiles[key]
			t.Style = style
			p.Tiles[key] = t
		}
		return nil
	})
}

func (s *desktopFenceService) changePanelSource(path string) error {
	return s.changePluginSource(plugin.Panels, path)
}

func (s *desktopFenceService) changePluginSource(id, path string) error {
	path = strings.TrimSpace(path)
	if path != "" {
		if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.ContainsAny(path, "\r\n") {
			return errors.New("请选择本机目录")
		}
		path = filepath.Clean(path)
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return errors.New("所选目录不可用")
		}
	}
	return s.editPanels(func(p *DesktopPanelSettings) error {
		if p.registry == nil {
			return errPluginInactive
		}
		if id == plugin.Panels && p.registry.panels {
			p.Source = path
			return nil
		}
		for key, t := range p.registry.tiles {
			if strings.HasPrefix(key, id+":") && (t.Type == "files" || t.Type == "folders") {
				p.Sources = maps.Clone(p.Sources)
				if p.Sources == nil {
					p.Sources = map[string]string{}
				}
				if path == "" {
					delete(p.Sources, id)
				} else {
					p.Sources[id] = path
				}
				return nil
			}
		}
		return errPluginInactive
	})
}
