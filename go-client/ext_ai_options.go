package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const aiPromptLimit = 1200

// 只有用途判断规则可编辑，分类清单、输入和输出协议由程序固定。
const aiDefaultPrompt = "按软件的主要用途判断。原分类是关键词规则按名字粗分的，仅供参考，不对就改；但从名称和文件名看不出用途、判断不了的，原样填回原分类。卸载程序、帮助文档、发行说明这类不属于任何一类的附属项归入「" + defaultCategory + "」；命令行环境只有在清单里没有合适的去处时才放这里。"

type AIClassifyPreset struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Prompt        string `json:"prompt"`
	DefaultPrompt string `json:"defaultPrompt"`
}

type AIClassifyOptions struct {
	Preset       string             `json:"preset"`
	Presets      []AIClassifyPreset `json:"presets"`
	PromptLimit  int                `json:"promptLimit"`
	CacheEntries int                `json:"cacheEntries"`
}

var aiPresets = []AIClassifyPreset{
	{ID: "balanced", Name: "通用整理", DefaultPrompt: aiDefaultPrompt},
	{ID: "careful", Name: "保守分类", DefaultPrompt: "优先保留已有分类。仅当用途非常明确且原分类明显不符或为「默认」时才调整。不熟悉的软件、文档和附属工具保持原分类。"},
	{ID: "work", Name: "办公协作", DefaultPrompt: "按日常工作场景区分办公、会议通讯、项目协作和文件管理。套件的辅助工具尽量与主程序同类。没有匹配分类或用途不明时保留原分类。"},
	{ID: "developer", Name: "开发工具", DefaultPrompt: "优先识别编辑器、终端、版本控制、调试、数据库和容器工具。按主要开发用途选择最具体的已有分类；不要把普通系统工具一概当作开发工具。无法判断时保留原分类。"},
}

// GGDesk 在一个进程内共用一个库。清空时不允许仍在等待模型的任务回填缓存。
var aiClassifyMu sync.Mutex

func (a *App) ensureAIStorage() error {
	if err := a.ensureDB(); err != nil {
		return err
	}
	_, err := a.db.Exec(`CREATE TABLE IF NOT EXISTS ext_ai_options (
		id INTEGER PRIMARY KEY CHECK(id = 1), preset TEXT NOT NULL, prompts TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS ext_ai_cache (
		scope TEXT NOT NULL, input TEXT NOT NULL, settled TEXT NOT NULL, category TEXT NOT NULL,
		PRIMARY KEY (scope, input)
	)`)
	return err
}

func (a *App) GetAIClassifyOptions() (AIClassifyOptions, error) {
	if err := a.requireExtension("ggdesk.ai"); err != nil {
		return AIClassifyOptions{}, err
	}
	return a.aiClassifyOptions()
}

func (a *App) aiClassifyOptions() (AIClassifyOptions, error) {
	if err := a.ensureAIStorage(); err != nil {
		return AIClassifyOptions{}, err
	}
	var selected, raw string
	err := a.db.QueryRow("SELECT preset, prompts FROM ext_ai_options WHERE id = 1").Scan(&selected, &raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AIClassifyOptions{}, err
	}
	var overrides map[string]string
	if raw != "" && json.Unmarshal([]byte(raw), &overrides) != nil {
		return AIClassifyOptions{}, errors.New("分类预设数据格式有误")
	}
	options := AIClassifyOptions{Preset: aiPresets[0].ID, PromptLimit: aiPromptLimit}
	for _, p := range aiPresets {
		if p.ID == selected {
			options.Preset = selected
		}
		p.Prompt = p.DefaultPrompt
		if custom := overrides[p.ID]; custom != "" {
			p.Prompt = custom
		}
		options.Presets = append(options.Presets, p)
	}
	err = a.db.QueryRow("SELECT COUNT(*) FROM ext_ai_cache").Scan(&options.CacheEntries)
	return options, err
}

// SaveAIClassifyOptions 一次提交所选预设和各预设的草稿，不经过模型连接设置。
func (a *App) SaveAIClassifyOptions(preset string, prompts map[string]string) (AIClassifyOptions, error) {
	if err := a.requireExtension("ggdesk.ai"); err != nil {
		return AIClassifyOptions{}, err
	}
	overrides := make(map[string]string)
	selected, known := false, 0
	for _, p := range aiPresets {
		selected = selected || p.ID == preset
		text, ok := prompts[p.ID]
		if !ok {
			continue
		}
		known++
		text = strings.TrimSpace(text)
		if text == "" || utf8.RuneCountInString(text) > aiPromptLimit || strings.IndexFunc(text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
		}) >= 0 {
			return AIClassifyOptions{}, errors.New("分类提示词不能为空、超长或含异常控制字符")
		}
		if text != p.DefaultPrompt {
			overrides[p.ID] = text
		}
	}
	if !selected || known != len(prompts) {
		return AIClassifyOptions{}, errors.New("未知的分类预设")
	}
	if err := a.ensureAIStorage(); err != nil {
		return AIClassifyOptions{}, err
	}
	raw, err := json.Marshal(overrides)
	if err != nil {
		return AIClassifyOptions{}, err
	}
	if _, err = a.db.Exec("INSERT OR REPLACE INTO ext_ai_options (id, preset, prompts) VALUES (1, ?, ?)", preset, string(raw)); err != nil {
		return AIClassifyOptions{}, err
	}
	return a.aiClassifyOptions()
}

func (a *App) ClearAIClassifyCache() error {
	if err := a.requireExtension("ggdesk.ai"); err != nil {
		return err
	}
	if !aiClassifyMu.TryLock() {
		return errors.New("分类进行中，请结束后再清空缓存")
	}
	defer aiClassifyMu.Unlock()
	if err := a.ensureAIStorage(); err != nil {
		return err
	}
	_, err := a.db.Exec("DELETE FROM ext_ai_cache")
	return err
}
