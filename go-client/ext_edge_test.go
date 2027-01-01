package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func edgeTestPlugins(a *App, enabled, system bool) {
	if a.plugins == nil {
		a.plugins = &pluginStore{}
	}
	a.plugins.active.Store(&map[string]bool{edgeID: enabled, "ggdesk.system": system})
}

func TestEdgeBarService(t *testing.T) {
	oldService, load, store := processEdgeBar, loadSettingsSection, storeSettingsSection
	s := &edgeBarService{}
	processEdgeBar = s
	t.Cleanup(func() {
		s.shutdown()
		processEdgeBar, loadSettingsSection, storeSettingsSection = oldService, load, store
	})
	var raw string
	var loadErr, saveErr, startErr error
	var starts, activated, loads int
	var live atomic.Int32
	loadSettingsSection = func() (map[string]string, error) {
		loads++
		return map[string]string{settingEdgeBar: raw}, loadErr
	}
	storeSettingsSection = func(values map[string]string) error {
		if len(values) != 1 || values[settingEdgeBar] == "" {
			t.Fatalf("unexpected write: %v", values)
		}
		if saveErr == nil {
			raw = values[settingEdgeBar]
		}
		return saveErr
	}
	s.start = func(ctx context.Context, run *edgeBarRun) (func(), error) {
		starts++
		if startErr != nil {
			return nil, startErr
		}
		var active atomic.Bool
		go func() {
			<-ctx.Done()
			if active.Load() {
				live.Add(-1)
			}
			close(run.done)
		}()
		return func() {
			active.Store(true)
			activated++
			if live.Add(1) != 1 {
				t.Fatal("overlapping listeners")
			}
		}, nil
	}
	a := &App{}
	c := defaultEdgeBarSettings()
	c.Enabled = true
	a.syncEdgeBar()
	if _, err := a.GetEdgeBarSettings(); !errors.Is(err, errPluginInactive) {
		t.Fatal(err)
	}
	if _, err := a.SaveEdgeBarSettings(c); !errors.Is(err, errPluginInactive) || starts != 0 || loads != 0 || raw != "" {
		t.Fatal("inactive plugin used storage or started")
	}
	edgeTestPlugins(a, true, false)
	for _, bad := range []string{"", "{", `{"enabled":true,"delayMs":50}`, `{"enabled":true,"source":"other"}`} {
		raw = bad
		a.syncEdgeBar()
		got, err := a.GetEdgeBarSettings()
		if err != nil || got != defaultEdgeBarSettings() || starts != 0 {
			t.Fatalf("invalid defaults: %+v %v", got, err)
		}
	}
	raw = ""
	for _, edit := range []func(*EdgeBarSettings){
		func(c *EdgeBarSettings) { c.Side = "top" },
		func(c *EdgeBarSettings) { c.DelayMs = 99 },
		func(c *EdgeBarSettings) { c.DelayMs = 2001 },
		func(c *EdgeBarSettings) { c.Category = "A\nnew=1" },
		func(c *EdgeBarSettings) { c.Source = "other" },
	} {
		bad := c
		edit(&bad)
		if _, err := a.SaveEdgeBarSettings(bad); err == nil || raw != "" || starts != 0 {
			t.Fatalf("invalid settings accepted: %+v", bad)
		}
	}
	c.Source, c.Category = "category", "  研发 = 中文 & '  "
	saved, err := a.SaveEdgeBarSettings(c)
	if err != nil || saved.Category != "研发 = 中文 & '" || live.Load() != 1 {
		t.Fatalf("save: %+v %v", saved, err)
	}
	first := s.running
	a.syncEdgeBar()
	if got, err := a.GetEdgeBarSettings(); err != nil || got != saved || s.running != first || starts != 1 {
		t.Fatalf("read/reapply: %+v %v", got, err)
	}
	original := raw
	c.Side = "right"
	saveErr = errors.New("disk full")
	if _, err := a.SaveEdgeBarSettings(c); !errors.Is(err, saveErr) || raw != original || s.running != first || activated != 1 {
		t.Fatal("failed write replaced running service")
	}
	saveErr = nil
	startErr = errors.New("window failure")
	if _, err := a.SaveEdgeBarSettings(c); !errors.Is(err, startErr) || raw != original || s.running != first {
		t.Fatal("failed start changed settings")
	}
	startErr = nil
	if _, err := a.SaveEdgeBarSettings(c); err != nil || activated != 2 || s.running.settings.Side != "right" {
		t.Fatal("switch failed", err)
	}
	edgeTestPlugins(a, false, false)
	a.syncEdgeBar()
	if s.running != nil || live.Load() != 0 {
		t.Fatal("listener survived plugin disable")
	}
	edgeTestPlugins(a, true, false)
	a.syncEdgeBar()
	if live.Load() != 1 {
		t.Fatal("did not resume saved configuration")
	}
	loadErr = errors.New("settings unavailable")
	if !errors.Is(s.apply(a, nil), loadErr) || live.Load() != 0 {
		t.Fatal("failed read left listener running")
	}
	loadErr = nil
	a.syncEdgeBar()
	c.Enabled = false
	if _, err := a.SaveEdgeBarSettings(c); err != nil || live.Load() != 0 || s.running != nil {
		t.Fatal("switch off failed", err)
	}
	c.Enabled = true
	if _, err := a.SaveEdgeBarSettings(c); err != nil || live.Load() != 1 {
		t.Fatal(err)
	}
	a.stopEdgeBar()
	a.stopEdgeBar()
	a.syncEdgeBar()
	if _, err := a.SaveEdgeBarSettings(c); err == nil || live.Load() != 0 || s.running != nil {
		t.Fatal("shutdown restarted listener")
	}
}

func TestEdgeBarSourcesAndLaunch(t *testing.T) {
	a := newShortcutFixture(t)
	edgeTestPlugins(a, true, true)
	for i, name := range []string{"A", "B", "C", "deleted", "link"} {
		insertShortcut(t, a, int64(i+1), name, name+".exe", "custom", i)
	}
	insertShortcut(t, a, 6, "confirm", "sys:shutdown", "system", 6)
	insertShortcut(t, a, 7, "unknown", "sys:missing", "system", 7)
	insertShortcut(t, a, 8, "normal", "sys:taskmgr", "system", 8)
	insertShortcut(t, a, 9, "empty", "", "custom", 9)
	for _, statement := range []string{
		"UPDATE shortcuts SET run_count=8,last_run_at='2026-05-02',category='Tools' WHERE id=1",
		"UPDATE shortcuts SET run_count=4,last_run_at='2026-06-01',is_pinned=1,category='Tools' WHERE id=2",
		"UPDATE shortcuts SET run_count=1,last_run_at='2026-06-01',is_pinned=1,sort_order=-1 WHERE id=3",
		"UPDATE shortcuts SET deleted_at='gone',is_pinned=1,run_count=99 WHERE id=4",
		"UPDATE shortcuts SET exe_path='',lnk_path='link.lnk' WHERE id=5",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	c := defaultEdgeBarSettings()
	for _, test := range []struct {
		source, category string
		want             []int64
	}{
		{"frequent", "", []int64{1, 2, 3, 5, 8}},
		{"recent", "", []int64{3, 2, 1}},
		{"pinned", "", []int64{3, 2}},
		{"category", "Tools", []int64{2, 1}},
		{"category", "' OR 1=1 --", nil},
	} {
		c.Source, c.Category = test.source, test.category
		items, err := a.edgeItems(ctx, c, 0)
		var ids []int64
		for _, item := range items {
			ids = append(ids, item.id)
		}
		if err != nil || !slices.Equal(ids, test.want) {
			t.Fatalf("%s: %v %v", test.source, ids, err)
		}
	}
	edgeTestPlugins(a, true, false)
	c = defaultEdgeBarSettings()
	items, err := a.edgeItems(ctx, c, 0)
	if err != nil || len(items) != 4 {
		t.Fatalf("system gate: %v %v", items, err)
	}
	run := &edgeBarRun{app: a, settings: c}
	var launched []int64
	launch := func(id int64) error { launched = append(launched, id); return nil }
	if err := run.launch(ctx, items[0], launch); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := run.launch(cancelled, items[0], launch); err == nil {
		t.Fatal("cancelled launch allowed")
	}
	edgeTestPlugins(a, true, true)
	for _, change := range []string{"args='changed'", "source_type='system',exe_path='sys:shutdown'", "deleted_at='gone'"} {
		if _, err := a.db.Exec("UPDATE shortcuts SET " + change + " WHERE id=1"); err != nil {
			t.Fatal(err)
		}
		if err := run.launch(ctx, items[0], launch); err == nil {
			t.Fatal("stale launch", change)
		}
	}
	edgeTestPlugins(a, false, false)
	if err := run.launch(ctx, items[1], launch); !errors.Is(err, errPluginInactive) || !slices.Equal(launched, []int64{1}) {
		t.Fatalf("launched=%v err=%v", launched, err)
	}
}

func TestEdgeBarConcurrentTransitions(t *testing.T) {
	original := storeSettingsSection
	t.Cleanup(func() { storeSettingsSection = original })
	var writes, live, peak atomic.Int32
	storeSettingsSection = func(map[string]string) error {
		writes.Add(1)
		return nil
	}
	a := &App{}
	edgeTestPlugins(a, true, false)
	c := defaultEdgeBarSettings()
	c.Enabled = true
	preparing, proceed := make(chan struct{}), make(chan struct{})
	s := &edgeBarService{}
	t.Cleanup(s.shutdown)
	first := true
	s.start = func(ctx context.Context, run *edgeBarRun) (func(), error) {
		if first {
			first = false
			close(preparing)
			<-proceed
		}
		var active atomic.Bool
		go func() {
			<-ctx.Done()
			if active.Load() {
				live.Add(-1)
			}
			close(run.done)
		}()
		return func() {
			active.Store(true)
			peak.Store(max(peak.Load(), live.Add(1)))
		}, nil
	}
	result := make(chan error, 1)
	go func() { result <- s.apply(a, &c) }()
	<-preparing
	edgeTestPlugins(a, false, false)
	close(proceed)
	if err := <-result; !errors.Is(err, errPluginInactive) || writes.Load() != 0 || peak.Load() != 0 {
		t.Fatalf("disable during prepare: err=%v writes=%d peak=%d", err, writes.Load(), peak.Load())
	}
	edgeTestPlugins(a, true, false)
	var group sync.WaitGroup
	for i := range 32 {
		group.Go(func() {
			next := c
			next.DelayMs = 100 + i*50
			next.Enabled = i%4 != 0
			if err := s.apply(a, &next); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if err := s.apply(a, &c); err != nil || peak.Load() != 1 || live.Load() != 1 || writes.Load() != 33 {
		t.Fatalf("overlap: err=%v peak=%d live=%d writes=%d", err, peak.Load(), live.Load(), writes.Load())
	}
	run := s.running
	complete, stopped := make(chan struct{}), make(chan struct{})
	run.launches.Go(func() { <-complete })
	go func() { s.shutdown(); close(stopped) }()
	<-run.done
	select {
	case <-stopped:
		close(complete)
		t.Fatal("shutdown skipped outstanding launch")
	default:
		close(complete)
	}
	<-stopped
	if live.Load() != 0 || s.running != nil {
		t.Fatal("shutdown left an active listener")
	}
}

func TestEdgeBarMonitors(t *testing.T) {
	left := rectValue{-1600, -500, 0, 500}
	right := rectValue{0, 0, 1920, 1080}
	occupied := func(x, y int) bool { return edgeContains(left, x, y) || edgeContains(right, x, y) }
	for _, test := range []struct {
		m    rectValue
		x, y int
		side string
		want bool
	}{
		{left, -1, -50, "right", true},
		{left, -1, 110, "right", false},
		{left, -1600, -490, "left", false},
		{left, -1598, -250, "left", true},
		{left, -1597, -250, "left", false},
		{right, 0, 499, "left", false},
		{right, 0, 500, "left", true},
		{right, 1919, 1050, "right", true},
		{right, 1920, 1050, "right", false},
	} {
		if edgeExposed(test.m, test.x, test.y, test.side, occupied) != test.want {
			t.Errorf("wrong boundary: %+v", test)
		}
	}
	if !edgeFullscreen(left, left, "Game", false) ||
		edgeFullscreen(left, right, "Game", false) ||
		edgeFullscreen(left, left, "WorkerW", false) ||
		edgeFullscreen(left, left, "Editor", true) ||
		edgeFullscreen(left, rectValue{-1600, -500, 0, 450}, "Editor", false) {
		t.Fatal("foreground classification")
	}
}

func TestEdgeBarDwell(t *testing.T) {
	m := rectValue{0, 0, 1920, 1080}
	var tracker edgeTracker
	start := time.Unix(100, 0)
	check := func(ms, y int, inside, blocked, want bool) {
		t.Helper()
		got := tracker.update(start.Add(time.Duration(ms)*time.Millisecond), m, y, inside, blocked, 200*time.Millisecond)
		if got != want {
			t.Fatalf("t=%d fired=%t state=%+v", ms, got, tracker)
		}
	}
	check(0, 200, true, false, false)
	check(200, 200, true, false, false)
	check(250, 200, false, false, false)
	check(300, 200, true, false, false)
	check(400, 200, true, true, false)
	check(650, 200, true, false, false)
	check(700, 200, false, false, false)
	check(750, 200, true, false, false)
	check(900, 260, true, false, false)
	check(950, 260, true, false, false)
	check(1100, 261, true, false, true)
	check(1350, 261, true, false, false)
	check(1400, 261, false, false, false)
	check(1450, 261, true, false, false)
	m = rectValue{-1600, 0, 0, 1080}
	check(1650, 261, true, false, false)
	check(5000, 261, true, false, false)
}

func TestEdgeBarLayoutAndInput(t *testing.T) {
	work := rectValue{-1900, -740, -1100, -120}
	for _, side := range []string{"left", "right"} {
		for _, scale := range []float64{1, 1.5, 2, 3} {
			for _, y := range []int{-780, -500, -80} {
				l, ok := edgePlacement(work, side, y, 150, scale)
				r := l.bounds
				if !ok || r.top < work.top || r.left < work.left || r.right > work.right || r.bottom > work.bottom ||
					l.header+l.rows*l.row > r.height() || l.rows < 1 || l.rows > 9 {
					t.Fatalf("clipping: %+v", l)
				}
			}
		}
	}
	if _, ok := edgePlacement(rectValue{0, 0, 80, 80}, "left", 22, 0, 1); ok {
		t.Fatal("impossible work area")
	}
	l, _ := edgePlacement(work, "right", -500, 52, 1)
	v := edgeList{edgeLayout: l, count: 52, hover: edgeNoHit, pressed: edgeNoHit}
	y, x := l.header+l.row/2, 20
	if v.rotate(-60) || !v.rotate(-60) || v.offset != 3 {
		t.Fatalf("wheel delta %d, offset %d", v.wheel, v.offset)
	}
	v.press(x, y)
	if v.release(x+2, y) != 3 {
		t.Fatal("wrong click target")
	}
	v.press(x, y)
	v.move(x+20, y)
	if v.release(x, y) != edgeNoHit {
		t.Fatal("drag back launched")
	}
	v.press(x, y)
	v.scroll(1)
	if v.release(x, y) != edgeNoHit {
		t.Fatal("scrolled press launched")
	}
	v.scroll(1000)
	w := l.bounds.width()
	if v.offset != 52-l.rows || l.hit(x, y+(l.rows-1)*l.row, v.offset, v.count) != 51 ||
		l.hit(w-18, 15, v.offset, v.count) != edgeClose || l.hit(w-45, 15, v.offset, v.count) != edgeNoHit ||
		l.hit(w-70, 15, v.offset, v.count) != edgePrev {
		t.Fatal("last page controls")
	}
	v.scroll(-1000)
	if v.offset != 0 || l.hit(w-45, 15, 0, v.count) != edgeNext || l.hit(x, y, 0, 0) != edgeNoHit {
		t.Fatal("first page controls")
	}
	var outside time.Time
	now := time.Unix(100, 0)
	if l.dismiss(now, &outside, -1101, -500, work, "right", false) ||
		l.dismiss(now.Add(time.Second), &outside, -1101, -500, work, "right", false) ||
		l.dismiss(now, &outside, -1800, -500, work, "right", false) ||
		!l.dismiss(now.Add(300*time.Millisecond), &outside, -1800, -500, work, "right", false) ||
		!l.dismiss(now, &outside, -1800, -500, work, "right", true) {
		t.Fatal("exit grace or outside click")
	}
}
