package main

import (
	"reflect"
	"testing"
	"time"
)

func TestParseCornerSettings(t *testing.T) {
	// 默认：关着，四个角都不做任何事。
	settings := parseCornerSettings(map[string]string{})
	if settings.Enabled || settings.DelayMs != defaultCornerDelayMs {
		t.Errorf("默认值不对：%+v", settings)
	}
	for _, corner := range hotCorners {
		if settings.action(corner) != cornerActionNone {
			t.Errorf("默认时%s 不该有动作，现在是 %s", hotCornerTitle(corner), settings.action(corner))
		}
	}
	settings = parseCornerSettings(map[string]string{
		"corner_enabled": "true", "corner_delay_ms": " 800 ", "corner_tl": "toggle", "corner_br": "lock", "corner_tr": "bogus", "corner_bl": "",
	})
	if !settings.Enabled || settings.DelayMs != 800 {
		t.Errorf("开关 / 停留时长没读对：%+v", settings)
	}
	if settings.action(cornerTopLeft) != cornerActionToggle || settings.action(cornerBottomRight) != cornerActionLock {
		t.Errorf("动作没读对：%+v", settings.Actions)
	}
	if settings.action(cornerTopRight) != cornerActionNone || settings.action(cornerBottomLeft) != cornerActionNone {
		t.Errorf("不认识的动作应当回到「不做任何事」：%+v", settings.Actions)
	}
	// 停留时长：写坏的回到默认，太大的收到上限，负数也回到默认。
	for value, want := range map[string]int{"abc": defaultCornerDelayMs, "-5": defaultCornerDelayMs, "0": 0, "99999": cornerDelayMaxMs} {
		if got := parseCornerSettings(map[string]string{"corner_delay_ms": value}).DelayMs; got != want {
			t.Errorf("停留时长 %q 读成 %d，应为 %d", value, got, want)
		}
	}
	// 保存用的大写 TRUE 不认（和别的开关项一致）。
	if parseCornerSettings(map[string]string{"corner_enabled": "TRUE"}).Enabled {
		t.Errorf("只有小写的 true 才算开着")
	}
}

func TestCornerSettingsRoundTrip(t *testing.T) {
	settings := HotCornerSettings{Enabled: true, DelayMs: 500, Actions: map[string]string{"tl": "summon", "tr": "desktop", "bl": "settings", "br": "none"}}
	back := parseCornerSettings(settings.values())
	if !reflect.DeepEqual(back, normalizeCornerSettings(settings)) {
		t.Errorf("存回去再读出来变了：%+v", back)
	}
	// 界面传来的东西不可信：缺的角补上、不认识的动作丢掉、停留时长限制在范围内。
	normalized := normalizeCornerSettings(HotCornerSettings{Enabled: true, DelayMs: 999999, Actions: map[string]string{"tl": "nope", "xx": "lock"}})
	if normalized.DelayMs != cornerDelayMaxMs || len(normalized.Actions) != len(hotCorners) {
		t.Errorf("没有规范化：%+v", normalized)
	}
	for _, corner := range hotCorners {
		if normalized.action(corner) != cornerActionNone {
			t.Errorf("%s 不该有动作：%+v", hotCornerTitle(corner), normalized.Actions)
		}
	}
	if len(cornerActions) < 2 || cornerActions[0].Action != cornerActionNone {
		t.Errorf("动作清单的第一项应当是「不做任何事」")
	}
}

// 四个角在 1920×1080 的桌面上，停留 300 毫秒才触发。
func cornerTestTracker() *cornerTracker {
	return newCornerTracker(map[hotCorner][2]int{
		cornerTopLeft: {0, 0}, cornerTopRight: {1919, 0}, cornerBottomLeft: {0, 1079}, cornerBottomRight: {1919, 1079},
	}, cornerZonePX, 300*time.Millisecond)
}

// 停满才触发，而且只触发一次；离开再回来才能再触发。
func TestCornerTrackerFiresAfterDwell(t *testing.T) {
	tracker := cornerTestTracker()
	step := func(ms int, x, y int) (hotCorner, bool) {
		return tracker.update(x, y, time.Duration(ms)*time.Millisecond, false)
	}
	if _, fired := step(0, 500, 500); fired {
		t.Fatalf("鼠标在屏幕中间不该触发")
	}
	if _, fired := step(1000, 0, 0); fired {
		t.Fatalf("刚进角不该立刻触发")
	}
	if _, fired := step(1299, 1, 1); fired {
		t.Fatalf("还没停满就触发了")
	}
	if corner, fired := step(1300, 2, 2); !fired || corner != cornerTopLeft {
		t.Fatalf("停满了该触发左上角，得到 %q, %v", corner, fired)
	}
	if corner, fired := step(5000, 0, 0); fired {
		t.Fatalf("鼠标没离开不该再触发，得到 %q", corner)
	}
	if _, fired := step(5100, 500, 500); fired {
		t.Fatalf("离开角的时候不该触发")
	}
	if _, fired := step(5200, 0, 0); fired {
		t.Fatalf("回到角里要重新计时")
	}
	if corner, fired := step(5500, 0, 0); !fired || corner != cornerTopLeft {
		t.Fatalf("重新停满该再触发一次，得到 %q, %v", corner, fired)
	}
	// 别的角。
	step(6000, 1919, 1079)
	if corner, fired := step(6400, 1919, 1079); !fired || corner != cornerBottomRight {
		t.Fatalf("右下角该触发，得到 %q, %v", corner, fired)
	}
}

// 角的大小：横向、纵向都在 4 像素以内才算在角里。
func TestCornerTrackerZone(t *testing.T) {
	for _, c := range []struct {
		x, y   int
		inside bool
	}{{0, 0, true}, {4, 4, true}, {5, 0, false}, {0, 5, false}, {1915, 0, true}, {1914, 0, false}} {
		tracker := cornerTestTracker()
		if _, inside := tracker.cornerAt(c.x, c.y); inside != c.inside {
			t.Errorf("(%d,%d) 在角里 = %v，应为 %v", c.x, c.y, inside, c.inside)
		}
	}
	// 只有被盯着的角才算：没配动作的角不在 points 里。
	only := newCornerTracker(map[hotCorner][2]int{cornerTopLeft: {0, 0}}, cornerZonePX, 0)
	if _, inside := only.cornerAt(1919, 1079); inside {
		t.Errorf("没盯着的角不该算在角里")
	}
}

// 刚开始看鼠标时它就停在角里（比如刚启动、刚从睡眠里醒来）：不算，要等它离开过。
// 拖着东西进角的也一样：拖完了还停在角里也不触发。
func TestCornerTrackerWaitsForALeave(t *testing.T) {
	tracker := cornerTestTracker()
	step := func(ms int, x, y int, dragging bool) (hotCorner, bool) {
		return tracker.update(x, y, time.Duration(ms)*time.Millisecond, dragging)
	}
	if corner, fired := step(0, 0, 0, false); fired {
		t.Fatalf("一上来鼠标就在角里不该触发：%q", corner)
	}
	if corner, fired := step(10000, 0, 0, false); fired {
		t.Fatalf("一直停在角里也不该触发：%q", corner)
	}
	step(10100, 300, 300, false)
	step(10200, 0, 0, false)
	if corner, fired := step(11000, 0, 0, false); !fired || corner != cornerTopLeft {
		t.Fatalf("离开过之后停满该触发，得到 %q, %v", corner, fired)
	}

	tracker = cornerTestTracker()
	step(0, 300, 300, true)
	step(100, 1919, 0, true)
	if corner, fired := step(2000, 1919, 0, true); fired {
		t.Fatalf("拖着东西停在角里不该触发：%q", corner)
	}
	if corner, fired := step(3000, 1919, 0, false); fired {
		t.Fatalf("拖完了还停在角里也不该触发：%q", corner)
	}
	step(3100, 900, 900, false)
	step(3200, 1919, 0, false)
	if corner, fired := step(3600, 1919, 0, false); !fired || corner != cornerTopRight {
		t.Fatalf("离开再回来停满该触发，得到 %q, %v", corner, fired)
	}
}

// 存和读走的是同一份值；存下来的只有鼠标边角自己的几项，别的设置项原样不动。
func TestSaveHotCornerSettings(t *testing.T) {
	stored := map[string]string{"theme": "dark", "corner_enabled": "false"}
	originalLoad, originalStore := loadSettingsSection, storeSettingsSection
	loadSettingsSection = func() (map[string]string, error) { return map[string]string{}, nil }
	storeSettingsSection = func(values map[string]string) error {
		for key, value := range values {
			stored[key] = value
		}
		return nil
	}
	t.Cleanup(func() { loadSettingsSection, storeSettingsSection = originalLoad, originalStore })
	app := &App{}
	if err := app.SaveHotCornerSettings(HotCornerSettings{Enabled: true, DelayMs: 200, Actions: map[string]string{"tl": "summon"}}); err != nil {
		t.Fatal(err)
	}
	if stored["theme"] != "dark" || stored["corner_enabled"] != "true" || stored["corner_delay_ms"] != "200" || stored["corner_tl"] != "summon" || stored["corner_br"] != "none" {
		t.Errorf("存下来的不对：%v", stored)
	}
	loadSettingsSection = func() (map[string]string, error) { return stored, nil }
	back := app.GetHotCornerSettings()
	if !back.Enabled || back.DelayMs != 200 || back.action(cornerTopLeft) != cornerActionSummon || back.action(cornerBottomRight) != cornerActionNone {
		t.Errorf("读回来的不对：%+v", back)
	}
}

// 界面保存整个设置包时，后端自管的几项不会被旧值冲掉。
func TestPreserveBackendOwnedSettings(t *testing.T) {
	stored := map[string]string{"theme": "light", "desktop_fence_enabled": "true", "desktop_fence_boxes": `[{"kind":"file"}]`, "corner_tl": "lock", "focus_running": "false"}
	settings := map[string]string{"theme": "dark", "desktop_fence_enabled": "false", "desktop_fence_boxes": "", "corner_tl": "none", "focus_running": "true"}
	preserveBackendOwnedSettings(settings, stored)
	if settings["theme"] != "dark" || settings["focus_running"] != "true" {
		t.Errorf("界面自己的设置项应当照界面给的存：%v", settings)
	}
	if settings["desktop_fence_enabled"] != "true" || settings["desktop_fence_boxes"] != `[{"kind":"file"}]` || settings["corner_tl"] != "lock" {
		t.Errorf("后端自管的设置项被冲掉了：%v", settings)
	}
	if isBackendOwnedSetting("hotkey") || isBackendOwnedSetting("desktop_fence") || !isBackendOwnedSetting("corner_delay_ms") {
		t.Errorf("哪些算后端自管的判断不对")
	}
}
