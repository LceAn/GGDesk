// Package plugin defines the declarative GGDesk desktop extension API.
package plugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	API             = 1
	MaxBytes        = 64 * 1024
	MaxPackages     = 512
	MaxCatalogBytes = 512 * 1024
	Panels          = "ggdesk.panels"
	Widgets         = "ggdesk.widgets"
)

type Manifest struct {
	API      int      `json:"api"`
	ID       string   `json:"id"`
	Version  string   `json:"version"`
	Name     string   `json:"name"`
	Author   string   `json:"author"`
	Summary  string   `json:"summary"`
	Tiles    []Tile   `json:"tiles,omitempty"`
	Tool     string   `json:"tool,omitempty"`
	Features []string `json:"features,omitempty"`
	Searches []Search `json:"searches,omitempty"`
}

// Tile describes data, never executable code. All I/O belongs to the host.
type Tile struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Type       string   `json:"type"`
	Extensions []string `json:"extensions,omitempty"`
	Date       string   `json:"date,omitempty"`
	UTCOffset  *int     `json:"utcOffset,omitempty"`
}

type Info struct {
	Tool        string   `json:"tool,omitempty"`
	ID          string   `json:"id"`
	Version     string   `json:"version"`
	Name        string   `json:"name"`
	Author      string   `json:"author"`
	Summary     string   `json:"summary"`
	SHA256      string   `json:"sha256"`
	Permissions []string `json:"permissions"`
	Titles      []string `json:"titles"`
	Sites       []string `json:"sites,omitempty"`
	Size        int      `json:"size"`
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
var deviceID = regexp.MustCompile(`^(con|prn|aux|nul|com[1-9]|lpt[1-9])\.`)
var tilePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
var extensionPattern = regexp.MustCompile(`^[a-z0-9]{1,12}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

func ValidID(id string) bool {
	return len(id) <= 64 && idPattern.MatchString(id) && !deviceID.MatchString(id)
}

func (m Manifest) Key(t Tile) string {
	if m.ID == Panels || m.ID == Widgets {
		return t.ID
	}
	return m.ID + ":" + t.ID
}

func ValidKey(key string) bool {
	id, tile, found := strings.Cut(key, ":")
	return found && ValidID(id) && tilePattern.MatchString(tile)
}

func clean(s string, n int) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= n &&
		!strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
}

func (t Tile) validate(pluginID string) error {
	if !tilePattern.MatchString(t.ID) || !clean(t.Title, 20) {
		return errors.New("图块标识或标题无效")
	}
	if t.Type != "files" && t.Extensions != nil || t.Type != "clock" && t.UTCOffset != nil || t.Type != "countdown" && t.Date != "" {
		return errors.New("包含不适用于该模板的字段")
	}
	switch t.Type {
	case "recent", "pinned", "folders", "calendar":
	case "metrics":
		if pluginID != "ggdesk.monitor" || t.ID != "system" {
			return errors.New("系统监视仅由本机监视插件提供")
		}
	case "notes", "tasks":
		if pluginID != "ggdesk.notes" || t.ID != t.Type {
			return errors.New("便签和待办仅由本机笔记插件提供")
		}
	case "bluetooth":
		if pluginID != Widgets || t.ID != "bluetooth" {
			return errors.New("蓝牙电量仅由系统蓝牙组件提供")
		}
	case "weather":
		if pluginID != Widgets {
			return errors.New("天气仅由系统天气组件提供")
		}
	case "files":
		if len(t.Extensions) == 0 || len(t.Extensions) > 64 {
			return errors.New("文件扩展名须为 1 至 64 项")
		}
		for i, ext := range t.Extensions {
			if !extensionPattern.MatchString(ext) || slices.Contains(t.Extensions[:i], ext) {
				return errors.New("文件扩展名无效或重复")
			}
		}
	case "clock":
		if t.UTCOffset != nil && (*t.UTCOffset < -720 || *t.UTCOffset > 840) {
			return errors.New("时区偏移超出范围")
		}
	case "countdown":
		if _, err := time.Parse(time.DateOnly, t.Date); err != nil {
			return errors.New("倒计时日期应为 YYYY-MM-DD")
		}
	default:
		return errors.New("未知模板")
	}
	return nil
}

// encoding/json alone accepts duplicate keys, nulls and case-insensitive aliases.
// A contributor and the installer should read exactly the same declaration.
func checkFields(d *json.Decoder, depth int) error {
	token, err := d.Token()
	if err != nil || token == nil || depth > 4 {
		return errors.New("插件结构无效")
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || seen[name] || (name != "utcOffset" && (name == "utcoffset" || name != strings.ToLower(name))) {
				return errors.New("插件字段重复或大小写不正确")
			}
			seen[name] = true
			if err := checkFields(d, depth+1); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := checkFields(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = d.Token()
	return err
}

func Parse(data []byte) (Manifest, error) {
	var m Manifest
	if len(data) > MaxBytes || !utf8.Valid(data) {
		return m, errors.New("插件必须为 64 KiB 以内的 UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF {
		return m, errors.New("插件格式错误，或包含未知字段")
	}
	if err := checkFields(json.NewDecoder(bytes.NewReader(data)), 0); err != nil {
		return m, err
	}
	if m.API != API {
		return m, fmt.Errorf("不兼容的插件接口 v%d，当前支持 v%d", m.API, API)
	}
	if !ValidID(m.ID) || !versionPattern.MatchString(m.Version) || !clean(m.Name, 24) || !clean(m.Author, 40) || !clean(m.Summary, 120) {
		return m, errors.New("插件标识、版本或说明无效")
	}
	if err := m.validateContributions(); err != nil {
		return m, err
	}
	seen := map[string]bool{}
	for _, t := range m.Tiles {
		if seen[t.ID] {
			return m, errors.New("图块标识重复")
		}
		seen[t.ID] = true
		if err := t.validate(m.ID); err != nil {
			return m, fmt.Errorf("%s: %w", t.ID, err)
		}
	}
	return m, nil
}

func (m Manifest) Info(raw []byte) Info {
	info := Info{ID: m.ID, Version: m.Version, Name: m.Name, Author: m.Author, Summary: m.Summary,
		SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), Size: len(raw), Tool: m.Tool}
	if m.Tool != "" {
		info.Permissions = append(info.Permissions, toolPermissions[m.Tool]...)
		info.Titles = append(info.Titles, m.Features...)
	}
	if len(m.Tiles) > 0 {
		info.Permissions = append(info.Permissions, "desktop")
	}
	if len(m.Searches) > 0 {
		info.Permissions = append(info.Permissions, "websearch")
		for _, item := range m.Searches {
			info.Titles = append(info.Titles, item.Title+" · "+item.Keyword)
			if u, err := url.Parse(item.URL); err == nil && !slices.Contains(info.Sites, u.Host) {
				info.Sites = append(info.Sites, u.Host)
			}
		}
	}
	for _, t := range m.Tiles {
		info.Titles = append(info.Titles, t.Title)
		var permission string
		switch t.Type {
		case "files", "folders":
			permission = "files"
		case "recent", "pinned":
			permission = "shortcuts"
		case "weather", "bluetooth":
			permission = t.Type
		}
		if permission != "" && !slices.Contains(info.Permissions, permission) {
			info.Permissions = append(info.Permissions, permission)
		}
	}
	if m.ID == Panels {
		info.Permissions = append(info.Permissions, "arrange")
	}
	return info
}

func (i Info) Filename() string { return i.ID + "-" + i.Version + ".ggplugin" }

func (i Info) Valid() bool {
	if !ValidID(i.ID) || !versionPattern.MatchString(i.Version) || !clean(i.Name, 24) || !clean(i.Summary, 120) || !clean(i.Author, 40) ||
		i.Tool != "" || len(i.Titles) < 1 || len(i.Titles) > 12 || i.Size <= 0 || i.Size > MaxBytes || len(i.Permissions) < 1 || len(i.Permissions) > 4 || (i.Permissions[0] != "desktop" && i.Permissions[0] != "websearch") {
		return false
	}
	for _, t := range i.Titles {
		if !clean(t, 36) {
			return false
		}
	}
	if len(i.Sites) > 12 || (len(i.Sites) > 0) != slices.Contains(i.Permissions, "websearch") {
		return false
	}
	for _, site := range i.Sites {
		if !validSite(site) {
			return false
		}
	}
	for _, p := range i.Permissions {
		if p != "desktop" && p != "files" && p != "shortcuts" && p != "websearch" {
			return false
		}
	}
	return true
}
