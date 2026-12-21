package main

import (
	"errors"
	"testing"
)

func TestNormalizePopupPosition(t *testing.T) {
	cases := map[string]string{
		"cursor":   popupCursor,
		"center":   popupCenter,
		"remember": popupRemember,
		"":         popupRemember,
		"middle":   popupRemember,
		"CURSOR":   popupRemember,
	}
	for input, want := range cases {
		if got := normalizePopupPosition(input); got != want {
			t.Fatalf("normalizePopupPosition(%q) = %q, want %q", input, got, want)
		}
	}
}

// 主屏 1920x1080、底部 48px 任务栏；副屏在主屏右边。窗口 760x560。
func popupTestFixture() (displays []displayArea, width, height int) {
	displays = []displayArea{testDisplay(0, 0, 1920, 1080, true), testDisplay(1920, 0, 3840, 1080, false)}
	return displays, 760, 560
}

func TestPopupWindowPositionCentersOnPrimaryByDefault(t *testing.T) {
	displays, w, h := popupTestFixture()
	for _, position := range []string{popupRemember, popupCenter, ""} {
		// cursor 在副屏上也不影响：center 永远是主屏。
		x, y, ok := popupWindowPosition(position, 3000, 500, w, h, displays)
		if !ok {
			t.Fatalf("%s: unknown displays", position)
		}
		// remember 由调用方直接跳过（不调这个函数）；这里只要求它算出来的也是主屏正中，方便对照。
		assertGeometry(t, x, y, w, h, 580, 236, w, h)
	}
}

func TestPopupWindowPositionFollowsCursor(t *testing.T) {
	displays, w, h := popupTestFixture()
	x, y, ok := popupWindowPosition(popupCursor, 3000, 500, w, h, displays)
	if !ok {
		t.Fatal("displays are known")
	}
	assertGeometry(t, x, y, w, h, 1920+580, 236, w, h)
	// 鼠标在主屏：落在主屏。
	x, y, _ = popupWindowPosition(popupCursor, 100, 100, w, h, displays)
	assertGeometry(t, x, y, w, h, 580, 236, w, h)
}

func TestPopupWindowPositionWithCursorOffScreenUsesNearest(t *testing.T) {
	displays, w, h := popupTestFixture()
	// 鼠标在所有屏幕的下方偏右（虚拟桌面之外）：离副屏更近，落在副屏。
	x, y, _ := popupWindowPosition(popupCursor, 3700, 2000, w, h, displays)
	assertGeometry(t, x, y, w, h, 1920+580, 236, w, h)
	// 偏左下方：离主屏近。
	x, y, _ = popupWindowPosition(popupCursor, 100, 2000, w, h, displays)
	assertGeometry(t, x, y, w, h, 580, 236, w, h)
}

func TestPopupWindowPositionKeepsWindowInsideWorkArea(t *testing.T) {
	displays, _, _ := popupTestFixture()
	// 窗口比工作区还高：先缩到工作区高度，再贴着工作区放。
	x, y, ok := popupWindowPosition(popupCenter, 0, 0, 1800, 2000, displays)
	if !ok {
		t.Fatal("displays are known")
	}
	assertGeometry(t, x, y, 1800, 2000, 60, 0, 1800, 2000)
}

func TestPopupWindowPositionWithoutDisplays(t *testing.T) {
	if _, _, ok := popupWindowPosition(popupCenter, 0, 0, 10, 10, nil); ok {
		t.Fatal("no displays: nothing to compute")
	}
}

func TestDisplayAt(t *testing.T) {
	displays, _, _ := popupTestFixture()
	if got := displayAt(displays, 10, 10, displays[1]); !got.primary {
		t.Fatal("point inside the primary monitor must pick it")
	}
	if got := displayAt(displays, 1920, 1079, displays[0]); got.primary {
		t.Fatal("x = 1920 is the first pixel of the second monitor")
	}
	// 屏幕外面的点取离它最近的：副屏正下方离副屏最近。
	if got := displayAt(displays, 3000, 3000, displays[0]); got.primary {
		t.Fatal("a point straight below the second monitor is nearest to it")
	}
}

// focusRunning 只认显式的 true：老配置没有这一项、读不到设置，都按关。
func TestFocusRunningRequiresExplicitOptIn(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "false": false, "": false} {
		app := &App{}
		app.readSettings = func() (SettingsBundle, error) {
			return SettingsBundle{Settings: map[string]string{"focus_running": value}}, nil
		}
		if got := app.focusRunning(); got != want {
			t.Fatalf("focus_running = %q: focusRunning = %v, want %v", value, got, want)
		}
	}
	app := &App{readSettings: func() (SettingsBundle, error) {
		return SettingsBundle{}, errors.New("config unreadable")
	}}
	if app.focusRunning() {
		t.Fatal("unreadable settings must keep the old behaviour")
	}
}

func TestPopupPositionSettingFallsBackToRemember(t *testing.T) {
	app := &App{readSettings: func() (SettingsBundle, error) {
		return SettingsBundle{Settings: map[string]string{"hotkey_position": "cursor"}}, nil
	}}
	if got := app.popupPositionSetting(); got != popupCursor {
		t.Fatalf("popupPositionSetting = %q, want cursor", got)
	}
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: map[string]string{"hotkey_position": "somewhere-else"}}, nil
	}
	if got := app.popupPositionSetting(); got != popupRemember {
		t.Fatalf("popupPositionSetting = %q, want remember", got)
	}
}
