package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadINIPutsMisplacedKeysBack 旧版本把一部分设置项写进了 [Rules]，配置里于是留着
// launcher_icon_size = 72 这种和 [Settings] 不一致的重复键。读取时归位：本段已有的值优先，
// 只在错的段里有的挪回来，存盘后不再带着。
func TestLoadINIPutsMisplacedKeysBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.ini")
	text := "[Settings]\r\nlauncher_icon_size = 64\r\ntheme = light\r\n\r\n[Rules]\r\n" +
		"enable_deduplication = true\r\nmax_mb = 200\r\nlauncher_icon_size = 72\r\n" +
		"launcher_show_badges = true\r\nis_first_run = true\r\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	ini, err := loadINI(path)
	if err != nil {
		t.Fatal(err)
	}
	if ini["Settings"]["launcher_icon_size"] != "64" {
		t.Fatalf("the value in its own section must win: %q", ini["Settings"]["launcher_icon_size"])
	}
	// 只在 [Rules] 里有的设置项：挪回 [Settings]，用户的值不能丢。
	if ini["Settings"]["launcher_show_badges"] != "true" || ini["Settings"]["is_first_run"] != "true" {
		t.Fatalf("settings that only existed under [Rules] must move back: %+v", ini["Settings"])
	}
	for _, key := range []string{"launcher_icon_size", "launcher_show_badges", "is_first_run"} {
		if _, still := ini["Rules"][key]; still {
			t.Fatalf("[Rules] still carries the settings key %q", key)
		}
	}
	if ini["Rules"]["max_mb"] != "200" || ini["Rules"]["enable_deduplication"] != "true" {
		t.Fatalf("real rules must stay where they are: %+v", ini["Rules"])
	}

	if err := saveINI(path, ini); err != nil {
		t.Fatal(err)
	}
	again, err := loadINI(path)
	if err != nil {
		t.Fatal(err)
	}
	if again["Settings"]["launcher_show_badges"] != "true" || len(again["Rules"]) != 2 {
		t.Fatalf("after saving the misplaced keys must be gone: settings=%+v rules=%+v", again["Settings"], again["Rules"])
	}
}

// TestLoadINIMovesRuleKeysOutOfSettings 反过来也一样：规则项出现在 [Settings] 里就挪回 [Rules]。
func TestLoadINIMovesRuleKeysOutOfSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.ini")
	if err := os.WriteFile(path, []byte("[Settings]\nmin_kb = 50\ntheme = dark\n\n[Rules]\nmin_kb = 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ini, err := loadINI(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, wrong := ini["Settings"]["min_kb"]; wrong || ini["Rules"]["min_kb"] != "99" || ini["Settings"]["theme"] != "dark" {
		t.Fatalf("ini = %+v", ini)
	}
	if missing, err := loadINI(filepath.Join(t.TempDir(), "none.ini")); err != nil || len(missing) != 2 {
		t.Fatalf("a missing file must read as two empty sections: %+v, %v", missing, err)
	}
}
