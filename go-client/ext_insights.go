package main

import (
	"slices"
	"strings"
	"time"
)

type UsageRank struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Count    int64  `json:"count"`
	Last     string `json:"last"`
	ID       int64  `json:"id"`
}

type UsageSummary struct {
	Total        int         `json:"total"`
	Used         int         `json:"used"`
	Week         int         `json:"week"`
	Launches     int64       `json:"launches"`
	Applications []UsageRank `json:"applications"`
	Categories   []UsageRank `json:"categories"`
}

func (a *App) UsageSummary() (UsageSummary, error) {
	if err := a.requireExtension("ggdesk.insights"); err != nil {
		return UsageSummary{}, err
	}
	rows, err := a.ListShortcuts(ShortcutFilter{SortBy: "count"})
	if err != nil {
		return UsageSummary{}, err
	}
	return usageSummary(rows, time.Now()), nil
}

func usageSummary(rows []Shortcut, now time.Time) UsageSummary {
	report := UsageSummary{Total: len(rows), Applications: []UsageRank{}, Categories: []UsageRank{}}
	groups := map[string]int64{}
	for _, s := range rows {
		if s.RunCount < 1 {
			continue
		}
		count := int64(s.RunCount)
		report.Launches += count
		report.Used++
		groups[s.Category] += count
		t, err := time.ParseInLocation(time.DateTime, s.LastRunAt, now.Location())
		if err == nil && !t.After(now) && !t.Before(now.AddDate(0, 0, -7)) {
			report.Week++
		}
		report.Applications = append(report.Applications, UsageRank{Name: s.Name, ID: s.ID, Count: count, Category: s.Category, Last: s.LastRunAt})
	}
	for name, count := range groups {
		report.Categories = append(report.Categories, UsageRank{Name: name, Count: count})
	}
	compare := func(a, b UsageRank) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		if a.Last != b.Last {
			return strings.Compare(b.Last, a.Last)
		}
		return strings.Compare(a.Name, b.Name)
	}
	slices.SortStableFunc(report.Applications, compare)
	slices.SortFunc(report.Categories, compare)
	return report
}
