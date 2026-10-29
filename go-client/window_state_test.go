package main

import "testing"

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

func TestClampToVirtualScreenPullsWindowBackInside(t *testing.T) {
	// Python 版留下的 950x700+1512+602，在 1920x1080 上底部超出 220px。
	w, h, x, y := clampToVirtualScreen(950, 700, 1512, 602, 0, 0, 1920, 1080)
	if w != 950 || h != 700 {
		t.Fatalf("size should be untouched, got %dx%d", w, h)
	}
	if x != 970 || y != 380 {
		t.Fatalf("position = %+d%+d, want +970+380", x, y)
	}
}

func TestClampToVirtualScreenKeepsSecondMonitorPosition(t *testing.T) {
	// 双屏并排：副屏从 x=1920 开始，窗口不该被拉回主屏。
	w, h, x, y := clampToVirtualScreen(1120, 760, 2000, 120, 0, 0, 3840, 1080)
	if w != 1120 || h != 760 || x != 2000 || y != 120 {
		t.Fatalf("got %dx%d%+d%+d, want 1120x760+2000+120", w, h, x, y)
	}
}

func TestClampToVirtualScreenShrinksOversizedWindow(t *testing.T) {
	w, h, x, y := clampToVirtualScreen(2000, 1400, -50, -50, 0, 0, 1366, 768)
	if w != 1366 || h != 768 || x != 0 || y != 0 {
		t.Fatalf("got %dx%d%+d%+d, want 1366x768+0+0", w, h, x, y)
	}
}

func TestClampToVirtualScreenHandlesLeftMonitor(t *testing.T) {
	// 副屏在主屏左侧时虚拟桌面原点为负，负坐标是合法的。
	w, h, x, y := clampToVirtualScreen(1120, 760, -1500, 100, -1920, 0, 3840, 1080)
	if w != 1120 || h != 760 || x != -1500 || y != 100 {
		t.Fatalf("got %dx%d%+d%+d, want 1120x760-1500+100", w, h, x, y)
	}
}
