package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherLogoDefaultAndExplicitChoice(t *testing.T) {
	for _, layout := range []string{"top", "left", "minimal"} {
		for _, saved := range []string{"", "true", "false"} {
			values := map[string]string{"launcher_layout": layout}
			if saved != "" {
				values["launcher_show_logo"] = saved
			}
			got := mergeDefaults(values, defaultSettings)
			if (got["launcher_show_logo"] == "true") != (saved != "false") {
				t.Errorf("layout=%s saved=%q got=%q", layout, saved, got["launcher_show_logo"])
			}
		}
	}
}

func homeThemeFixture(t *testing.T) *App {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("config", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("config", "config.ini"), []byte("[Settings]\ntheme = dark\nai_api_key = test-only\nhotkey_enabled = false\n[Rules]\ncustom = kept\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return &App{}
}

func testHomeImage(t *testing.T, value uint8) string {
	t.Helper()
	im := image.NewGray(image.Rect(0, 0, 12, 12))
	im.SetGray(3, 7, color.Gray{Y: value})
	var data bytes.Buffer
	if err := jpeg.Encode(&data, im, nil); err != nil {
		t.Fatal(err)
	}
	return homeJPEGPrefix + base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestHomeThemePersistence(t *testing.T) {
	a := homeThemeFixture(t)
	stale, err := a.GetSettingsBundle()
	if err != nil {
		t.Fatal(err)
	}
	img := testHomeImage(t, 255)
	saved, err := a.SaveHomeTheme(`{"background":"photo","photo":"","radius":12}`, img)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct{ Photo string }
	if err := json.Unmarshal([]byte(saved), &parsed); err != nil || len(parsed.Photo) != 32 {
		t.Fatalf("unexpected metadata %v: %s", err, saved)
	}
	if err := a.SaveSettingsBundle(stale); err != nil {
		t.Fatal(err)
	}
	ini, err := loadINI(configFilePath())
	if err != nil || ini["Settings"]["launcher_theme"] != saved || ini["Settings"]["ai_api_key"] != "test-only" || ini["Rules"]["custom"] != "kept" || ini["Settings"]["theme"] != "dark" {
		t.Fatalf("unrelated settings overwritten: %v", err)
	}
	if data, err := (&App{}).LoadHomeWallpaper(parsed.Photo); err != nil || data != img {
		t.Errorf("restart: missing photo %v", err)
	}
	oldPath, _ := homePhotoPath(parsed.Photo)
	keep := strings.Replace(saved, ":\"photo\"", ":\"glass\"", 1)
	if _, err := a.SaveHomeTheme(keep, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatal("switching presets should keep the photo")
	}
	newSaved, err := a.SaveHomeTheme(saved, testHomeImage(t, 0))
	if err != nil || newSaved == saved {
		t.Fatalf("replace: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("did not remove old copy")
	}
	if _, err := a.SaveHomeTheme(saved, ""); err == nil {
		t.Fatal("resurrected stale wallpaper")
	}
	if _, err := a.SaveHomeTheme(`{"background":"glass","photo":""}`, ""); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(filepath.Dir(oldPath)); err != nil || len(files) != 0 {
		t.Fatalf("after remove: %v, %v", files, err)
	}
}

func TestHomeThemeRejectsInvalidInputs(t *testing.T) {
	a := homeThemeFixture(t)
	const raw = `{"background":"photo","photo":""}`
	initial, _ := os.ReadFile(configFilePath())
	for _, input := range []string{"", "file:///foo", "data:image/svg+xml,<svg>", homeJPEGPrefix + "!!!!", homeJPEGPrefix + "Zm9v", strings.TrimSuffix(testHomeImage(t, 124)[:220], "=")} {
		if _, err := a.SaveHomeTheme(raw, input); err == nil {
			t.Error("invalid image accepted")
		}
	}
	for _, text := range []string{"null", "{", strings.Repeat(" ", 5000), `{"background":"url","photo":""}`, `{"background":"glass","photo":"../config.ini"}`} {
		if _, err := a.SaveHomeTheme(text, ""); err == nil {
			t.Errorf("invalid theme accepted: %.55s", text)
		}
	}
	if _, err := a.LoadHomeWallpaper("../../config/config.ini"); err == nil {
		t.Error("accepted path")
	}
	if data, _ := os.ReadFile(configFilePath()); !bytes.Equal(data, initial) {
		t.Fatal("settings modified after error")
	}
	id := strings.Repeat("a", 32)
	path, _ := homePhotoPath(id)
	if err := writeHomeFile(path, []byte("corrupted")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHomeWallpaper(id); err == nil {
		t.Fatal("corrupt photo accepted")
	}
	if a.SetLauncherCorners("unknown") || a.SetLauncherCorners("round") {
		t.Error("corner preference should not change an unrelated window")
	}
}

func TestHomeThemeMissingPhotoDoesNotBlockPresets(t *testing.T) {
	a := homeThemeFixture(t)
	saved, err := a.SaveHomeTheme(`{"background":"photo","photo":"","blur":2}`, testHomeImage(t, 128))
	if err != nil {
		t.Fatal(err)
	}
	var current struct{ Photo string }
	if err := json.Unmarshal([]byte(saved), &current); err != nil {
		t.Fatal(err)
	}
	path, err := homePhotoPath(current.Photo)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveHomeTheme(strings.Replace(saved, `"blur":2`, `"blur":7`, 1), ""); err == nil {
		t.Fatal("cannot apply a missing wallpaper")
	}
	bundle, err := a.GetSettingsBundle()
	if err != nil || bundle.Settings["launcher_theme"] != saved {
		t.Fatalf("failed write changed the active theme: %v", err)
	}
	if _, err := a.SaveHomeTheme(strings.Replace(saved, `"background":"photo"`, `"background":"dawn"`, 1), ""); err != nil {
		t.Fatal(err)
	}
}
