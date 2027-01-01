package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"GGDeskGo/internal/plugin"
)

func pluginFixture(t *testing.T, id string) []byte {
	t.Helper()
	sub := "packages"
	if strings.HasPrefix(id, "demo.") {
		sub = "examples"
	}
	data, err := os.ReadFile(filepath.Join("plugins", sub, id+"-1.0.0.ggplugin"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func testDesktopRegistry(t *testing.T) *desktopRegistry {
	t.Helper()
	var all []plugin.Manifest
	for _, id := range []string{plugin.Panels, plugin.Widgets} {
		p, err := plugin.Parse(pluginFixture(t, id))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, p)
	}
	return newDesktopRegistry(all)
}

func TestPluginDownloadAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	s := newPluginStore(dir, nil)
	var active *desktopRegistry
	s.activate = func(r *desktopRegistry) { active = r }
	data := pluginFixture(t, plugin.Panels)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ggdesk.panels-1.0.0.ggplugin" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	s.fetch = func(i plugin.Info) ([]byte, error) {
		requests++
		response, err := server.Client().Get(server.URL + "/" + i.Filename())
		if err != nil {
			return nil, err
		}
		return readPluginResponse(response)
	}
	if err := s.load(); err != nil || len(active.tiles) != 0 || len(s.list()) < 2 || requests != 0 {
		t.Fatal(err, active)
	}
	if err := s.change(plugin.Panels, "install", ""); err != nil {
		t.Fatal(err)
	}
	if !active.supports("documents") || active.supports("clock") || requests != 1 {
		t.Fatal("plugin activation was not independent")
	}
	if err := s.change(plugin.Panels, "disable", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err != nil || active.panels || !s.list()[0].Installed || s.list()[0].Enabled {
		t.Fatal("disabled state was not restored")
	}
	if err := s.change(plugin.Panels, "enable", ""); err != nil || !active.panels {
		t.Fatal(err)
	}
	if err := s.change(plugin.Panels, "uninstall", ""); err != nil || active.panels || s.list()[0].Installed {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatal("toggling fetched a package")
	}
	s.sources = []string{"plugins/packages"}
	if !s.list()[1].Offline {
		t.Fatal("local packages missing")
	}
	if err := s.change(plugin.Widgets, "install", ""); err != nil || !active.supports("weather") || active.panels || requests != 1 {
		t.Fatal("offline install", err)
	}
	if err := s.load(); err != nil || !active.widgets {
		t.Fatal("restart", err)
	}
	if err := os.WriteFile(s.path(plugin.Widgets, true), append(pluginFixture(t, plugin.Widgets), ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err != nil || active.widgets || s.list()[1].Issue == "" {
		t.Fatal("changed package activated")
	}
	if err := s.change(plugin.Widgets, "install", ""); err != nil || !active.widgets {
		t.Fatal("repair", err)
	}
}

func TestPluginDownloadDoesNotBlockOrInstallStaleCatalog(t *testing.T) {
	s := newPluginStore(t.TempDir(), nil)
	demo := pluginFixture(t, "demo.study")
	m, err := plugin.Parse(demo)
	if err != nil {
		t.Fatal(err)
	}
	info := m.Info(demo)
	catalog, _ := json.Marshal([]plugin.Info{info})
	if err := s.refreshCatalog(catalog); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	s.fetch = func(plugin.Info) ([]byte, error) {
		close(entered)
		<-release
		return demo, nil
	}
	if err := s.change(m.ID, "install", "wrong"); err == nil {
		t.Fatal("downloaded a different package than the one confirmed")
	}
	result := make(chan error, 1)
	go func() { result <- s.change(m.ID, "install", info.SHA256) }()
	select {
	case <-entered:
	case err := <-result:
		t.Fatalf("download did not start: %v", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("download did not start")
	}
	refreshed := make(chan error, 1)
	go func() {
		s.list()
		refreshed <- s.refreshCatalog([]byte("[]"))
	}()
	select {
	case err := <-refreshed:
		close(release)
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("catalog locked during download")
	}
	if err := <-result; err == nil || len(s.installed) != 0 {
		t.Fatal("installed after the package was removed from the catalog")
	}
}

func TestPluginBadInputAndDownload(t *testing.T) {
	s := newPluginStore(t.TempDir(), nil)
	raw := string(pluginFixture(t, "demo.study"))
	for _, body := range []string{
		raw + raw, strings.Repeat("x", plugin.MaxBytes+1),
		strings.Replace(raw, "demo.study", "../widgets", 1),
		strings.Replace(raw, "demo.study", "ggdesk.widgets", 1),
		strings.Replace(raw, "demo.study", "ggdesk.other", 1),
		strings.Replace(raw, "countdown", "js", 1),
		strings.Replace(raw, "2027-06-07", "2027-02-29", 1),
		strings.Replace(raw, "exam", "books", 1),
		strings.Replace(raw, `"api": 1`, `"api": 2`, 1),
		strings.Replace(raw, `"api": 1`, `"api":1,"command":"test"`, 1),
	} {
		if _, err := s.preview([]byte(body)); err == nil {
			t.Fatalf("unexpected valid plugin: %.100s", body)
		}
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{404, raw}, {302, raw}, {200, raw}, {200, strings.Repeat("x", plugin.MaxBytes+1)}, {200, string(pluginFixture(t, plugin.Panels)) + " "}} {
		s.fetch = func(plugin.Info) ([]byte, error) {
			return readPluginResponse(&http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))})
		}
		if err := s.change(plugin.Panels, "install", ""); err == nil || len(s.installed) > 0 {
			t.Fatal("bad download installed")
		}
	}
	if err := s.change("../demo", "uninstall", ""); err == nil {
		t.Fatal("invalid id accepted")
	}
}

func TestPluginLocalPreviewCustomTilesAndPersistence(t *testing.T) {
	root := t.TempDir()
	s := newPluginStore(filepath.Join(root, "plugins"), nil)
	var registry *desktopRegistry
	s.activate = func(r *desktopRegistry) { registry = r }
	raw := pluginFixture(t, "demo.study")
	info, err := s.preview(raw)
	if err != nil || info.ID != "demo.study" || len(s.installed) != 0 {
		t.Fatal("preview", err)
	}
	if err := s.change(info.ID, "import", "wrong"); err == nil {
		t.Fatal("preview mismatch")
	}
	if _, err := s.preview(raw); err != nil {
		t.Fatal(err)
	}
	if err := s.change(info.ID, "import", info.SHA256); err != nil {
		t.Fatal(err)
	}
	if _, err := s.preview(raw); err == nil {
		t.Fatal("duplicate id")
	}
	if err := s.load(); err != nil || len(registry.tiles) != 2 {
		t.Fatal("custom plugin missing after restart")
	}
	p := parseDesktopPanels(`{"tiles":{"demo.study:books":{"visible":true},"demo.study:exam":{"visible":true},"recent":{"visible":true}}}`)
	p.registry = registry
	if err := os.WriteFile(filepath.Join(root, "Test.epub"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	items, issues := p.contents([]string{root}, func(string) ([]panelItem, error) { t.Fatal("inactive plugin queried shortcuts"); return nil, nil })
	if len(issues) > 0 || len(items["demo.study:books"]) != 1 {
		t.Fatal(items, issues)
	}
	widgets := p.arrange(DesktopWidgetSettings{Clock: true}, FenceGrid{Width: 1200, Height: 800, SpacingX: 76, SpacingY: 84}, nil, nil)
	if len(widgets) != 2 || widgets[1].Title != "考试倒计时" || !widgets[1].isWidget() || daysUntil(widgets[1].date, time.Date(2027, 6, 5, 23, 30, 0, 0, time.Local)) != 2 {
		t.Fatalf("%+v", widgets)
	}
	if err := s.change(info.ID, "uninstall", ""); err != nil || len(registry.tiles) != 0 {
		t.Fatal(err)
	}
	p.registry = registry
	if len(p.kinds()) != 0 {
		t.Fatal("uninstalled plugin still displayed")
	}
	t.Logf("custom tiles: %s / %s", widgets[0].Kind, widgets[1].Kind)
}

func TestPluginCatalogConsistent(t *testing.T) {
	s := newPluginStore(t.TempDir(), []string{"plugins/packages"})
	files, err := filepath.Glob("plugins/packages/*.ggplugin")
	if err != nil || len(files) != len(s.index) {
		t.Fatalf("regenerate catalog: %v", err)
	}
	for _, i := range s.index {
		data, err := readPluginFile(s.offlinePath(i))
		if err != nil {
			t.Fatal(err)
		}
		m, err := s.validate(data, i.ID)
		if err != nil || !reflect.DeepEqual(m.info, i) {
			t.Fatal(i.ID, err)
		}
	}
}

func TestPluginCommunityUpgradeAndReceipt(t *testing.T) {
	dir := t.TempDir()
	s := newPluginStore(dir, nil)
	base := pluginFixture(t, "demo.study")
	makeRelease := func(version string) ([]byte, plugin.Info) {
		raw := bytes.Replace(base, []byte("1.0.0"), []byte(version), 1)
		m, err := plugin.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return raw, m.Info(raw)
	}
	first, v1 := makeRelease("1.9.0")
	next, v2 := makeRelease("1.10.0")
	s.builtin = append(s.builtin, v1)
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	s.fetch = func(plugin.Info) ([]byte, error) { return first, nil }
	if err := s.change(v1.ID, "install", v1.SHA256); err != nil {
		t.Fatal(err)
	}
	publish := func(info plugin.Info) {
		raw, _ := json.Marshal([]plugin.Info{info})
		if err := s.refreshCatalog(raw); err != nil {
			t.Fatal(err)
		}
	}
	entry := func() PluginEntry {
		for _, p := range s.list() {
			if p.Info.ID == v1.ID {
				return p
			}
		}
		t.Fatal("plugin missing")
		return PluginEntry{}
	}
	publish(v2)
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	if p := entry(); !p.Enabled || p.Info.Version != v1.Version || p.Update == nil || p.Update.Version != v2.Version {
		t.Fatal("old version must remain usable until the upgrade is confirmed", p)
	}
	if err := s.change(v1.ID, "update", ""); err == nil {
		t.Fatal("accepted an update without confirmation")
	}
	if err := s.change(v1.ID, "update", v2.SHA256); err == nil || entry().Info.Version != v1.Version {
		t.Fatal("wrong download replaced original package")
	}
	if err := s.change(v1.ID, "disable", ""); err != nil {
		t.Fatal(err)
	}
	s.fetch = func(plugin.Info) ([]byte, error) { return next, nil }
	if err := s.change(v1.ID, "update", v2.SHA256); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err != nil || entry().Enabled || entry().Info.Version != v2.Version || entry().Update != nil {
		t.Fatal("upgrade changed enabled state", err)
	}
	publish(v1)
	if err := s.change(v1.ID, "update", v1.SHA256); err == nil || entry().Update != nil {
		t.Fatal("offered a downgrade")
	}
	if err := s.change(v1.ID, "enable", ""); err != nil || !entry().Enabled {
		t.Fatal("cached catalog invalidated updated package", err)
	}
	if err := os.WriteFile(s.path(v1.ID, true), first, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err != nil || entry().Enabled || entry().Issue == "" {
		t.Fatal("modified package survived restart", err)
	}
	if err := s.change(v1.ID, "uninstall", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.receipt(v1.ID)); !os.IsNotExist(err) {
		t.Fatal("uninstall left a receipt")
	}
}

func TestPluginManualRefreshAndOfflineCache(t *testing.T) {
	dir := t.TempDir()
	s := newPluginStore(dir, nil)
	demo := pluginFixture(t, "demo.study")
	m, err := plugin.Parse(demo)
	if err != nil {
		t.Fatal(err)
	}
	info := m.Info(demo)
	fakeOfficial := s.index[0]
	fakeOfficial.SHA256 = info.SHA256
	catalog, err := json.Marshal([]plugin.Info{fakeOfficial, info})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := readCatalogResponse(&http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(catalog))})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.refreshCatalog(raw); err != nil {
		t.Fatal(err)
	}
	if len(s.installed) > 0 {
		t.Fatal("index refresh installed a package")
	}
	if p, _ := s.catalogEntry(plugin.Panels); p.SHA256 == fakeOfficial.SHA256 {
		t.Fatal("remote index replaced a built-in checksum")
	}
	for _, bad := range []string{"null", "{}", strings.Replace(string(raw), "demo.study", "../escape", 1), strings.Replace(string(raw), info.Version, "../test", -1)} {
		if s.refreshCatalog([]byte(bad)) == nil {
			t.Fatalf("bad index accepted: %s", bad)
		}
	}
	restarted := newPluginStore(dir, nil)
	if err := restarted.load(); err != nil {
		t.Fatal(err)
	}
	if ref, ok := restarted.catalogEntry(info.ID); !ok || !reflect.DeepEqual(info, ref) {
		t.Fatal("cached index lost")
	}
	restarted.fetch = func(plugin.Info) ([]byte, error) { return demo, nil }
	if err := restarted.change(info.ID, "install", ""); err != nil {
		t.Fatal(err)
	}
	if err := restarted.load(); err != nil || restarted.installed[info.ID].issue != "" || !restarted.installed[info.ID].enabled {
		t.Fatal("custom install lost")
	}
	if err := restarted.change(info.ID, "uninstall", ""); err != nil {
		t.Fatal(err)
	}
	info.Permissions = []string{"desktop"}
	catalog, _ = json.Marshal([]plugin.Info{info})
	if err := restarted.refreshCatalog(catalog); err != nil {
		t.Fatal(err)
	}
	if err := restarted.change(info.ID, "install", ""); err == nil {
		t.Fatal("permission mismatch installed")
	}
}
