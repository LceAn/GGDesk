package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEffectiveScanSetsHonorsRuleSwitches(t *testing.T) {
	lists := map[string][]string{
		"blocklist":    {"Uninstall.exe", "setup.exe"},
		"ignored_dirs": {"node_modules", "Cache"},
	}

	blocklist, ignored := effectiveScanSets(map[string]string{
		"enable_blacklist":    "true",
		"enable_ignored_dirs": "true",
	}, lists)
	if !blocklist["uninstall.exe"] || !blocklist["setup.exe"] {
		t.Fatalf("blocklist should be lower-cased and populated, got %v", blocklist)
	}
	if !ignored["node_modules"] || !ignored["cache"] {
		t.Fatalf("ignored dirs should be lower-cased and populated, got %v", ignored)
	}

	blocklist, ignored = effectiveScanSets(map[string]string{
		"enable_blacklist":    "false",
		"enable_ignored_dirs": "false",
	}, lists)
	if len(blocklist) != 0 || len(ignored) != 0 {
		t.Fatalf("disabled switches must produce empty sets, got %v / %v", blocklist, ignored)
	}
}

func TestEffectiveScanSetsKeepsEachSwitchIndependent(t *testing.T) {
	lists := map[string][]string{
		"blocklist":    {"setup.exe"},
		"ignored_dirs": {"node_modules"},
	}

	blocklist, ignored := effectiveScanSets(map[string]string{
		"enable_blacklist":    "false",
		"enable_ignored_dirs": "true",
	}, lists)
	if len(blocklist) != 0 {
		t.Fatalf("blacklist should be disabled, got %v", blocklist)
	}
	if !ignored["node_modules"] {
		t.Fatalf("ignored dirs should stay enabled, got %v", ignored)
	}
}

// TestScanCustomAppliesProvidedSets 确认 effectiveScanSets 产出的空/非空集合
// 真的会改变扫描结果，而不只是配置层的一个字段。
func TestScanCustomAppliesProvidedSets(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "App.exe"))
	mustWrite(t, filepath.Join(root, "setup.exe"))
	mustWrite(t, filepath.Join(root, "node_modules", "Tool.exe"))

	rules := map[string]string{
		"target_extensions": ".exe",
		"enable_smart_root": "false",
	}
	collect := func(blocklist, ignored map[string]bool) []string {
		names := []string{}
		run := &scanRun{app: &App{}, blocklist: blocklist, ignored: ignored, rules: rules, extensions: parseTargetExtensions(rules["target_extensions"])}
		if err := run.scanCustom(root); err != nil {
			t.Fatal(err)
		}
		for _, result := range run.results {
			names = append(names, result.Name)
		}
		return names
	}

	withFilters := collect(map[string]bool{"setup.exe": true}, map[string]bool{"node_modules": true})
	if len(withFilters) != 1 || withFilters[0] != "App" {
		t.Fatalf("filters should drop setup.exe and node_modules, got %v", withFilters)
	}

	withoutFilters := collect(map[string]bool{}, map[string]bool{})
	if len(withoutFilters) != 3 {
		t.Fatalf("disabled filters should keep all executables, got %v", withoutFilters)
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
		t.Fatal(err)
	}
}
