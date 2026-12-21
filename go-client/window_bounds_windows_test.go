//go:build windows

package main

import "testing"

// 显示器枚举必须拿得到恰好一块主屏，且工作区不大于整块屏幕。
func TestDisplayAreasIncludeExactlyOnePrimary(t *testing.T) {
	areas, known := displayAreas()
	if !known || len(areas) == 0 {
		t.Fatalf("displayAreas() = %v, %v; 至少应有一台显示器", areas, known)
	}
	primary := 0
	for _, area := range areas {
		if area.primary {
			primary++
		}
		if area.work.width() <= 0 || area.work.height() <= 0 {
			t.Fatalf("工作区尺寸异常：%+v", area.work)
		}
		if area.work.width() > area.monitor.width() || area.work.height() > area.monitor.height() {
			t.Fatalf("工作区不应大于屏幕：work=%+v monitor=%+v", area.work, area.monitor)
		}
	}
	if primary != 1 {
		t.Fatalf("主屏数量 = %d, want 1", primary)
	}
}

func TestWindowHelpersTolerateMissingWindow(t *testing.T) {
	if _, ok := currentWorkArea(0); ok {
		t.Fatal("没有窗口句柄时不应返回工作区")
	}
	if scale := windowDPIScale(0); scale != 1 {
		t.Fatalf("没有窗口句柄时缩放应为 1，得到 %v", scale)
	}
}
