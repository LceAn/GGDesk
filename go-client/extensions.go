package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"GGDeskGo/internal/plugin"
)

// Migration only: keep the existing launch actions available. A disabled or
// removed tool is never repaired or reinstalled by a later launch.
var starterTools = []string{
	"calc", "web", "files", "switcher", "command", "system", "corners", "ai",
	"taskbar", "customize", "insights", "runas", "language", "audio", "updates",
}

// Keep the initial selection in one file, not 15 extracted copies. Each
// enabled entry still requires a package matching this build's pinned index.
// An installation with a separate file always owns its own lifecycle.
func (s *pluginStore) seedTools() error {
	marker := filepath.Join(s.dir, ".tools-v1")
	raw, err := readPluginFile(marker)
	initial := errors.Is(err, fs.ErrNotExist)
	selected := make(map[string]bool)
	switch {
	case initial:
		for _, tool := range starterTools {
			selected[tool] = true
		}
	case err != nil:
		return err
	case strings.TrimSpace(string(raw)) == "1":
		return nil // Earlier builds already extracted their selection.
	case json.Unmarshal(raw, &selected) != nil || selected == nil:
		return errors.New("默认插件记录损坏，请通过插件页手动安装")
	}
	for _, tool := range starterTools {
		enabled, exists := selected[tool]
		id := "ggdesk." + tool
		if _, separate := s.installed[id]; separate || !exists {
			continue
		}
		info, ok := s.catalogEntry(id)
		if !ok || info.Tool != tool {
			return errors.New("官方扩展目录缺失：" + id)
		}
		data, err := officialPackages.ReadFile("plugins/packages/" + info.Filename())
		if err != nil {
			return err
		}
		p, err := s.validate(data, id)
		if err != nil {
			return err
		}
		p.embedded, p.enabled = true, enabled
		s.installed[id] = p
	}
	if initial {
		return s.saveStarterSelection()
	}
	return nil
}

func (s *pluginStore) saveStarterSelection() error {
	selected := make(map[string]bool)
	for _, p := range s.installed {
		if p.embedded {
			selected[p.manifest.Tool] = p.enabled
		}
	}
	raw, err := json.Marshal(selected)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	return writePluginFile(s.dir, filepath.Join(s.dir, ".tools-v1"), raw)
}

func (s *pluginStore) hasOfflinePackage(info plugin.Info) bool {
	return s.offline && strings.HasPrefix(info.ID, "ggdesk.") || s.offlinePath(info) != ""
}

// Tools that handle private data require a positively verified package.
func (a *App) extensionEnabled(id string) bool {
	return a.plugins != nil && a.pluginActive(id)
}

func (a *App) requireExtension(id string) error {
	if !a.extensionEnabled(id) {
		return errPluginInactive
	}
	return nil
}
