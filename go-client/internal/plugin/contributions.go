package plugin

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// A native capability is bound to one pinned official package. Neither an
// imported manifest nor a community index can select an arbitrary handler.
var toolPermissions = map[string][]string{
	"bookmarks":   {"bookmarks", "browser"},
	"notes":       {"notes"},
	"audio":       {"volume"},
	"clipboard":   {"clipboard"},
	"insights":    {"shortcuts"},
	"customize":   {"customize"},
	"language":    {"localprefs"},
	"runas":       {"credentials"},
	"calc":        {"copy"},
	"files":       {"everything"},
	"switcher":    {"windows"},
	"command":     {"shell"},
	"web":         {"websearch"},
	"system":      {"system"},
	"taskbar":     {"taskbar"},
	"corners":     {"corners"},
	"ai":          {"ai"},
	"edge":        {"edge"},
	"collections": {"collections"},
	"portable":    {"portable"},
	"archive":     {"archive"},
	"monitor":     {"metrics"},
	"updates":     {"releases"},
}

type Search struct {
	Title   string `json:"title"`
	Keyword string `json:"keyword"`
	URL     string `json:"url"`
}

var keywordPattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,11}$")

func (s Search) valid() bool {
	if !clean(s.Title, 20) || !keywordPattern.MatchString(s.Keyword) ||
		!clean(s.URL, 2048) || strings.Count(s.URL, "{q}") != 1 ||
		strings.ContainsAny(strings.ReplaceAll(s.URL, "{q}", ""), "{}\\ \t\r\n") {
		return false
	}
	u, err := url.Parse(s.URL)
	return err == nil && u.Scheme == "https" && validSite(u.Host) && u.User == nil
}

// A keyword may only change a percent-encoded query, never the site's origin.
var siteLabel = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func validSite(site string) bool {
	parts := strings.Split(site, ".")
	if len(site) > 253 || len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !siteLabel.MatchString(part) {
			return false
		}
	}
	last := parts[len(parts)-1]
	return len(last) >= 2 && !(last[0] >= '0' && last[0] <= '9')
}

func (m Manifest) validateContributions() error {
	if (m.Tiles != nil && len(m.Tiles) == 0) || (m.Searches != nil && len(m.Searches) == 0) {
		return errors.New("图块和搜索声明不得为空列表")
	}
	if m.Tool != "" {
		if _, ok := toolPermissions[m.Tool]; !ok || m.ID != "ggdesk."+m.Tool || m.Author != "GGDesk" ||
			len(m.Searches) != 0 || len(m.Features) == 0 || (len(m.Tiles) != 0 && m.Tool != "notes" && m.Tool != "monitor") {
			return errors.New("工具标识不匹配或不支持此工具")
		}
		for _, name := range m.Features {
			if !clean(name, 20) {
				return errors.New("工具功能名称无效")
			}
		}
	} else if m.Features != nil || (strings.HasPrefix(m.ID, "ggdesk.") && (m.ID != Panels && m.ID != Widgets || len(m.Searches) > 0)) {
		return errors.New("ggdesk.* 与工具功能为保留声明")
	}
	if count := len(m.Features) + len(m.Tiles) + len(m.Searches); count < 1 || count > 12 {
		return errors.New("每个插件需要 1 至 12 项功能")
	}
	seen := make(map[string]bool)
	for _, s := range m.Searches {
		if !s.valid() || seen[s.Keyword] {
			return errors.New("搜索关键词重复或搜索地址无效")
		}
		seen[s.Keyword] = true
	}
	return nil
}
