package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const portableTestINI = "; keep this comment\r\n[Settings]\r\nhotkey=Ctrl+Alt+Q\r\nai_api_key = synthetic-key\r\n" +
	"theme = light\r\nscan_include_uwp = true\r\nmin_kb = 20\r\n" +
	"[Rules]\r\n# extra metadata\r\nlauncher_icon_size=44\r\nunknown = synthetic-private\r\n" +
	"enable_blacklist = True\r\ntarget_extensions=*.exe, .lnk\r\n[Other]\r\nmin_kb=900\r\nkeep=yes"

func portableTestWrite(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func portableFixture(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, sub := range []string{"config", "data"} {
		if err := os.Mkdir(sub, 0700); err != nil {
			t.Fatal(err)
		}
	}
	portableTestWrite(t, "config/config.ini", []byte(portableTestINI))
	portableTestWrite(t, "config/blocklist.txt", []byte("# note\r\nBeta.exe\r\nalpha.exe\r\nALPHA.EXE\r\n"))
	portableTestWrite(t, "config/prog_runtimes.txt", []byte{})
	portableTestWrite(t, "data/user_data.db", nil)
	if !strings.EqualFold(projectRoot(), dir) {
		t.Fatal("fixture escaped temporary directory")
	}
	return &App{plugins: &pluginStore{installed: map[string]installedPlugin{
		"ggdesk.portable": {enabled: true},
	}}}
}

func portableTestFiles(t *testing.T) map[string]string {
	t.Helper()
	entries, err := os.ReadDir("config")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join("config", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(data)
	}
	return files
}

func portableTestDocument(t *testing.T) PortableRules {
	t.Helper()
	doc, err := readPortableRules(configDir())
	if err != nil {
		t.Fatal(err)
	}
	doc.Rules["min_kb"] = "150"
	doc.Rules["enable_blacklist"] = "false"
	doc.Rules["target_extensions"] = ".exe"
	doc.Lists["blocklist"] = []string{"Z.exe", "  Beta.exe", "z.exe"}
	doc.Lists["ignored_dirs"] = []string{}
	doc.Lists["prog_runtimes"] = []string{"test.exe"}
	doc.Lists["bad_path_keywords"] = []string{"合成样本"}
	return doc
}

func portableTestJSON(t *testing.T, doc PortableRules) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func portableTestPreview(t *testing.T) PortableRulesPreview {
	t.Helper()
	path := filepath.Join(projectRoot(), "sample.json")
	portableTestWrite(t, path, portableTestJSON(t, portableTestDocument(t)))
	preview, err := previewPortableRules(path)
	if err != nil {
		t.Fatal(err)
	}
	return preview
}

func TestPortableExtensionGate(t *testing.T) {
	a := portableFixture(t)
	before := portableTestFiles(t)
	for _, store := range []*pluginStore{nil, {installed: map[string]installedPlugin{
		"ggdesk.portable": {enabled: false},
	}}} {
		a.plugins = store
		_, summary := a.GetPortableRulesSummary()
		_, export := a.ExportPortableRules()
		_, preview := a.PreviewPortableRules()
		_, stats := a.GetPortableIconCacheStats()
		for _, err := range []error{summary, export, preview, stats, a.ApplyPortableRules(PortableRules{}, "", false), a.ClearPortableIconCache(true)} {
			if !errors.Is(err, errPluginInactive) {
				t.Fatalf("unguarded call: %v", err)
			}
		}
	}
	if !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("disabled plugin changed configuration")
	}
}

func TestPortableExportPreviewAndApply(t *testing.T) {
	a := portableFixture(t)
	before := portableTestFiles(t)
	summary, err := a.GetPortableRulesSummary()
	if err != nil || summary.Version != 1 || summary.Rules != len(defaultRules)+1 ||
		summary.Lists["blocklist"] != 2 || summary.Lists["prog_runtimes"] != 0 || len(summary.Lists) != 4 {
		t.Fatalf("summary: %+v %v", summary, err)
	}
	path := filepath.Join(projectRoot(), "rules.JSON")
	if name, err := exportPortableRules(path); err != nil || name != "rules.JSON" {
		t.Fatalf("export: %q %v", name, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"settings", "hotkey", "ai_api_key", "synthetic-", "launcher_icon_size", "scan_include", "theme", "paths", "shortcuts"} {
		if strings.Contains(strings.ToLower(string(raw)), secret) {
			t.Fatalf("export leaked %q", secret)
		}
	}
	doc, err := decodePortableRules(raw)
	if err != nil || doc.Version != 1 || len(doc.Lists) != 4 || doc.Rules["min_kb"] != "20" ||
		doc.Rules["target_extensions"] != "*.exe, .lnk" || !slices.Equal(doc.Lists["blocklist"], []string{"alpha.exe", "Beta.exe"}) ||
		len(doc.Lists["prog_runtimes"]) != 0 || !slices.Equal(doc.Lists["ignored_dirs"], sortedUnique(defaultLists["ignored_dirs"])) {
		t.Fatalf("wrong document: %#v, %v", doc, err)
	}
	same, err := previewPortableRules(path)
	if err != nil || !reflect.DeepEqual(same.Before, same.After) {
		t.Fatalf("round trip: %v", err)
	}
	if err := a.ApplyPortableRules(same.After, same.Token, true); err != nil {
		t.Fatal(err)
	}
	p := portableTestPreview(t)
	if p.Token == "" || p.File != "sample.json" || !reflect.DeepEqual(p.Before, doc) ||
		!slices.Equal(p.After.Lists["blocklist"], []string{"Beta.exe", "Z.exe"}) {
		t.Fatal("preview does not describe the normalized changes")
	}
	if !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("export, preview or no-op changed files")
	}
	// A non-rule save and changes to the selected file must not change the confirmed snapshot.
	latest := strings.Replace(portableTestINI, "theme = light", "theme = dark", 1)
	portableTestWrite(t, "config/config.ini", []byte(latest))
	portableTestWrite(t, "sample.json", []byte("{}"))
	if err := a.ApplyPortableRules(p.After, p.Token, true); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(latest, "[Rules]\r\n", "[Rules]\r\nmin_kb = 150\r\n", 1)
	want = strings.Replace(want, "enable_blacklist = True", "enable_blacklist = false", 1)
	want = strings.Replace(want, "target_extensions=*.exe, .lnk", "target_extensions = .exe", 1)
	if got := portableTestFiles(t); len(got) != 5 || got["config.ini"] != want {
		t.Fatalf("unrelated INI bytes changed or staging files left behind: %q", got)
	}
	rules, lists, err := a.loadScanRules()
	if err != nil || rules["min_kb"] != "150" || rules["enable_blacklist"] != "false" ||
		rules["target_extensions"] != ".exe" || !reflect.DeepEqual(lists, p.After.Lists) {
		t.Fatalf("scanner readback: %v %v %v", rules, lists, err)
	}
	if err := a.ApplyPortableRules(p.After, p.Token, true); err == nil {
		t.Fatal("accepted a stale confirmation")
	}
}

func TestPortableRejectsInvalidAndStaleChanges(t *testing.T) {
	a := portableFixture(t)
	p := portableTestPreview(t)
	before := portableTestFiles(t)
	for _, err := range []error{
		a.ApplyPortableRules(p.After, p.Token, false),
		a.ApplyPortableRules(p.After, "", true),
		a.ApplyPortableRules(p.After, "other", true),
	} {
		if err == nil {
			t.Fatal("applied without valid confirmation")
		}
	}
	for name, edit := range map[string]func(*PortableRules){
		"version":      func(d *PortableRules) { d.Version++ },
		"missing":      func(d *PortableRules) { delete(d.Rules, "enable_blacklist") },
		"unexpected":   func(d *PortableRules) { d.Rules["hotkey"] = "Ctrl+Q" },
		"boolean":      func(d *PortableRules) { d.Rules["enable_blacklist"] = "1" },
		"negative":     func(d *PortableRules) { d.Rules["max_mb"] = "-1" },
		"overflow":     func(d *PortableRules) { d.Rules["max_mb"] = "2147483648" },
		"size order":   func(d *PortableRules) { d.Rules["min_kb"], d.Rules["max_mb"] = "1025", "1" },
		"threshold":    func(d *PortableRules) { d.Rules["dedup_threshold"] = "NaN" },
		"extensions":   func(d *PortableRules) { d.Rules["target_extensions"] = ".exe\n[Settings]" },
		"unknown list": func(d *PortableRules) { delete(d.Lists, "blocklist"); d.Lists["../data"] = []string{} },
		"null list":    func(d *PortableRules) { d.Lists["blocklist"] = nil },
		"newline":      func(d *PortableRules) { d.Lists["blocklist"] = []string{"one\rtwo"} },
		"separator":    func(d *PortableRules) { d.Lists["ignored_dirs"] = []string{"one\u2028two"} },
		"comment":      func(d *PortableRules) { d.Lists["blocklist"] = []string{"  #test"} },
		"long item":    func(d *PortableRules) { d.Lists["blocklist"] = []string{strings.Repeat("x", 4097)} },
		"too many":     func(d *PortableRules) { d.Lists["blocklist"] = make([]string, portableMaxItems+1) },
	} {
		t.Run(name, func(t *testing.T) {
			doc := portableTestDocument(t)
			edit(&doc)
			if _, err := decodePortableRules(portableTestJSON(t, doc)); err == nil {
				t.Fatal("preview accepted invalid document")
			}
			if err := a.ApplyPortableRules(doc, portableToken(p.Before, doc), true); err == nil {
				t.Fatal("apply bypassed validation")
			}
		})
	}
	raw := portableTestJSON(t, p.After)
	for _, invalid := range [][]byte{
		append(bytes.Clone(raw), []byte("{}")...),
		bytes.Replace(raw, []byte("{"), []byte(`{"settings":{},`), 1),
		bytes.Replace(raw, []byte("{"), []byte(`{"version":1,`), 1),
		bytes.Replace(raw, []byte(`"rules":{`), []byte(`"rules":{"min_kb":"2",`), 1),
		bytes.Replace(raw, []byte(`"lists":{`), []byte(`"lists":{"blocklist":[],`), 1),
		bytes.Replace(raw, []byte(`"lists"`), []byte(`"LISTS"`), 1),
		bytes.Replace(raw, []byte("Z.exe"), []byte{0xff}, 1),
		bytes.Repeat([]byte(" "), portableMaxBytes+1),
	} {
		if _, err := decodePortableRules(invalid); err == nil {
			t.Fatal("malformed JSON accepted")
		}
	}
	p.After.Rules["min_kb"] = "151"
	if err := a.ApplyPortableRules(p.After, p.Token, true); err == nil || !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("changed import or unconfirmed change was published")
	}
	p.After.Rules["min_kb"] = "150"
	if err := a.AppendListValue("blocklist", "parallel.exe"); err != nil {
		t.Fatal(err)
	}
	latest := portableTestFiles(t)
	if err := a.ApplyPortableRules(p.After, p.Token, true); err == nil || !maps.Equal(latest, portableTestFiles(t)) {
		t.Fatal("lost a local edit made after preview")
	}
}

func TestPortableExportExtension(t *testing.T) {
	portableFixture(t)
	path := filepath.Join(projectRoot(), "backup")
	if name, err := exportPortableRules(path); err != nil || name != "backup.json" {
		t.Fatalf("auto extension: %s %v", name, err)
	}
	if _, err := previewPortableRules(path + ".json"); err != nil {
		t.Fatal(err)
	}
	portableTestWrite(t, path+".json", []byte("other"))
	if _, err := exportPortableRules(path); err == nil {
		t.Fatal("overwrote an unconfirmed path")
	}
	if data, err := os.ReadFile(path + ".json"); err != nil || string(data) != "other" {
		t.Fatal("existing file changed")
	}
	before := portableTestFiles(t)
	if _, err := exportPortableRules(configFilePath()); err == nil || !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("non-JSON export changed configuration")
	}
}

func TestPortableRollbackAtEveryReplacement(t *testing.T) {
	portableFixture(t)
	p := portableTestPreview(t)
	before := portableTestFiles(t)
	stop := errors.New("synthetic replacement failure")
	for failAt := 1; failAt <= 5; failAt++ {
		t.Run(fmt.Sprintf("step%d", failAt), func(t *testing.T) {
			n := 0
			replace := func(from, to string) error {
				n++
				if n == failAt {
					return stop
				}
				return os.Rename(from, to)
			}
			err := commitPortableRules(configDir(), p.Before, p.After, replace)
			if !errors.Is(err, stop) || n != failAt || !maps.Equal(before, portableTestFiles(t)) {
				t.Fatalf("rollback at step %d: %v", n, err)
			}
		})
	}
}

func TestPortableListOnlyPreservesINIAndDefaults(t *testing.T) {
	a := portableFixture(t)
	portableTestWrite(t, "config/config.ini", []byte("[Settings]\nhotkey=Ctrl+Alt+T"))
	before := portableTestFiles(t)
	p := portableTestPreview(t)
	doc := p.Before
	if doc.Rules["target_extensions"] != ".exe" {
		t.Fatal("did not match the scanner's default extension")
	}
	doc.Lists["prog_runtimes"] = []string{"test.exe"}
	path := filepath.Join(projectRoot(), "list.json")
	portableTestWrite(t, path, portableTestJSON(t, doc))
	p, err := previewPortableRules(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyPortableRules(p.After, p.Token, true); err != nil {
		t.Fatal(err)
	}
	before["prog_runtimes.txt"] = "test.exe\n"
	if !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("rewrote unchanged files")
	}
	doc.Rules["max_mb"], doc.Rules["min_kb"] = "0", "2147483647"
	portableTestWrite(t, path, portableTestJSON(t, doc))
	p, err = previewPortableRules(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyPortableRules(p.After, p.Token, true); err != nil {
		t.Fatal(err)
	}
	before["config.ini"] += "\n[Rules]\nmax_mb = 0\nmin_kb = 2147483647\n"
	if !maps.Equal(before, portableTestFiles(t)) {
		t.Fatal("missing Rules section was not appended correctly")
	}
}
