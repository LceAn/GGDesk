package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"My App":     "My App",
		`bad/name`:   "bad_name",
		"CON":        "_CON",     // 保留设备名
		"config.":    "config",   // 尾部点会被 Windows 丢弃
		"trailing  ": "trailing", // 尾部空格同理
		"":           "shortcut", // 全空兜底
		"a<b>|c?":    "a_b__c_",
	}
	for input, want := range cases {
		if got := sanitizeFilename(input); got != want {
			t.Fatalf("sanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}
	if ext := filepath.Ext(sanitizeFilename("app")); ext != "" {
		t.Fatalf("unexpected extension %q", ext)
	}
}

func TestUniqueLnkName(t *testing.T) {
	used := map[string]bool{"app": true}
	if got := uniqueLnkName("app", used); got != "app (2)" {
		t.Fatalf("got %q, want App (2)", got)
	}
	if got := uniqueLnkName("other", used); got != "other" {
		t.Fatalf("got %q, want other", got)
	}
}

func TestGenerateReportNameCollisionProducesDistinctNames(t *testing.T) {
	// 两个同名选中项必须得到不同的 .lnk 文件名，且互不覆盖。
	used := map[string]bool{}
	first := sanitizeFilename("Launcher")
	first = uniqueLnkName(first, used)
	used[strings.ToLower(first)] = true
	second := uniqueLnkName(sanitizeFilename("Launcher"), used)
	used[strings.ToLower(second)] = true
	if first == second {
		t.Fatalf("collision not resolved: %q vs %q", first, second)
	}
}
