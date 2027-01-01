package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"GGDeskGo/internal/plugin"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Standalone updates have no package directory. Keep an offline mirror of
// official definitions; installing still verifies the pinned index.
//
//go:embed plugins/catalog.json
var pluginIndex []byte

//go:embed plugins/packages/ggdesk.*.ggplugin
var officialPackages embed.FS

const pluginBase = "https://raw.githubusercontent.com/LceAn/GGDesk/main/go-client/plugins/packages/"

type PluginEntry struct {
	Info      plugin.Info     `json:"info"`
	Update    *plugin.Info    `json:"update,omitempty"`
	Installed bool            `json:"installed"`
	Enabled   bool            `json:"enabled"`
	Catalog   bool            `json:"catalog"`
	Offline   bool            `json:"offline"`
	Issue     string          `json:"issue,omitempty"`
	Tiles     []plugin.Tile   `json:"tiles,omitempty"`
	Searches  []plugin.Search `json:"searches,omitempty"`
}

type installedPlugin struct {
	manifest plugin.Manifest
	info     plugin.Info
	enabled  bool
	embedded bool
	issue    string
}

type pluginStore struct {
	mu        sync.Mutex
	dir       string
	sources   []string
	index     []plugin.Info
	builtin   []plugin.Info
	installed map[string]installedPlugin
	pending   []byte
	fetch     func(plugin.Info) ([]byte, error)
	activate  func(*desktopRegistry)
	active    atomic.Pointer[map[string]bool]
	offline   bool
}

func localPluginDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "plugins", "packages"))
	}
	return append(dirs, filepath.Join(projectRoot(), "go-client", "plugins", "packages"), filepath.Join(projectRoot(), "plugins", "packages"))
}

func (a *App) startDesktopPlugins() error {
	a.connectDesktopPanels()
	a.plugins = newPluginStore(filepath.Join(dataDir(), "plugins"), localPluginDirs())
	a.plugins.offline = true
	a.plugins.activate = a.fence.setRegistry
	if err := a.plugins.load(); err != nil {
		a.fence.setRegistry(newDesktopRegistry(nil))
		return err
	}
	return nil
}

func newPluginStore(dir string, sources []string) *pluginStore {
	s := &pluginStore{dir: dir, sources: sources, installed: map[string]installedPlugin{}, fetch: downloadPlugin}
	if err := json.Unmarshal(pluginIndex, &s.index); err != nil {
		panic(err)
	}
	s.builtin = slices.Clone(s.index)
	return s
}

func readPlugin(reader io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, plugin.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > plugin.MaxBytes {
		return nil, errors.New("插件包超过 64 KiB")
	}
	return raw, nil
}

func readPluginFile(path string) ([]byte, error) {
	stat, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || stat.Size() > plugin.MaxBytes {
		return nil, errors.New("无效的插件文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readPlugin(f)
}

var pluginHTTP = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func downloadPlugin(entry plugin.Info) ([]byte, error) {
	resp, err := pluginHTTP.Get(pluginBase + entry.Filename())
	if err != nil {
		return nil, fmt.Errorf("下载失败：%w", err)
	}
	return readPluginResponse(resp)
}

func readPluginResponse(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("插件下载失败（HTTP %d），可导入本地插件包", resp.StatusCode)
	}
	return readPlugin(resp.Body)
}

func (s *pluginStore) catalogEntry(id string) (plugin.Info, bool) {
	for _, entry := range s.index {
		if entry.ID == id {
			return entry, true
		}
	}
	return plugin.Info{}, false
}

func parsePackage(raw []byte, id string) (installedPlugin, error) {
	m, err := plugin.Parse(raw)
	if err != nil {
		return installedPlugin{}, err
	}
	if id != "" && m.ID != id {
		return installedPlugin{}, errors.New("插件标识与目标不符")
	}
	if !filepath.IsLocal(m.ID + ".ggplugin") {
		return installedPlugin{}, errors.New("插件标识无效")
	}
	info := m.Info(raw)
	return installedPlugin{manifest: m, info: info, enabled: true}, nil
}

func (s *pluginStore) validate(raw []byte, id string) (installedPlugin, error) {
	p, err := parsePackage(raw, id)
	if err != nil {
		return installedPlugin{}, err
	}
	ref, known := s.catalogEntry(p.info.ID)
	if !known && strings.HasPrefix(p.info.ID, "ggdesk.") {
		return installedPlugin{}, errors.New("此版本未包含该官方插件")
	}
	if known && !reflect.DeepEqual(p.info, ref) {
		return installedPlugin{}, errors.New("插件版本或校验值与目录不符，请重新安装")
	}
	return p, nil
}

func (s *pluginStore) receipt(id string) string {
	return filepath.Join(s.dir, id+".sha256")
}

// The public directory can advance independently of what a user approved.
func (s *pluginStore) validateInstalled(raw []byte, id string) (installedPlugin, error) {
	if strings.HasPrefix(id, "ggdesk.") {
		return s.validate(raw, id)
	}
	p, err := parsePackage(raw, id)
	if err != nil {
		return installedPlugin{}, err
	}
	digest, err := readPluginFile(s.receipt(id))
	if err != nil || string(digest) != p.info.SHA256 {
		return installedPlugin{}, errors.New("插件与安装时确认的内容不符，请重新安装或导入")
	}
	return p, nil
}

func (s *pluginStore) path(id string, enabled bool) string {
	name := id + ".ggplugin"
	if !enabled {
		name += ".off"
	}
	return filepath.Join(s.dir, name)
}

func (s *pluginStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.installed = map[string]installedPlugin{}
	s.index = slices.Clone(s.builtin)
	for _, file := range entries {
		name := file.Name()
		enabled := !strings.HasSuffix(name, ".off")
		id, ok := strings.CutSuffix(strings.TrimSuffix(name, ".off"), ".ggplugin")
		if !ok || !plugin.ValidID(id) || !filepath.IsLocal(name) || !file.Type().IsRegular() {
			continue
		}
		raw, err := readPluginFile(filepath.Join(s.dir, name))
		var pkg installedPlugin
		if err == nil {
			pkg, err = s.validateInstalled(raw, id)
		}
		if err != nil {
			pkg.info = plugin.Info{ID: id, Name: id}
			pkg.issue = err.Error()
		}
		pkg.enabled = enabled
		s.installed[id] = pkg
	}
	s.loadCachedIndex()
	if s.offline {
		if err := s.seedTools(); err != nil {
			s.publishActive()
			return err
		}
	}
	s.publish()
	return nil
}

func (s *pluginStore) offlinePath(info plugin.Info) string {
	for _, dir := range s.sources {
		p := filepath.Join(dir, info.Filename())
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

func (s *pluginStore) list() []PluginEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []PluginEntry
	for _, ref := range s.index {
		p, exists := s.installed[ref.ID]
		entry := PluginEntry{Info: ref, Catalog: true, Offline: s.hasOfflinePackage(ref), Installed: exists, Enabled: p.enabled && p.issue == "", Issue: p.issue, Tiles: p.manifest.Tiles, Searches: p.manifest.Searches}
		if exists && p.issue == "" {
			entry.Info = p.info
			if newerPlugin(ref, p.info) {
				entry.Update = &ref
			}
		}
		result = append(result, entry)
	}
	var extra []string
	for id := range s.installed {
		if _, ok := s.catalogEntry(id); !ok {
			extra = append(extra, id)
		}
	}
	slices.Sort(extra)
	for _, id := range extra {
		p := s.installed[id]
		result = append(result, PluginEntry{Info: p.info, Installed: true, Enabled: p.enabled && p.issue == "", Issue: p.issue, Tiles: p.manifest.Tiles, Searches: p.manifest.Searches})
	}
	return result
}

// Publish an immutable snapshot. No rendering thread needs the plugin manager lock.
func (s *pluginStore) publishActive() {
	active := map[string]bool{}
	for _, p := range s.installed {
		if p.enabled && p.issue == "" {
			active[p.info.ID] = true
		}
	}
	s.active.Store(&active)
}

func (s *pluginStore) publish() {
	s.publishActive()
	if s.activate != nil {
		var enabled []plugin.Manifest
		for _, p := range s.installed {
			if p.enabled && p.issue == "" && len(p.manifest.Tiles) > 0 {
				enabled = append(enabled, p.manifest)
			}
		}
		s.activate(newDesktopRegistry(enabled))
	}
}

func (s *pluginStore) preview(raw []byte) (plugin.Info, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = nil
	p, err := s.validate(raw, "")
	if err != nil {
		return plugin.Info{}, err
	}
	if old, ok := s.installed[p.info.ID]; ok && old.issue == "" {
		return plugin.Info{}, errors.New("同名插件已安装，请先卸载旧版")
	}
	s.pending = bytes.Clone(raw)
	return p.info, nil
}

// Do not stall ListPlugins or unrelated changes on a slow connection.
func (s *pluginStore) acquire(id, checksum string, update bool) ([]byte, plugin.Info, error) {
	s.mu.Lock()
	ref, ok := s.catalogEntry(id)
	old, exists := s.installed[id]
	s.mu.Unlock()
	if !ok {
		return nil, ref, errors.New("插件不在目录中")
	}
	if checksum != "" && ref.SHA256 != checksum {
		return nil, ref, errors.New("插件目录已变化，请重新确认安装")
	}
	if update {
		if checksum == "" || !exists || old.issue != "" || !newerPlugin(ref, old.info) {
			return nil, ref, errors.New("没有可用的插件更新，请刷新目录")
		}
	} else if exists && old.issue == "" {
		return nil, ref, errors.New("插件已安装")
	}
	if s.offline && strings.HasPrefix(ref.ID, "ggdesk.") {
		raw, err := officialPackages.ReadFile("plugins/packages/" + ref.Filename())
		return raw, ref, err
	}
	if local := s.offlinePath(ref); local != "" {
		raw, err := readPluginFile(local)
		return raw, ref, err
	}
	raw, err := s.fetch(ref)
	return raw, ref, err
}

func (s *pluginStore) install(id string, raw []byte, checksum string, update bool) error {
	old, exists := s.installed[id]
	p, err := s.validate(raw, id)
	if err != nil {
		return err
	}
	if checksum != "" && p.info.SHA256 != checksum {
		return errors.New("插件包已更改，请重新选择")
	}
	if update {
		if !exists || old.issue != "" || !newerPlugin(p.info, old.info) {
			return errors.New("插件状态已变化，请重新确认更新")
		}
	} else if exists && old.issue == "" {
		return errors.New("插件已安装")
	}
	if exists {
		p.enabled = old.enabled
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	community := !strings.HasPrefix(id, "ggdesk.")
	if community {
		if err := writePluginFile(s.dir, s.receipt(id), []byte(p.info.SHA256)); err != nil {
			return err
		}
	}
	if err := writePluginFile(s.dir, s.path(id, p.enabled), raw); err != nil {
		if community {
			if exists && old.issue == "" {
				err = errors.Join(err, writePluginFile(s.dir, s.receipt(id), []byte(old.info.SHA256)))
			} else {
				_ = os.Remove(s.receipt(id))
			}
		}
		return err
	}
	s.installed[id] = p
	return nil
}

func writePluginFile(dir, target string, raw []byte) error {
	f, err := os.CreateTemp(dir, ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

func (s *pluginStore) change(id, action, checksum string) error {
	if !plugin.ValidID(id) || !filepath.IsLocal(id+".ggplugin") {
		return errors.New("插件标识无效")
	}
	var raw []byte
	var ref plugin.Info
	if action == "install" || action == "update" {
		var err error
		raw, ref, err = s.acquire(id, checksum, action == "update")
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, exists := s.installed[id]
	switch action {
	case "install", "import", "update":
		if action == "import" {
			raw, s.pending = s.pending, nil
			if len(raw) == 0 || checksum == "" {
				return errors.New("请重新选择插件包")
			}
		} else if latest, ok := s.catalogEntry(id); !ok || !reflect.DeepEqual(ref, latest) {
			return errors.New("插件目录已变化，请重新确认安装")
		}
		if err := s.install(id, raw, checksum, action == "update"); err != nil {
			return err
		}
	case "enable", "disable":
		if !exists || old.issue != "" {
			return errors.New("请先安装或修复此插件")
		}
		next := action == "enable"
		if next == old.enabled {
			return nil
		}
		if old.embedded {
			p := old
			p.enabled = next
			s.installed[id] = p
			break
		}
		source := s.path(id, old.enabled)
		if next {
			data, err := readPluginFile(source)
			if err != nil {
				return err
			}
			if fresh, err := s.validateInstalled(data, id); err != nil || fresh.info.SHA256 != old.info.SHA256 {
				return errors.New("插件文件已更改，请重新安装")
			}
		}
		if err := os.Rename(source, s.path(id, next)); err != nil {
			return err
		}
		old.enabled = next
		s.installed[id] = old
	case "uninstall":
		if !exists {
			return errors.New("该插件未安装")
		}
		if !old.embedded {
			if err := os.Remove(s.path(id, old.enabled)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		delete(s.installed, id)
		if !strings.HasPrefix(id, "ggdesk.") {
			_ = os.Remove(s.receipt(id))
		}
	default:
		return errors.New("未知的插件操作")
	}
	if old.embedded {
		if err := s.saveStarterSelection(); err != nil {
			s.installed[id] = old
			return err
		}
	}
	if len(old.manifest.Tiles) == 0 && len(s.installed[id].manifest.Tiles) == 0 {
		s.publishActive()
	} else {
		s.publish()
	}
	return nil
}

func (a *App) ListPlugins() []PluginEntry {
	if a.plugins == nil {
		return nil
	}
	return a.plugins.list()
}

func (a *App) ManagePlugin(id, action, checksum string) error {
	if a.plugins == nil {
		return errors.New("插件服务尚未就绪")
	}
	if err := a.plugins.change(id, action, checksum); err != nil {
		return err
	}
	if id == "ggdesk.corners" && a.corners != nil && a.ctx != nil {
		a.corners.apply(a.GetHotCornerSettings())
	}
	if id == "ggdesk.customize" {
		a.refreshStyledTiles()
	}
	if id == edgeID && a.ctx != nil {
		a.syncEdgeBar()
	}
	if id == "ggdesk.updates" && a.ctx != nil {
		a.syncUpdateChecks(false)
	}
	return nil
}

func (a *App) PreviewPluginFile() (plugin.Info, error) {
	if a.ctx == nil || a.plugins == nil {
		return plugin.Info{}, errors.New("插件服务尚未就绪")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "打开 GGDesk 插件", Filters: []wailsruntime.FileFilter{{DisplayName: "GGDesk 插件", Pattern: "*.ggplugin"}}})
	if err != nil || path == "" {
		return plugin.Info{}, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".ggplugin") {
		return plugin.Info{}, errors.New("请选择 .ggplugin 文件")
	}
	raw, err := readPluginFile(path)
	if err != nil {
		return plugin.Info{}, err
	}
	return a.plugins.preview(raw)
}
