package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"GGDeskGo/internal/plugin"
)

// A published registry is read-only. Package updates are a single snapshot swap.
type desktopRegistry struct {
	panels, widgets bool
	order           []string
	tiles           map[string]plugin.Tile
}

func newDesktopRegistry(manifests []plugin.Manifest) *desktopRegistry {
	r := &desktopRegistry{tiles: map[string]plugin.Tile{}}
	slices.SortFunc(manifests, func(a, b plugin.Manifest) int { return strings.Compare(a.ID, b.ID) })
	for _, m := range manifests {
		switch m.ID {
		case plugin.Panels:
			r.panels = true
		case plugin.Widgets:
			r.widgets = true
		}
		for _, t := range m.Tiles {
			k := m.Key(t)
			r.tiles[k] = t
			if !isWidgetKind(k) {
				r.order = append(r.order, k)
			}
		}
	}
	return r
}

func (r *desktopRegistry) supports(key string) bool {
	if r == nil {
		return isWidgetKind(key)
	}
	_, ok := r.tiles[key]
	return ok
}

func (r *desktopRegistry) allowWidgets(w DesktopWidgetSettings) DesktopWidgetSettings {
	if r != nil {
		w.Clock = w.Clock && r.supports("clock")
		w.Calendar = w.Calendar && r.supports("calendar")
		w.Weather = w.Weather && r.supports("weather")
		w.Bluetooth = w.Bluetooth && r.supports("bluetooth")
	}
	return w
}

func (r *desktopRegistry) definition(key string) plugin.Tile {
	if r == nil {
		return plugin.Tile{}
	}
	return r.tiles[key]
}

func (w FenceWidget) template() string {
	if w.Template != "" {
		return w.Template
	}
	return w.Kind
}

func (w FenceWidget) isWidget() bool {
	return isWidgetKind(w.template()) || w.template() == "countdown" || w.template() == "metrics"
}

func (w FenceWidget) localTime(now time.Time) time.Time {
	if !w.fixedZone {
		return now
	}
	return now.In(time.FixedZone("", w.offsetMinutes*60))
}

func daysUntil(value string, now time.Time) int {
	goal, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int((goal.Unix() - today.Unix()) / 86400)
}

var desktopStyles = []string{"glass", "solid", "ink", "mint", "clear"}

func tileColor(style string) (uint32, bool) {
	if len(style) != 7 || style[0] != '#' {
		return 0, false
	}
	rgb, err := strconv.ParseUint(style[1:], 16, 24)
	return uint32(rgb), err == nil
}

func desktopStyle(style string) string {
	if _, ok := tileColor(style); ok || slices.Contains(desktopStyles, style) {
		return style
	}
	return "glass"
}
