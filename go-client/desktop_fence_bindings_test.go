package main

import (
	"errors"
	"strings"
	"testing"
)

// 「查看桌面」：收起自己的窗口；别的窗口还开着时才按「显示桌面」——桌面已经光秃秃的时候再按一次，
// 会把刚收起的窗口全放回来。列窗口和显示桌面都换成记录器，测试里不碰真的桌面。
func TestPeekDesktopShowsTheDesktopOnlyWhenOtherWindowsAreOpen(t *testing.T) {
	originalList, originalReveal := listOpenWindows, revealDesktop
	t.Cleanup(func() { listOpenWindows, revealDesktop = originalList, originalReveal })
	revealed := 0
	revealDesktop = func() error { revealed += 1; return nil }
	app := &App{}

	listOpenWindows = func() []OpenWindow { return nil }
	if err := app.PeekDesktop(); err != nil || revealed != 0 {
		t.Fatalf("没有别的窗口时不该按「显示桌面」：%v（按了 %d 次）", err, revealed)
	}
	listOpenWindows = func() []OpenWindow { return []OpenWindow{{Title: "文档", Hwnd: 1}, {Title: "浏览器", Hwnd: 2}} }
	if err := app.PeekDesktop(); err != nil || revealed != 1 {
		t.Fatalf("有别的窗口时应当按一次「显示桌面」：%v（按了 %d 次）", err, revealed)
	}
	revealDesktop = func() error { return errors.New("资源管理器没有回应") }
	if err := app.PeekDesktop(); err == nil || !strings.Contains(err.Error(), "没有显示出桌面") || !strings.Contains(err.Error(), "资源管理器没有回应") {
		t.Fatalf("按「显示桌面」失败时应当报出来，得到 %v", err)
	}
}
