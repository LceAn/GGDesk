package main

import (
	"testing"

	"GGDeskGo/internal/plugin"
)

func TestMonitorRequiresPlugin(t *testing.T) {
	if _, err := new(App).GetSystemMetrics(); err != errPluginInactive {
		t.Fatal(err)
	}
	for _, row := range []struct {
		old, cpu cpuTimes
		want     int
	}{
		{cpuTimes{}, cpuTimes{0, 110}, -1},
		{cpuTimes{10, 100}, cpuTimes{10, 100}, -1},
		{cpuTimes{10, 100}, cpuTimes{5, 130}, -1},
		{cpuTimes{10, 100}, cpuTimes{11, 104}, 75},
		{cpuTimes{10, 100}, cpuTimes{10, 104}, 100},
		{cpuTimes{10, 100}, cpuTimes{14, 104}, 0},
	} {
		if got := processorUsage(row.old, row.cpu); got != row.want {
			t.Error(got, row.want)
		}
	}
}

func TestMonitorAndIndividualTileSizes(t *testing.T) {
	grid := FenceGrid{Width: 1600, Height: 1000, SpacingX: 82, SpacingY: 94}
	p := parseDesktopPanels(`{"tiles":{"ggdesk.monitor:system":{"visible":true,"scale":125},"ggdesk.notes:notes":{"visible":true,"scale":75}}}`)
	p.registry = newDesktopRegistry([]plugin.Manifest{
		{ID: "ggdesk.monitor", Tiles: []plugin.Tile{{ID: "system", Type: "metrics", Title: "Metrics"}}},
		{ID: "ggdesk.notes", Tiles: []plugin.Tile{{ID: "notes", Type: "notes", Title: "Notes"}}},
	})
	settings := DesktopWidgetSettings{Position: "bottom-right"}
	auto := p.arrange(settings, grid, nil, nil)
	if len(auto) != 2 || !auto[0].isWidget() || auto[1].isWidget() || auto[0].W <= auto[1].W || auto[1].X+auto[1].W > auto[0].X {
		t.Fatal(auto)
	}
	if auto[0].Cols != 5 || auto[0].Rows != 3 || auto[0].scalePercent != 125 {
		t.Fatal(auto[0])
	}
	for _, w := range auto {
		tile := p.Tiles[w.Kind]
		tile.Placed, tile.X, tile.Y = true, grid.Width, grid.Height
		p.Tiles[w.Kind] = tile
	}
	for i, w := range p.arrange(settings, grid, nil, nil) {
		if w.W != auto[i].W || w.H != auto[i].H || w.X+w.W > grid.Width || w.Y+w.H > grid.Height {
			t.Fatal(w)
		}
	}
	if (DesktopTileOption{Scale: -2}).scale() != 100 {
		t.Fatal("invalid scale")
	}
}
