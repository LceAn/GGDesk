package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"GGDeskGo/internal/plugin"
)

func offlineTools(t *testing.T, dir string) *pluginStore {
	t.Helper()
	s := newPluginStore(dir, nil)
	s.offline = true
	s.fetch = func(_ plugin.Info) ([]byte, error) {
		t.Fatal("attempted a network install")
		return nil, nil
	}
	if err := s.load(); err != nil {
		t.Fatal(err)
	}
	return s
}

func changeTool(t *testing.T, a *App, id, action string) {
	t.Helper()
	ref, ok := a.plugins.catalogEntry(id)
	if !ok {
		t.Fatal(id)
	}
	if err := a.ManagePlugin(id, action, ref.SHA256); err != nil {
		t.Fatalf("%s %s: %v", action, id, err)
	}
}

func TestExtensionWindowSwitcherGate(t *testing.T) {
	a := &App{plugins: offlineTools(t, t.TempDir())}
	list, activate := listOpenWindows, activateOpenWindow
	t.Cleanup(func() { listOpenWindows, activateOpenWindow = list, activate })
	calls := 0
	listOpenWindows = func() []OpenWindow {
		calls++
		return []OpenWindow{{Title: "Fixture", Hwnd: 83}}
	}
	denied := errors.New("foreground not allowed")
	activateOpenWindow = func(id int64) error {
		calls++
		if id != 83 {
			return denied
		}
		return nil
	}
	for _, enabled := range []bool{true, false, true} {
		if enabled {
			changeTool(t, a, "ggdesk.switcher", "enable")
		} else {
			changeTool(t, a, "ggdesk.switcher", "disable")
		}
		calls = 0
		items := a.ListOpenWindows()
		if enabled {
			if len(items) != 1 || a.ActivateWindow(items[0].Hwnd) != nil || !errors.Is(a.ActivateWindow(99), denied) || calls != 3 {
				t.Fatal("window switch did not preserve target or rejection")
			}
		} else if len(items) != 0 || !errors.Is(a.ActivateWindow(83), errPluginInactive) || calls != 0 {
			t.Fatal("disabled switcher called the OS")
		}
	}
}

func TestExtensionSelectionFailureIsAtomic(t *testing.T) {
	dir := t.TempDir()
	a := &App{plugins: offlineTools(t, dir)}
	a.plugins.dir = filepath.Join(dir, ".tools-v1", "not-a-directory")
	for _, action := range []string{"disable", "uninstall"} {
		if err := a.ManagePlugin("ggdesk.calc", action, ""); err == nil {
			t.Fatal("expected persistence failure", action)
		}
		if !a.extensionEnabled("ggdesk.calc") || !a.plugins.installed["ggdesk.calc"].enabled {
			t.Fatal("failed change altered running selection")
		}
	}
	a.plugins = offlineTools(t, dir)
	if !a.extensionEnabled("ggdesk.calc") {
		t.Fatal("failed change persisted")
	}
}

func TestExtensionOfflineMigrationAndRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plugins")
	started := time.Now()
	a := &App{plugins: offlineTools(t, dir)}
	t.Logf("first load with 15 defaults: %s", time.Since(started))
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != ".tools-v1" {
		t.Fatalf("first-run writes: %v, %v", files, err)
	}
	for _, entry := range a.ListPlugins() {
		ref := entry.Info
		if !strings.HasPrefix(ref.ID, "ggdesk.") {
			continue
		}
		want := slices.Contains(starterTools, ref.Tool)
		if !entry.Offline || entry.Installed != want || entry.Enabled != want || a.extensionEnabled(ref.ID) != want || entry.Issue != "" {
			t.Fatalf("migration %s: %#v", ref.ID, entry)
		}
		if !want {
			changeTool(t, a, ref.ID, "install")
		}
		if !a.extensionEnabled(ref.ID) {
			t.Fatal("not active", ref.ID)
		}
	}
	changeTool(t, a, "ggdesk.calc", "disable")
	changeTool(t, a, "ggdesk.web", "uninstall")
	changeTool(t, a, "ggdesk.clipboard", "disable")
	a.plugins = offlineTools(t, dir)
	for _, id := range []string{"ggdesk.calc", "ggdesk.web", "ggdesk.clipboard"} {
		if a.extensionEnabled(id) {
			t.Fatal("re-enabled", id)
		}
	}
	if _, found := a.plugins.installed["ggdesk.web"]; found {
		t.Fatal("removed plugin reinstalled")
	}
	if !a.extensionEnabled("ggdesk.notes") {
		t.Fatal("user-installed plugin disappeared")
	}
	path := a.plugins.path("ggdesk.clipboard", false)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.ManagePlugin("ggdesk.clipboard", "enable", ""); err == nil {
		t.Fatal("accepted modified package")
	}
	a.plugins = offlineTools(t, dir)
	if a.plugins.installed["ggdesk.clipboard"].issue == "" {
		t.Fatal("missing integrity issue")
	}
	changeTool(t, a, "ggdesk.clipboard", "install")
	if a.extensionEnabled("ggdesk.clipboard") {
		t.Fatal("repair changed disabled state")
	}
	changeTool(t, a, "ggdesk.clipboard", "enable")
	if !a.extensionEnabled("ggdesk.clipboard") {
		t.Fatal("repair failed")
	}
}

func TestExtensionAutoUpdateLifecycle(t *testing.T) {
	a := &App{plugins: offlineTools(t, t.TempDir()), ctx: context.Background()}
	a.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: map[string]string{settingUpdateChecked: "4102444800"}}, nil
	}
	defer a.syncUpdateChecks(true)
	check := func(enabled bool) {
		t.Helper()
		a.mu.Lock()
		running := a.stopUpdates != nil
		a.mu.Unlock()
		state := a.GetUpdateState()
		if running != enabled || state.AutoCheck != enabled || state.Current != appVersion {
			t.Fatalf("want active=%v, watch=%v state=%+v", enabled, running, state)
		}
	}
	a.syncUpdateChecks(false)
	check(true)
	changeTool(t, a, "ggdesk.updates", "disable")
	check(false)
	changeTool(t, a, "ggdesk.updates", "enable")
	check(true)
	changeTool(t, a, "ggdesk.updates", "uninstall")
	check(false)
	changeTool(t, a, "ggdesk.updates", "install")
	check(true)
	a.syncUpdateChecks(true)
	a.syncUpdateChecks(false)
	if a.stopUpdates != nil {
		t.Fatal("update checks restarted during shutdown")
	}
}

func TestExtensionCommunitySearchPackage(t *testing.T) {
	dir := t.TempDir()
	a := &App{plugins: offlineTools(t, dir)}
	const sample = `{"api":1,"id":"local.docs","version":"1.0.0","name":"Reference","author":"test","summary":"Docs","searches":[{"title":"Queries","keyword":"docs","url":"https://example.org/search?q={q}"}]}`
	ref, err := a.plugins.preview([]byte(sample))
	if err != nil || !ref.Valid() || !slices.Equal(ref.Sites, []string{"example.org"}) {
		t.Fatal(err, ref)
	}
	if err := a.ManagePlugin(ref.ID, "import", ref.SHA256); err != nil {
		t.Fatal(err)
	}
	a.plugins = offlineTools(t, dir)
	var found bool
	for _, p := range a.ListPlugins() {
		if p.Info.ID == ref.ID {
			found = p.Enabled && len(p.Searches) == 1 && p.Searches[0].Keyword == "docs"
		}
	}
	if !found {
		t.Fatal("provider not loaded")
	}
	change := func(raw string) {
		t.Helper()
		if _, err := a.plugins.preview([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	for _, s := range []string{"http://example.org", "https://user@example.org", "https://example.org:443", "https://{q}.org", "https://localhost", "https://127.0.0.1", "https://example.org/{q}", "javascript:alert(1)"} {
		change(strings.ReplaceAll(sample, "https://example.org", s))
	}
	change(strings.ReplaceAll(sample, "local.docs", "ggdesk.audio"))
	change(strings.ReplaceAll(sample, `"searches"`, `"tool":"command","searches"`))
	change(strings.ReplaceAll(sample, `"searches"`, `"tiles":[],"searches"`))
	change(strings.ReplaceAll(sample, `"searches"`, `"script":"fake","searches"`))
	raw, err := officialPackages.ReadFile("plugins/packages/ggdesk.clipboard-1.0.0.ggplugin")
	if err != nil {
		t.Fatal(err)
	}
	change(string(bytes.Replace(raw, []byte("剪贴板历史"), []byte("伪装"), 1)))
	a.plugins.index = nil
	change(string(raw))
}

func TestExtensionClipboardConsentAndGate(t *testing.T) {
	a := &App{plugins: offlineTools(t, t.TempDir())}
	_, history := a.ReadClipboardHistory(true)
	_, current := a.ReadClipboardCurrentText(true)
	_, list := a.ListClipboardFavorites()
	_, save := a.SaveClipboardFavorite("example")
	_, remove := a.RemoveClipboardFavorite("example")
	for _, err := range []error{history, current, list, save, remove, a.OpenClipboardSettings(), a.ClearClipboardFavorites(true)} {
		if !errors.Is(err, errPluginInactive) {
			t.Fatalf("missing extension guard: %v", err)
		}
	}
	changeTool(t, a, clipboardExtensionID, "install")
	_, history = a.ReadClipboardHistory(false)
	_, current = a.ReadClipboardCurrentText(false)
	for _, err := range []error{history, current, a.ClearClipboardFavorites(false)} {
		if !errors.Is(err, errClipboardConsent) {
			t.Fatalf("missing confirmation: %v", err)
		}
	}
}

func TestExtensionShortcutOptionsAndUndo(t *testing.T) {
	a := newShortcutFixture(t)
	a.plugins = offlineTools(t, t.TempDir())
	if _, err := a.db.Exec(shortcutStyleSchema); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "sample.exe")
	insertShortcut(t, a, 1, "Demo", target, "file", 0)
	if err := a.SetShortcutDirectory(1, ".."); err == nil {
		t.Fatal("accepted relative path")
	}
	if err := a.SetShortcutDirectory(1, dir); err != nil {
		t.Fatal(err)
	}
	const icon = "data:image/png;base64,iVBORw0KGgo="
	if err := a.storeShortcutIcon(1, icon); err != nil {
		t.Fatal(err)
	}
	verify := func(want string) {
		t.Helper()
		got, err := a.ShortcutIconOverride(1)
		if err != nil || got != want {
			t.Fatal(err, got, want)
		}
	}
	verify(icon)
	s, err := a.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.directoryFor(s); err != nil || got != dir {
		t.Fatal(err, got)
	}
	s.ExePath = filepath.Join(dir, "another.exe")
	if got, err := a.directoryFor(s); err != nil || got != "" {
		t.Fatal("unrelated directory applied", err, got)
	}
	changeTool(t, a, customizeID, "disable")
	if _, err := a.ListShortcutStyles(); !errors.Is(err, errPluginInactive) {
		t.Fatal(err)
	}
	changeTool(t, a, customizeID, "enable")
	if err := a.DeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	verify("")
	if err := a.UndoDeleteShortcut(1); err != nil {
		t.Fatal(err)
	}
	verify(icon)
	if _, err := a.db.Exec("DELETE FROM shortcuts WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, a, 1, "Another", target, "file", 0)
	verify("")
}

func TestExtensionSmartSortGateAndCounts(t *testing.T) {
	a := newShortcutFixture(t)
	a.plugins = offlineTools(t, t.TempDir())
	for i, n := range []string{"A", "B", "Z", "P"} {
		insertShortcut(t, a, int64(i+1), n, "", "file", i)
	}
	if _, err := a.db.Exec(`UPDATE shortcuts SET is_pinned=id=4;
	UPDATE shortcuts SET last_run_at=datetime('now','localtime','-75 day'),run_count=8 WHERE id=2;
	UPDATE shortcuts SET last_run_at=datetime('now','localtime'),run_count=4 WHERE id=3;`); err != nil {
		t.Fatal(err)
	}
	if got := shortcutNames(t, a, "smart"); !slices.Equal(got, []string{"P", "Z", "B", "A"}) {
		t.Fatal(got)
	}
	if got := shortcutNames(t, a, "recent"); !slices.Equal(got, []string{"P", "Z", "B", "A"}) {
		t.Fatal(got)
	}
	report, err := a.UsageSummary()
	if err != nil || report.Week != 1 || report.Total != 4 || report.Used != 2 || report.Launches != 12 || report.Categories[0].Count != 12 || report.Applications[0].Name != "B" {
		t.Fatal(err, report)
	}
	changeTool(t, a, "ggdesk.insights", "disable")
	if got := shortcutNames(t, a, "smart"); !slices.Equal(got, []string{"P", "A", "B", "Z"}) {
		t.Fatal(got)
	}
	if got := shortcutNames(t, a, "recent"); !slices.Equal(got, []string{"P", "A", "B", "Z"}) {
		t.Fatal(got)
	}
	if _, err := a.UsageSummary(); !errors.Is(err, errPluginInactive) {
		t.Fatal(err)
	}
	if usageSummary([]Shortcut{{RunCount: 100, LastRunAt: "invalid"}}, time.Now()).Week != 0 {
		t.Fatal("invalid last date")
	}
}

func TestExtensionHarnessBlocksHostActions(t *testing.T) {
	const host = "127.0.0.1:8080"
	called := false
	h := harnessLocalOnly(host, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	for _, pair := range [][2]string{{"GetOverview", "https://outside.example"}, {"SetAudioVolume", ""}, {"ReadClipboardHistory", ""}, {"LaunchShortcut", ""}, {"SetDesktopTile", ""}, {"RunCommand", ""}} {
		req := httptest.NewRequest("POST", "http://"+host+"/call?m="+pair[0], nil)
		req.Header.Set("Origin", pair[1])
		h.ServeHTTP(httptest.NewRecorder(), req)
		if called {
			t.Fatal(pair)
		}
	}
}
