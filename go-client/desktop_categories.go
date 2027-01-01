package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
)

func (e desktopEntry) targets() (exe, link string) {
	if e.Kind == "desktop_link" {
		return "", e.Path
	}
	return e.Path, ""
}

// Use the visible name before a generic host such as chrome.exe or steam.exe.
// Only the basename is relevant: parent directories can contain arbitrary keywords.
var desktopAppRules = []categoryRule{
	{"开发", []string{"visual studio", "vscode", "opencode", "qoder", "traecode", "claude code", "phpstudy", "navicat", "notepad++", "fiddler", "termius", "xterminal", "sublime text", "android studio", "jetbrains", "git bash", "github", "gitkraken", "dbeaver", "wireshark", "pycharm", "eclipse", "xampp", "devtools", "开发者"}},
	{"AI 工具", []string{"chatgpt", "claude", "deepseek", "perplexity", "gemini", "ollama", "lm studio", "cherry studio", "cc switch", "workbuddy", "tokentracker", "豆包", "通义千问", "文心一言", "元宝", "商汤小浣熊", "页问"}},
	{"办公", []string{"microsoft 365", "wps office", "deepl", "cubox", "xmind", "滴答清单", "印象笔记", "有道", "金山文档", "腾讯文档", "语雀", "obsidian", "文印管理"}},
	{"通讯", []string{"微信", "wechat", "weixin", "ayugram", "telegram", "whatsapp", "钉钉", "飞书", "腾讯会议", "discord", "tim.exe"}},
	{"云盘", []string{"网盘", "云盘", "clouddrive", "onedrive", "google drive", "dropbox", "icloud", "坚果云"}},
	{"媒体", []string{"网易云音乐", "剪映", "哔哩哔哩", "bilibili", "酷狗", "qq音乐", "spotify", "obs studio", "potplayer", "davinci resolve"}},
	{"浏览器", []string{"浏览器", "firefox", "chrome", "microsoft edge", "brave", "vivaldi", "夸克", "opera browser"}},
	{"设计", []string{"bambu studio", "orca slicer", "orcaslicer", "blender", "fusion 360", "autocad", "solidworks", "inkscape", "krita", "gimp", "cinema 4d", "figma"}},
	{"网络", []string{"远程", "以太网", "wlan", "todesk", "anydesk", "rustdesk", "teamviewer", "parsec", "moonlight", "localsend", "tailscale", "proxifier", "clash", "wireguard", "winscp", "filezilla", "ftp ", "蒲公英", "迅雷", "下载器", "加速器"}},
	{"安全", []string{"sandboxie", "yakit", "电脑管家", "杀毒", "安全卫士", "bitwarden", "keepass", "火绒"}},
	{"游戏", []string{"steam", "battle.net", "epic games", "wegame", "随从大师", "cheatengine", "cheat engine", "小黑盒"}},
	{"系统工具", []string{"计算器", "回收站", "此电脑", "控制面板", "任务管理器", "ggdesk", "utools", "everything", "powertoys", "7-zip", "winrar", "ramdisk", "imdisk", "虚拟机", "vmware", "virtualbox", "nvidia", "intel®", "fancontrol", "fanspeed", "litemonitor", "throttlestop", "magpie", "scrcpy", "samsung dex", "samfw", "odin3", "rescuepro", "wallpaper engine", "bongo cat", "验机", "手机助手", "爱思助手", "按键精灵", "挂载镜像", "守护", "软件市场", "壁纸"}},
}

func desktopEntryCategory(e desktopEntry, target string) string {
	switch e.Kind {
	case "folder":
		return "文件夹"
	case "desktop_shell":
		return "系统工具"
	}
	if target == "" {
		target = e.Path
	}
	filename := strings.ToLower(filepath.Base(target))
	ext := filepath.Ext(filename)
	switch ext {
	case ".txt", ".md", ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".csv", ".ppt", ".pptx", ".rtf", ".wps", ".odt":
		return "文档"
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".heic", ".gif", ".svg", ".tiff", ".avif":
		return "图片"
	case ".mp3", ".mp4", ".mkv", ".flac", ".mov", ".avi", ".wav", ".webm", ".m4a":
		return "媒体"
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".iso":
		return "压缩包"
	case ".psd", ".ai", ".dwg", ".blend", ".sketch", ".fig":
		return "设计"
	case ".go", ".py", ".js", ".ts", ".java", ".cpp", ".cs", ".sln", ".code-workspace":
		return "开发"
	}
	if e.Kind == "desktop_file" && ext != ".exe" && ext != ".msi" && ext != ".cmd" && ext != ".bat" {
		return "文件"
	}
	for _, title := range []string{strings.ToLower(strings.TrimSpace(e.Name)), strings.TrimSuffix(filename, ext)} {
		switch title {
		case "ima", "onenote", "excel", "word", "wordpad", "notepad":
			return "办公"
		case "qq", "tim":
			return "通讯"
		case "die", "ida", "ida64", "code", "idea64", "trae", "trae cn", "cursor":
			return "开发"
		case "orca":
			return "设计"
		case "comet", "arc", "msedge":
			return "浏览器"
		}
		for _, rule := range desktopAppRules {
			for _, word := range rule.keywords {
				if strings.Contains(title, word) {
					return rule.name
				}
			}
		}
	}
	if cat := scanCategory(ScanResult{Name: e.Name, ExePath: filename, SourceType: e.Kind}); cat != defaultCategory {
		return cat
	}
	if ext == ".url" {
		return "网址"
	}
	return "其他应用"
}

// Record exactly which categories belong to this migration. Restore can remove
// empty ones without deleting categories that predated it or were recreated.
func (s *desktopSnapshot) registerCategories(tx *sql.Tx) error {
	counts := make(map[string]int)
	var names []string
	for _, entry := range s.Entries {
		if entry.Added && entry.Category != "" && entry.Category != defaultCategory {
			if counts[entry.Category] == 0 {
				names = append(names, entry.Category)
			}
			counts[entry.Category]++
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return counts[names[i]] > counts[names[j]] })
	s.CreatedCategories = make(map[string]int64)
	for _, name := range names {
		res, err := tx.Exec(`INSERT OR IGNORE INTO categories(name, sort_order)
			VALUES(?,(SELECT COALESCE(MAX(sort_order),0)+1 FROM categories))`, name)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 1 {
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			s.CreatedCategories[name] = id
		}
	}
	s.Classified = true
	return nil
}

// Older snapshots stored every new entry as 默认. Repair just those records
// once, retaining the undo token, original targets and the user's edits.
func upgradeDesktopCategories(db *sql.DB) error {
	snap, err := currentDesktopSnapshot(db)
	if err != nil || snap == nil || snap.Pending || snap.Classified {
		return err
	}
	var paths []string
	var indices []int
	for i, e := range snap.Entries {
		if e.Added && e.Kind == "desktop_link" && strings.EqualFold(filepath.Ext(e.Path), ".lnk") && localDesktopPath(e.Path) {
			paths = append(paths, e.Path)
			indices = append(indices, i)
		}
	}
	resolved := make([]string, len(snap.Entries))
	if len(paths) != 0 {
		targets, _ := scanLinkTargets(paths)
		for i, index := range indices {
			resolved[index] = targets[i]
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var original []byte
	if err = tx.QueryRow("SELECT snapshot FROM desktop_migration WHERE id=1 AND pending=0").Scan(&original); err != nil {
		return err
	}
	var check desktopSnapshot
	if json.Unmarshal(original, &check) != nil || check.Token != snap.Token || check.Classified {
		return errors.New("桌面快照已变更")
	}
	update, err := tx.Prepare(`UPDATE shortcuts SET category=? WHERE id=? AND added_at=? AND source_type=? AND exe_path=? AND lnk_path=?
		AND deleted_at IS NULL AND COALESCE(args,'')='' AND category=? AND name=?`)
	if err != nil {
		return err
	}
	defer update.Close()
	for i := range snap.Entries {
		e := &snap.Entries[i]
		if !e.Added {
			continue
		}
		exe, link := e.targets()
		category := desktopEntryCategory(*e, resolved[i])
		res, err := update.Exec(category, e.ID, snap.CreatedAt, e.Kind, exe, link, defaultCategory, e.Name)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 1 {
			e.Category = category
		}
	}
	if err = snap.registerCategories(tx); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM icon_cache WHERE key IN
		(SELECT ? || '|' || lnk_path FROM shortcuts WHERE source_type='desktop_link' AND deleted_at IS NULL AND lnk_path!='')`, iconCacheVersion); err != nil {
		return err
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE desktop_migration SET snapshot=? WHERE id=1", raw); err != nil {
		return err
	}
	return tx.Commit()
}

func localDesktopPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}
