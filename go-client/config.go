package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// configMu 串行化对 config.ini 和规则列表文件的读写，避免后台自动备份、
// 窗口关闭保存几何与前端改设置并发写入损坏配置文件。
var configMu sync.Mutex

type SettingsBundle struct {
	Settings map[string]string   `json:"settings"`
	Rules    map[string]string   `json:"rules"`
	Lists    map[string][]string `json:"lists"`
	Paths    map[string]string   `json:"paths"`
}

// readStartMinimized 在 wails.Run 之前读配置；此时 App/DB 还没建立，
// 直接走 ini，读不到就用默认值（false）。
func readStartMinimized() bool {
	ini, err := loadINI(configFilePath())
	if err != nil || ini == nil {
		return false
	}
	return ini["Settings"]["start_minimized"] == "true"
}

// AppendListValue 向规则列表（黑名单/忽略目录等）追加一条并落盘。
// 扫描页右键「快速屏蔽」走这里；重复值静默跳过。
func (a *App) AppendListValue(key, value string) error {
	file, ok := listFiles[key]
	if !ok {
		return errors.New("未知的规则列表: " + key)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("值不能为空")
	}
	return appendListToFile(filepath.Join(configDir(), file), value)
}

// appendListToFile 追加一行到列表文件，忽略大小写去重并保持有序；可独立测试。
func appendListToFile(path, value string) error {
	configMu.Lock()
	defer configMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	values, err := loadListFile(path, nil)
	if err != nil {
		return err
	}
	for _, existing := range values {
		if strings.EqualFold(existing, value) {
			return nil // 已存在，视为成功。
		}
	}
	return saveListFile(path, append(values, value))
}

var defaultSettings = map[string]string{
	"last_scan_path":  "",
	"output_path":     "",
	"window_geometry": "",
	"theme":           "light",
	"is_first_run":    "true",
	// launcher_icon_size 的默认值和界面上的滑块（36～64）对得上：以前写的是 72，界面会悄悄收成 64，
	// 配置文件里却一直记着一个界面上调不出来的数。
	"launcher_icon_size":   "64",
	"launcher_show_badges": "true",
	"launcher_sort_by":     "name",
	"sidebar_collapsed":    "false",
	"hotkey":               "Ctrl+Alt+G",
	// hotkey_enabled 是全局热键的开关：停用只是不注册，组合键留着，随时可以再开。
	"hotkey_enabled": "true",
	// minimize_action 是最小化按钮的行为：taskbar 缩到任务栏，tray 收进托盘。
	"minimize_action": "taskbar",
	"hide_on_blur":    "false",
	"close_action":    "exit",
	"start_minimized": "false",
	"always_on_top":   "false",
	// hotkey_position 是热键 / 托盘把窗口叫出来时落在哪：remember 上次的位置，cursor 鼠标所在屏正中，center 主屏正中。
	"hotkey_position": "remember",
	// focus_running：程序已经开着窗口时，再启动是切到那个窗口（true）还是照常再开一个（false，默认）。
	"focus_running": "false",
	// launcher_hide_labels：启动页只显示图标、不显示名称。
	"launcher_hide_labels": "false",
	// search_engine：搜索框里没有匹配项时「联网搜索」用的引擎（见前端的搜索引擎表）。
	"search_engine":           "bing",
	"last_auto_backup":        "",
	"scan_include_start_menu": "true",
	"scan_include_uwp":        "false",
	"ai_base_url":             "",
	"ai_model":                "",
	"ai_api_key":              "",
	// desktop_fence_* 是桌面格子：开没开、每个格子最多几列、上次排好的格子记在第几列第几行（JSON）。
	"desktop_fence_enabled": defaultFenceEnabled,
	"desktop_fence_columns": defaultFenceColumns,
	"desktop_fence_boxes":   defaultFenceBoxes,
	// desktop_widgets* 是桌面小组件：开了哪几个、摆在哪一角、天气城市（JSON，由桌面格子服务自己读写）。
	"desktop_widgets":          "",
	"desktop_widgets_position": defaultWidgetPos,
	// corner_* 是鼠标边角触发：开没开、在角上停多久算触发、四个角各自的动作。
	"corner_enabled":  defaultCornerEnabled,
	"corner_delay_ms": strconv.Itoa(defaultCornerDelayMs),
	"corner_tl":       cornerActionNone.String(),
	"corner_tr":       cornerActionNone.String(),
	"corner_bl":       cornerActionNone.String(),
	"corner_br":       cornerActionNone.String(),
	// auto_update_* 是自动更新：启动后要不要在后台检查（auto_update_last_check 是上次检查的时间，由后端自己记）。
	"auto_update_check": defaultUpdateCheck,
}

var defaultRules = map[string]string{
	"enable_blacklist":       "true",
	"enable_ignored_dirs":    "true",
	"enable_size_filter":     "false",
	"min_kb":                 "50",
	"max_mb":                 "200",
	"enable_deduplication":   "true",
	"default_check_new":      "true",
	"default_check_existing": "false",
	"enable_smart_root":      "true",
	"enable_prog_filter":     "true",
	"enable_bad_path":        "true",
	"dedup_threshold":        "0.6",
}

var defaultLists = map[string][]string{
	"blocklist": {
		"uninstall.exe", "unins000.exe", "setup.exe", "install.exe", "update.exe",
		"launcherhelper.exe", "crashpad_handler.exe", "vcredist.exe",
	},
	"ignored_dirs": {
		".git", "node_modules", "__pycache__", "cache", "logs", "backup", "temp", "tmp",
		"driver", "drivers", "runtime", "redist",
	},
	"prog_runtimes": {
		"python.exe", "pythonw.exe", "node.exe", "java.exe", "go.exe", "dotnet.exe",
	},
	"bad_path_keywords": {
		"uninstall", "installer", "driver", "runtime", "framework", "redist", "debug",
		"release", "amd64", "x86", "plugins", "extensions",
	},
}

var listFiles = map[string]string{
	"blocklist":         "blocklist.txt",
	"ignored_dirs":      "ignored_dirs.txt",
	"prog_runtimes":     "prog_runtimes.txt",
	"bad_path_keywords": "bad_path_keywords.txt",
}

func (a *App) GetSettingsBundle() (SettingsBundle, error) {
	configMu.Lock()
	defer configMu.Unlock()
	ini, err := loadINI(configFilePath())
	if err != nil {
		return SettingsBundle{}, err
	}
	settings := mergeDefaults(ini["Settings"], defaultSettings)
	// AI 密钥不随设置包发给界面（界面只拿得到「有没有、尾号是什么」，见 GetAISettings）。
	settings["ai_api_key"] = ""
	rules := mergeDefaults(ini["Rules"], defaultRules)
	lists := map[string][]string{}
	for key, file := range listFiles {
		values, err := loadListFile(filepath.Join(configDir(), file), defaultLists[key])
		if err != nil {
			return SettingsBundle{}, err
		}
		lists[key] = values
	}
	return SettingsBundle{
		Settings: settings,
		Rules:    rules,
		Lists:    lists,
		Paths: map[string]string{
			"projectRoot": projectRoot(),
			"configFile":  configFilePath(),
			"userDB":      userDatabasePath(),
			"cacheDB":     cacheDatabasePath(),
		},
	}, nil
}

// isBackendOwnedSetting 报告一项设置是不是只由后端的功能自己读写：桌面格子（desktop_fence_*）、鼠标边角（corner_*）。
// 它们由各自的功能在合适的时机写进配置；界面要改它们走各自的接口，不经过整个设置包。
func isBackendOwnedSetting(key string) bool {
	if strings.HasPrefix(key, "desktop_fence_") || strings.HasPrefix(key, "desktop_widgets") || strings.HasPrefix(key, "corner_") {
		return true
	}
	return key == settingUpdateChecked
}

// preserveBackendOwnedSettings 把后端自管的几项换回磁盘上现存的值（stored）：界面保存整个设置包时，
// 手里那份可能是旧的，不换回去的话改一次别的设置就会把它们冲回默认值。
func preserveBackendOwnedSettings(settings, stored map[string]string) {
	for key := range settings {
		if isBackendOwnedSetting(key) {
			if value, ok := stored[key]; ok {
				settings[key] = value
			}
		}
	}
}

func (a *App) SaveSettingsBundle(bundle SettingsBundle) error {
	// 整个保存过程都在锁里：中途要读一次改动之前的设置（判断热键是不是真的变了、回滚成什么）。
	configMu.Lock()
	defer configMu.Unlock()
	settings := mergeDefaults(bundle.Settings, defaultSettings)
	stored := map[string]string{}
	if ini, err := loadINI(configFilePath()); err == nil {
		stored = mergeDefaults(ini["Settings"], defaultSettings)
	}
	if err := os.MkdirAll(configDir(), 0755); err != nil {
		return err
	}
	// 设置包里的 AI 密钥恒为空，空表示「没有改动」：把已经存下的那把留着。
	if strings.TrimSpace(settings["ai_api_key"]) == "" {
		settings["ai_api_key"] = stored[aiAPIKeyKey]
	}
	preserveBackendOwnedSettings(settings, stored)
	hotkeyErr := a.applyHotkeySetting(settings, stored)

	ini := map[string]map[string]string{
		"Settings": settings,
		"Rules":    mergeDefaults(bundle.Rules, defaultRules),
	}
	if err := saveINI(configFilePath(), ini); err != nil {
		return err
	}
	for key, file := range listFiles {
		values, exists := bundle.Lists[key]
		if !exists || values == nil {
			values = defaultLists[key]
		}
		if err := saveListFile(filepath.Join(configDir(), file), values); err != nil {
			return err
		}
	}
	return hotkeyErr
}

// applyHotkeySetting 让全局热键的注册状态跟上设置。
// 新填的组合键写成规范形式；「应该注册的热键」（看启用开关和组合键）和改动之前不一样时才去动热键线程，
// 所以启动时没注册上的热键不会在每次保存别的设置时反复报错。
// 和某条快捷方式自己的热键冲突、或者被别的程序占了注册不上时，把热键相关的两项回滚成改动之前的样子，
// 不把一个不生效的热键写进 config.ini。返回的错误在设置照常保存之后交给调用方去提示。
func (a *App) applyHotkeySetting(settings, stored map[string]string) error {
	var hotkeyErr error
	if combo := strings.TrimSpace(settings["hotkey"]); combo != "" && combo != strings.TrimSpace(stored["hotkey"]) {
		if canonical, err := normalizeHotkey(combo); err == nil {
			settings["hotkey"] = canonical
		} else {
			hotkeyErr = err
			settings["hotkey"] = stored["hotkey"]
		}
	}
	desired, previous := desiredGlobalHotkey(settings), desiredGlobalHotkey(stored)
	if hotkeyErr != nil || desired == previous || a.hotkey == nil || !a.hotkey.isStarted() {
		return hotkeyErr
	}
	if desired != "" {
		if name, taken := a.shortcutHotkeyOwner(desired, 0); taken {
			hotkeyErr = fmt.Errorf("热键 %s 已经分给了“%s”，请先改掉它的热键", desired, name)
		}
	}
	if hotkeyErr == nil {
		hotkeyErr = a.hotkey.set(desired)
	}
	if hotkeyErr == nil {
		return nil
	}
	settings["hotkey"], settings["hotkey_enabled"] = stored["hotkey"], stored["hotkey_enabled"]
	return hotkeyErr
}

func loadINI(path string) (map[string]map[string]string, error) {
	result := map[string]map[string]string{}
	for section := range map[string]bool{"Settings": true, "Rules": true} {
		result[section] = map[string]string{}
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	section := "Settings"
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			if result[section] == nil {
				result[section] = map[string]string{}
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		result[section][strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	// 旧版本把一部分设置项写进了 [Rules]（配置里留着 launcher_icon_size = 72 这类重复的键）：
	// 读取时归位——本段已有的值优先，另一段独有的挪回来，免得看配置的人被两个不同的值弄糊涂。
	relocate := func(wrong, right string, known map[string]string) {
		for key := range known {
			if value, misplaced := result[wrong][key]; misplaced {
				if _, kept := result[right][key]; !kept {
					result[right][key] = value
				}
				delete(result[wrong], key)
			}
		}
	}
	relocate("Rules", "Settings", defaultSettings)
	relocate("Settings", "Rules", defaultRules)
	return result, scanner.Err()
}

func saveINI(path string, data map[string]map[string]string) error {
	var builder strings.Builder
	for _, section := range []string{"Settings", "Rules"} {
		builder.WriteString("[")
		builder.WriteString(section)
		builder.WriteString("]\n")
		keys := make([]string, 0, len(data[section]))
		for key := range data[section] {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			builder.WriteString(key)
			builder.WriteString(" = ")
			builder.WriteString(data[section][key])
			builder.WriteString("\n")
		}
		builder.WriteString("\n")
	}
	return os.WriteFile(path, []byte(builder.String()), 0644)
}

func mergeDefaults(value, defaults map[string]string) map[string]string {
	merged := map[string]string{}
	for key, def := range defaults {
		merged[key] = def
	}
	for key, val := range value {
		merged[key] = val
	}
	return merged
}

func loadListFile(path string, defaults []string) ([]string, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return sortedUnique(defaults), nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := []string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			values = append(values, line)
		}
	}
	return sortedUnique(values), scanner.Err()
}

func saveListFile(path string, values []string) error {
	values = sortedUnique(values)
	return os.WriteFile(path, []byte(strings.Join(values, "\n")+"\n"), 0644)
}

func sortedUnique(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		clean := strings.TrimSpace(value)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if !seen[key] {
			seen[key] = true
			result = append(result, clean)
		}
	}
	// Keep configuration lists deterministic while treating casing consistently.
	// A plain sort.Strings would place upper-case entries before lower-case ones
	// (for example, "Beta" before "alpha"), which is surprising for users and
	// makes case-insensitive de-duplication non-deterministic across edits.
	sort.SliceStable(result, func(i, j int) bool {
		left, right := strings.ToLower(result[i]), strings.ToLower(result[j])
		if left == right {
			return result[i] < result[j]
		}
		return left < right
	})
	return result
}
