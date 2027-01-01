package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	edgeID         = "ggdesk.edge"
	settingEdgeBar = "edge_bar"
)

type EdgeBarSettings struct {
	Enabled  bool   `json:"enabled"`
	Side     string `json:"side"`
	DelayMs  int    `json:"delayMs"`
	Source   string `json:"source"`
	Category string `json:"category"`
}

func defaultEdgeBarSettings() EdgeBarSettings {
	return EdgeBarSettings{Side: "left", DelayMs: 400, Source: "frequent", Category: defaultCategory}
}

func (c *EdgeBarSettings) normalize() error {
	c.Category = cleanCategory(c.Category)
	if c.Side != "left" && c.Side != "right" {
		return errors.New("请选择屏幕左侧或右侧")
	}
	if c.DelayMs < 100 || c.DelayMs > 2000 {
		return errors.New("停留时间应为 100 至 2000 毫秒")
	}
	switch c.Source {
	case "frequent", "recent", "pinned", "category":
	default:
		return errors.New("未知的启动栏来源")
	}
	if strings.ContainsAny(c.Category, "\x00\r\n") || len(c.Category) > 4096 {
		return errors.New("分类名称无效")
	}
	return nil
}

func readEdgeBarSettings() (EdgeBarSettings, error) {
	c := defaultEdgeBarSettings()
	values, err := loadSettingsSection()
	if err != nil {
		return c, err
	}
	// 损坏的设置绝不能意外启用后台监听。
	if raw := values[settingEdgeBar]; raw != "" {
		if json.Unmarshal([]byte(raw), &c) != nil || c.normalize() != nil {
			return defaultEdgeBarSettings(), nil
		}
	}
	return c, nil
}

func (a *App) GetEdgeBarSettings() (EdgeBarSettings, error) {
	if err := a.requireExtension(edgeID); err != nil {
		return EdgeBarSettings{}, err
	}
	return readEdgeBarSettings()
}

func (a *App) SaveEdgeBarSettings(c EdgeBarSettings) (EdgeBarSettings, error) {
	if err := a.requireExtension(edgeID); err != nil {
		return EdgeBarSettings{}, err
	}
	if err := c.normalize(); err != nil {
		return EdgeBarSettings{}, err
	}
	return c, processEdgeBar.apply(a, &c)
}

// 一份虚拟桌面只需一个监听线程。零值不创建窗口、计时器或协程。
var processEdgeBar = &edgeBarService{}

type edgeBarService struct {
	mu      sync.Mutex
	closed  bool
	running *edgeBarRun
	start   func(context.Context, *edgeBarRun) (func(), error)
}

type edgeBarRun struct {
	app      *App
	settings EdgeBarSettings
	cancel   context.CancelFunc
	done     chan struct{}
	launches sync.WaitGroup
}

func (run *edgeBarRun) stop() {
	run.cancel()
	// 只有窗口线程能提交启动。先等它退出，再等已提交的启动结束，之后主程序才能关闭数据库。
	<-run.done
	run.launches.Wait()
}

func (s *edgeBarService) stopLocked() {
	if run := s.running; run != nil {
		run.stop()
		s.running = nil
	}
}

func (a *App) stopEdgeBar() {
	processEdgeBar.shutdown()
}

func (s *edgeBarService) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.stopLocked()
}

func (a *App) syncEdgeBar() {
	if err := processEdgeBar.apply(a, nil); err != nil {
		log.Printf("edge: %v", err)
	}
}

// 同步与保存串行。新线程只准备隐藏窗口，成功落盘并回收旧窗口后才开始计时。
func (s *edgeBarService) apply(a *App, save *EdgeBarSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !a.extensionEnabled(edgeID) {
		s.stopLocked()
		if save != nil {
			return errPluginInactive
		}
		return nil
	}
	var c EdgeBarSettings
	if save == nil {
		var err error
		if c, err = readEdgeBarSettings(); err != nil {
			s.stopLocked()
			return err
		}
	} else {
		c = *save
	}

	if s.running != nil {
		select {
		case <-s.running.done:
			s.stopLocked()
		default:
		}
	}
	var next *edgeBarRun
	var activate func()
	if c.Enabled && (s.running == nil || s.running.app != a || s.running.settings != c) {
		ctx, cancel := context.WithCancel(context.Background())
		next = &edgeBarRun{app: a, settings: c, cancel: cancel, done: make(chan struct{})}
		start := s.start
		if start == nil {
			start = startNativeEdgeBar
		}
		var err error
		activate, err = start(ctx, next)
		if err != nil {
			cancel()
			return err
		}
		if !a.extensionEnabled(edgeID) {
			next.stop()
			s.stopLocked()
			return errPluginInactive
		}
	}
	if save != nil {
		raw, err := json.Marshal(c)
		if err == nil {
			err = storeSettingsSection(map[string]string{settingEdgeBar: string(raw)})
		}
		if err != nil {
			if next != nil {
				next.stop()
			}
			return err
		}
	}
	if !c.Enabled || next != nil {
		s.stopLocked()
	}
	if next != nil {
		s.running = next
		activate()
	}
	return nil
}

type edgeItem struct {
	id                           int64
	name, path, link, kind, args string
}

func (item edgeItem) allowed(system bool) bool {
	if item.id <= 0 || strings.TrimSpace(item.name) == "" || (strings.TrimSpace(item.path) == "" && strings.TrimSpace(item.link) == "") {
		return false
	}
	if item.kind != "system" {
		return true
	}
	cmd, found := lookupSystemCommand(item.path)
	return system && found && !cmd.Confirm
}

// 同一条查询用于展示和点击前复核；只允许固定的排序表达式，分类始终绑定参数。
func (a *App) edgeItems(ctx context.Context, c EdgeBarSettings, id int64) ([]edgeItem, error) {
	if err := a.requireExtension(edgeID); err != nil {
		return nil, err
	}
	db := a.currentDB()
	if db == nil {
		return nil, errors.New("快捷方式库尚未就绪")
	}
	query := `SELECT id,name,COALESCE(exe_path,''),COALESCE(lnk_path,''),COALESCE(source_type,''),COALESCE(args,'')
		FROM shortcuts WHERE deleted_at IS NULL`
	var args []any
	if id != 0 {
		query += " AND id = ?"
		args = append(args, id)
	}
	switch c.Source {
	case "recent":
		query += " AND COALESCE(last_run_at,'') <> '' ORDER BY last_run_at DESC, id DESC"
	case "pinned":
		query += " AND is_pinned = 1 ORDER BY sort_order, LOWER(name), id"
	case "category":
		query += " AND COALESCE(NULLIF(TRIM(category),''), '默认') = ? ORDER BY " + shortcutOrderBy("custom") + ", id"
		args = append(args, c.Category)
	case "frequent":
		query += " ORDER BY COALESCE(run_count,0) DESC, last_run_at DESC, LOWER(name), id"
	default:
		return nil, errors.New("未知的启动栏来源")
	}
	system := a.extensionEnabled("ggdesk.system")
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []edgeItem
	for rows.Next() {
		var item edgeItem
		if err := rows.Scan(&item.id, &item.name, &item.path, &item.link, &item.kind, &item.args); err != nil {
			return nil, err
		}
		if item.allowed(system) {
			items = append(items, item)
		}
	}
	return items, rows.Err()
}

func (run *edgeBarRun) launch(ctx context.Context, item edgeItem, launch func(int64) error) error {
	items, err := run.app.edgeItems(ctx, run.settings, item.id)
	if err != nil {
		return err
	}
	if len(items) != 1 || items[0] != item {
		return errors.New("快捷方式已更改，请重新打开启动栏")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := run.app.requireExtension(edgeID); err != nil {
		return err
	}
	return launch(item.id)
}

func (run *edgeBarRun) open(ctx context.Context, item edgeItem) {
	a := run.app
	err := run.launch(ctx, item, a.LaunchShortcut)
	if ctx.Err() != nil || a.ctx == nil || !a.extensionEnabled(edgeID) {
		return
	}
	if err != nil {
		wailsruntime.EventsEmit(a.ctx, "desktop:error", err.Error())
	} else {
		wailsruntime.EventsEmit(a.ctx, "desktop:launched")
	}
}
