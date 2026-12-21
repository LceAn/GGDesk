package main

import (
	"errors"
	"testing"
)

// TestSystemCloseHidesOnlyWhenConfigured 系统发来的关闭请求（Alt+F4 等）只有在「关闭按钮行为」是
// 「最小化到托盘」、并且不是托盘菜单明确要求退出时，才改成收进托盘；设置读不到时照旧退出。
func TestSystemCloseHidesOnlyWhenConfigured(t *testing.T) {
	for action, want := range map[string]bool{"hide": true, "exit": false, "": false} {
		app := &App{}
		app.readSettings = func() (SettingsBundle, error) {
			return SettingsBundle{Settings: settingsWith(map[string]string{"close_action": action})}, nil
		}
		if got := app.systemCloseHides(); got != want {
			t.Fatalf("close_action = %q: systemCloseHides = %v, want %v", action, got, want)
		}
	}
	app := &App{}
	app.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{Settings: settingsWith(map[string]string{"close_action": "hide"})}, nil
	}
	if !app.systemCloseHides() {
		t.Fatal("with「最小化到托盘」a system close request must be turned into hiding")
	}
	// 托盘菜单的「退出 GGDesk」：立了记号，这次关闭就真的是退出。
	app.quitFromTray()
	if app.systemCloseHides() {
		t.Fatal("an explicit quit from the tray menu must not be turned into hiding")
	}
	broken := &App{}
	broken.readSettings = func() (SettingsBundle, error) {
		return SettingsBundle{}, errors.New("config unreadable")
	}
	if broken.systemCloseHides() {
		t.Fatal("when the settings cannot be read a close request must close as before")
	}
}

func TestParseGeometryRoundTrip(t *testing.T) {
	cases := []string{
		"1120x760+100+50",
		"1440x900-40-20",
		"760x560+0+0",
	}
	for _, value := range cases {
		width, height, x, y, ok := parseGeometry(value)
		if !ok {
			t.Fatalf("parseGeometry(%q) failed", value)
		}
		if got := formatGeometry(width, height, x, y); got != value {
			t.Fatalf("round trip = %q, want %q", got, value)
		}
	}
}

func TestParseGeometryRejectsGarbage(t *testing.T) {
	for _, value := range []string{"", "1120x760", "abc", "1120x760+100", "x760+0+0", "1120X760+0+0"} {
		if _, _, _, _, ok := parseGeometry(value); ok {
			t.Fatalf("parseGeometry(%q) should fail", value)
		}
	}
}

func TestParseGeometryTrimsWhitespace(t *testing.T) {
	if _, _, _, _, ok := parseGeometry("  1120x760+0+0  "); !ok {
		t.Fatal("surrounding whitespace should be tolerated")
	}
}

func TestFormatGeometryKeepsNegativeOffsets(t *testing.T) {
	if got := formatGeometry(1024, 768, -120, -40); got != "1024x768-120-40" {
		t.Fatalf("formatGeometry = %q", got)
	}
}

// testDisplay 造一台显示器，任务栏统一按 48px 放在屏幕底部。
func testDisplay(left, top, right, bottom int32, primary bool) displayArea {
	screen := rectValue{left: left, top: top, right: right, bottom: bottom}
	return displayArea{monitor: screen, work: rectValue{left: left, top: top, right: right, bottom: bottom - 48}, primary: primary}
}

func assertGeometry(t *testing.T, gotX, gotY, gotW, gotH, wantX, wantY, wantW, wantH int) {
	t.Helper()
	if gotX != wantX || gotY != wantY || gotW != wantW || gotH != wantH {
		t.Fatalf("got %dx%d%+d%+d, want %dx%d%+d%+d", gotW, gotH, gotX, gotY, wantW, wantH, wantX, wantY)
	}
}

// 本机实测：950x700 停在 +970+380 时底部正好压在 48px 的任务栏上，
// 按虚拟桌面（1080 高）夹取会放过它，必须按工作区（1032 高）夹取。
func TestFitWindowKeepsWindowOffTheTaskbar(t *testing.T) {
	x, y, w, h := fitWindowToDisplays(970, 380, 950, 700, []displayArea{testDisplay(0, 0, 1920, 1080, true)})
	assertGeometry(t, x, y, w, h, 970, 332, 950, 700)
}

func TestFitWindowKeepsSecondMonitorPosition(t *testing.T) {
	// 双屏并排：副屏从 x=1920 开始，窗口不该被拉回主屏。
	displays := []displayArea{testDisplay(0, 0, 1920, 1080, true), testDisplay(1920, 0, 3840, 1080, false)}
	x, y, w, h := fitWindowToDisplays(2000, 120, 1120, 760, displays)
	assertGeometry(t, x, y, w, h, 2000, 120, 1120, 760)
}

func TestFitWindowFallsBackToPrimaryWhenOffScreen(t *testing.T) {
	// 几何数据来自已拔掉的显示器：完全在所有屏幕之外，退回主屏并贴回工作区。
	displays := []displayArea{testDisplay(0, 0, 1920, 1080, true), testDisplay(1920, 0, 3840, 1080, false)}
	x, y, w, h := fitWindowToDisplays(5000, 3000, 1120, 760, displays)
	assertGeometry(t, x, y, w, h, 800, 272, 1120, 760)
}

func TestFitWindowShrinksOversizedWindow(t *testing.T) {
	x, y, w, h := fitWindowToDisplays(-50, -50, 2000, 1400, []displayArea{testDisplay(0, 0, 1366, 768, true)})
	assertGeometry(t, x, y, w, h, 0, 0, 1366, 720)
}

func TestFitWindowHandlesLeftMonitor(t *testing.T) {
	// 副屏在主屏左侧时坐标为负，负坐标是合法位置，不该被"修正"回主屏。
	left := displayArea{monitor: rectValue{left: -1366, top: 0, right: 0, bottom: 768}, work: rectValue{left: -1366, top: 0, right: 0, bottom: 728}}
	x, y, w, h := fitWindowToDisplays(-1500, 100, 1120, 760, []displayArea{testDisplay(0, 0, 1920, 1080, true), left})
	assertGeometry(t, x, y, w, h, -1366, 0, 1120, 728)
}

func TestFitWindowPicksMonitorWithLargestOverlap(t *testing.T) {
	// 窗口横跨两块屏时落在占面积更大的那一侧。
	displays := []displayArea{testDisplay(0, 0, 1920, 1080, true), testDisplay(1920, 0, 3840, 1080, false)}
	x, y, w, h := fitWindowToDisplays(1800, 120, 400, 300, displays)
	assertGeometry(t, x, y, w, h, 1920, 120, 400, 300)
}

func TestFitWindowHandlesTopTaskbar(t *testing.T) {
	top := displayArea{monitor: rectValue{right: 1920, bottom: 1080}, work: rectValue{top: 48, right: 1920, bottom: 1080}, primary: true}
	x, y, w, h := fitWindowToDisplays(100, 0, 1120, 760, []displayArea{top})
	assertGeometry(t, x, y, w, h, 100, 48, 1120, 760)
}

func TestFitWindowWithoutDisplaysIsNoop(t *testing.T) {
	x, y, w, h := fitWindowToDisplays(5, 6, 7, 8, nil)
	assertGeometry(t, x, y, w, h, 5, 6, 7, 8)
}
