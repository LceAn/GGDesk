package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"GGDeskGo/internal/plugin"
)

func TestCatalogContribution(t *testing.T) {
	source, err := filepath.Abs("../../plugins")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	const dir = "plugins/packages"
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	copyPackage := func(folder, filename string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(source, folder, filename))
		if err != nil {
			t.Fatal(err)
		}
		put(filename, data)
		return data
	}
	copyPackage("packages", "ggdesk.panels-1.0.0.ggplugin")
	copyPackage("packages", "ggdesk.widgets-1.0.0.ggplugin")
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	demo := copyPackage("examples", "demo.study-1.0.0.ggplugin")
	if run(true) == nil {
		t.Fatal("a contribution without a catalog update passed CI")
	}
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	if err := run(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("plugins/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var index []plugin.Info
	if err := json.Unmarshal(data, &index); err != nil || len(index) != 3 || index[0].ID != plugin.Panels || index[1].ID != plugin.Widgets || index[2].ID != "demo.study" || !index[2].Valid() {
		t.Fatalf("unexpected index: %s", data)
	}
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"demo.study-1.1.0.ggplugin", bytes.Replace(demo, []byte("1.0.0"), []byte("1.1.0"), 1)},
		{"wrong.name-1.0.0.ggplugin", bytes.Replace(demo, []byte("demo.study"), []byte("demo.other"), 1)},
		{"huge.file-1.0.0.ggplugin", make([]byte, plugin.MaxBytes+1)},
	} {
		put(tc.name, tc.raw)
		if err := run(false); err == nil {
			t.Fatalf("invalid contribution accepted: %s", tc.name)
		}
		if err := os.Remove(filepath.Join(dir, tc.name)); err != nil {
			t.Fatal(err)
		}
		if err := run(true); err != nil {
			t.Fatal("failed generation changed the previous index:", err)
		}
	}
}
