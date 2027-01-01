package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanWindowsLinkRoundTrip(t *testing.T) {
	a := scanFixture(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	keep := filepath.Join(dir, "Profile.lnk")
	if err := os.WriteFile(keep, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	input := []ScanResult{
		{Name: "Skip", ExePath: exe},
		{Name: "Profile", ExePath: exe, Args: "--profile=work", Selected: true},
		{Name: "Empty", Selected: true},
		{Name: "Profile", ExePath: exe, Args: "--profile=home", Selected: true},
	}
	report, err := a.GenerateShortcutsFromScan(input, dir, false)
	if err != nil || report.Created != 2 || report.Added != 0 || len(report.FailedIndices) != 1 || report.FailedIndices[0] != 2 {
		t.Fatalf("generation: %+v %v", report, err)
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "original" {
		t.Fatalf("original file changed: %s, %v", b, err)
	}
	opts := ScanOptions{CustomPath: dir}
	if items, err := a.ScanPrograms(opts); err != nil || len(items) != 0 {
		t.Fatalf("links disabled: %v %v", items, err)
	}
	opts.IncludeLinks = true
	results, err := a.ScanPrograms(opts)
	if err != nil || len(results) != 2 {
		t.Fatalf("links: %+v %v", results, err)
	}
	profiles := map[string]bool{}
	for _, item := range results {
		if !item.Selected || !strings.EqualFold(item.ExePath, exe) || item.LnkPath == keep {
			t.Errorf("unexpected shortcut: %+v", item)
		}
		profiles[item.Args] = true
	}
	if !profiles["--profile=work"] || !profiles["--profile=home"] {
		t.Errorf("missing args: %v", profiles)
	}
	for _, expected := range []int{2, 0} {
		if n, err := a.AddScanResults(results); err != nil || n != expected {
			t.Fatalf("import %d want %d: %v", n, expected, err)
		}
	}
	report, err = a.GenerateShortcutsFromScan(input, dir, true)
	if err != nil || report.Created != 2 || report.Added != 0 {
		t.Fatalf("second generation: %+v %v", report, err)
	}
	final, err := a.ScanProgramsReport(opts)
	if err != nil || !final.Progress.Done || final.Progress.Merged != 2 || len(final.Items) != 2 {
		t.Fatalf("rescan: %+v %v", final, err)
	}
}

func TestScanNativeExportFailureIsolation(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "保留.lnk")
	if err := os.WriteFile(original, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join(dir, "工作资料.lnk")
	jobs := []lnkJob{
		{Path: original, Target: exe},
		{Path: filepath.Join(dir, "失效.lnk"), Target: filepath.Join(dir, "missing.exe")},
		{Path: valid, Target: exe, Args: "--name=\"工作 资料\""},
	}
	results, err := createShortcutFilesBatch(jobs)
	if err != nil || len(results) != 2 || results[0] == "" || results[1] == "" {
		t.Fatal("failure indexes", results, err)
	}
	b, err := os.ReadFile(original)
	if err != nil || string(b) != "keep" {
		t.Fatal("overwrite", string(b), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal("temporary or failed files left behind", entries, err)
	}
	targets, args := scanLinkTargets([]string{valid})
	if !strings.EqualFold(targets[0], exe) || args[0] != jobs[2].Args {
		t.Fatal("unicode profile", targets, args)
	}
}
