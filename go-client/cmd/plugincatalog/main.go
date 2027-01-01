// Command plugincatalog validates contributions and generates the pinned store index.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"GGDeskGo/internal/plugin"
)

func main() {
	check := flag.Bool("check", false, "fail if the generated index is stale")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool) error {
	paths, err := filepath.Glob("plugins/packages/*.ggplugin")
	if err != nil {
		return err
	}
	if len(paths) > plugin.MaxPackages {
		return fmt.Errorf("catalog exceeds %d packages", plugin.MaxPackages)
	}
	var index []plugin.Info
	seen := map[string]bool{}
	for _, path := range paths {
		file, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !file.Mode().IsRegular() || file.Size() > plugin.MaxBytes {
			return fmt.Errorf("%s: expected a regular file up to %d bytes", path, plugin.MaxBytes)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m, err := plugin.Parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		entry := m.Info(raw)
		if !strings.HasPrefix(m.ID, "ggdesk.") && !entry.Valid() {
			return fmt.Errorf("%s: incompatible community permissions", path)
		}
		if seen[m.ID] || entry.Filename() != filepath.Base(path) {
			return fmt.Errorf("duplicate id or expected filename %s", entry.Filename())
		}
		seen[m.ID] = true
		index = append(index, entry)
	}
	if !seen[plugin.Panels] || !seen[plugin.Widgets] {
		return fmt.Errorf("missing official packages; run from go-client")
	}
	slices.SortStableFunc(index, func(a, b plugin.Info) int {
		rank := func(id string) int {
			switch id {
			case plugin.Panels:
				return 0
			case plugin.Widgets:
				return 1
			}
			return 2
		}
		if d := rank(a.ID) - rank(b.ID); d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > plugin.MaxCatalogBytes {
		return fmt.Errorf("catalog exceeds %d bytes", plugin.MaxCatalogBytes)
	}
	const out = "plugins/catalog.json"
	if check {
		current, err := os.ReadFile(out)
		if err != nil || !bytes.Equal(data, current) {
			return fmt.Errorf("run go run ./cmd/plugincatalog to update %s", out)
		}
	} else if err := os.WriteFile(out, data, 0644); err != nil {
		return err
	}
	fmt.Printf("%s: %d packages OK\n", out, len(index))
	return nil
}
