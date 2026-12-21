//go:build windows

package main

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestParseHotkeyAcceptsCommonCombos(t *testing.T) {
	cases := []struct {
		value string
		mods  uint32
		vk    uint32
	}{
		{"Ctrl+Alt+G", hotkeyModControl | hotkeyModAlt | hotkeyNoRepeat, 'G'},
		{"ctrl+shift+f1", hotkeyModControl | hotkeyModShift | hotkeyNoRepeat, 0x70},
		{"Alt+Space", hotkeyModAlt | hotkeyNoRepeat, 0x20},
		{"Win+Ctrl+9", hotkeyModWin | hotkeyModControl | hotkeyNoRepeat, '9'},
		{"  ctrl + alt + k  ", hotkeyModControl | hotkeyModAlt | hotkeyNoRepeat, 'K'},
	}
	for _, tc := range cases {
		mods, vk, err := parseHotkey(tc.value)
		if err != nil {
			t.Fatalf("parseHotkey(%q) returned %v", tc.value, err)
		}
		if mods != tc.mods || vk != tc.vk {
			t.Fatalf("parseHotkey(%q) = mods %#x vk %#x, want mods %#x vk %#x", tc.value, mods, vk, tc.mods, tc.vk)
		}
	}
}

func TestParseHotkeyRejectsIncompleteCombos(t *testing.T) {
	for _, value := range []string{"", "G", "Ctrl+Alt", "Ctrl+", "Ctrl+Alt+NotAKey", "Ctrl+Alt+F99"} {
		if _, _, err := parseHotkey(value); err == nil {
			t.Fatalf("parseHotkey(%q) should fail", value)
		}
	}
}

// hotkeyCandidates 是不太会被别的程序占着的组合键，测试按顺序挑现在能注册上的。
var hotkeyCandidates = []string{
	"Ctrl+Alt+Shift+F9", "Ctrl+Alt+Shift+F10", "Ctrl+Alt+Shift+F11", "Ctrl+Alt+Shift+F12",
	"Ctrl+Shift+Win+F9", "Ctrl+Shift+Win+F10", "Ctrl+Alt+Win+F9", "Ctrl+Alt+Win+F10",
	"Ctrl+Shift+F13", "Ctrl+Shift+F14", "Ctrl+Alt+F15", "Ctrl+Alt+F16",
}

// startHotkeyService 起一个真实的系统热键线程，测试结束自动停掉。
func startHotkeyService(t *testing.T, onLaunch func(id int64)) *hotkeyService {
	t.Helper()
	service := &hotkeyService{onTrigger: func() {}, onLaunch: onLaunch}
	// ctx 传 nil：回调已被替换，不会走到 Wails 的窗口操作。
	service.start(nil, "")
	t.Cleanup(service.stop)
	return service
}

// claimHotkeyCombos 让 service 真去注册，挑 count 个现在没被占的组合键，分别挂在 ids 上（用完随服务一起注销）。
// 候选都被别的程序占了就跳过测试，不算失败。
func claimHotkeyCombos(t *testing.T, service *hotkeyService, ids ...int64) []string {
	t.Helper()
	claimed := []string{}
	for _, combo := range hotkeyCandidates {
		if len(claimed) == len(ids) {
			return claimed
		}
		failures, err := service.apply(hotkeyState{Shortcuts: map[int64]string{ids[len(claimed)]: combo}})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		if !failures.failed() {
			claimed = append(claimed, combo)
		}
	}
	t.Skipf("候选组合键都被占用了，跳过（已拿到 %d/%d）", len(claimed), len(ids))
	return nil
}

// TestRegisterHotkeySmoke 真正走一遍 RegisterHotKey，确认解析出来的
// 修饰符/键码能被系统接受。组合键被别的程序占用时跳过，不当成失败。
func TestRegisterHotkeySmoke(t *testing.T) {
	service := startHotkeyService(t, nil)
	claimHotkeyCombos(t, service, 1)
}

// TestHotkeyLoopDeliversTrigger 验证独立线程上的 GetMessage 循环能收到
// WM_HOTKEY 并触发回调——这是全局热键真正生效的那一段。
func TestHotkeyLoopDeliversTrigger(t *testing.T) {
	triggered := make(chan struct{}, 1)
	service := &hotkeyService{onTrigger: func() {
		select {
		case triggered <- struct{}{}:
		default:
		}
	}}
	// ctx 传 nil：回调已被替换，不会走到 Wails 的窗口操作。
	service.start(nil, "Ctrl+Alt+Shift+F12")
	t.Cleanup(service.stop)

	deadline := time.Now().Add(2 * time.Second)
	for {
		service.mu.Lock()
		tid := service.threadID
		service.mu.Unlock()
		if tid != 0 {
			procPostThreadMessageW.Call(uintptr(tid), wmHotkey, hotkeyID, 0)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("热键线程没有启动")
		}
		time.Sleep(10 * time.Millisecond)
	}

	select {
	case <-triggered:
	case <-time.After(2 * time.Second):
		t.Fatal("消息循环没有收到 WM_HOTKEY")
	}
}

// TestHotkeyLoopLaunchesShortcutHotkey 快捷方式自己的热键：注册上的编号会把启动请求交给 onLaunch，
// 没注册的编号（已经移除的条目）按了也不该有反应。
func TestHotkeyLoopLaunchesShortcutHotkey(t *testing.T) {
	var launched atomic.Int64
	service := startHotkeyService(t, func(id int64) { launched.Store(id) })
	claimHotkeyCombos(t, service, 21)

	service.mu.Lock()
	tid := service.threadID
	service.mu.Unlock()
	procPostThreadMessageW.Call(uintptr(tid), wmHotkey, 21, 0)
	procPostThreadMessageW.Call(uintptr(tid), wmHotkey, 22, 0)

	deadline := time.Now().Add(2 * time.Second)
	for launched.Load() != 21 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// 给 22 那一条留出被（错误地）处理的时间。
	time.Sleep(100 * time.Millisecond)
	if got := launched.Load(); got != 21 {
		t.Fatalf("launched = %d, want exactly 21", got)
	}
}

// TestHotkeySetAndStopLifecycle 验证运行期改全局热键与停止服务的完整链路：
// 改错组合键后旧热键仍然有效，stop 之后服务不再接单。
func TestHotkeySetAndStopLifecycle(t *testing.T) {
	service := startHotkeyService(t, nil)
	// 先确认候选里有一个现在能注册，再把它还回去：同一个线程上同一组合键不能同时挂两次。
	combo := claimHotkeyCombos(t, service, 0)[0]
	if failures, _ := service.apply(hotkeyState{Shortcuts: map[int64]string{}}); failures.failed() {
		t.Fatalf("releasing = %+v", failures)
	}

	if err := service.set(combo); err != nil {
		t.Fatalf("set(%q): %v", combo, err)
	}
	if got := service.current(); got != combo {
		t.Fatalf("current = %q, want %q", got, combo)
	}
	if err := service.set("Ctrl+Alt+NotAKey"); err == nil {
		t.Fatal("invalid combo should be rejected")
	}
	// 注册失败时旧热键必须还在。
	if got := service.current(); got != combo {
		t.Fatalf("current after failed change = %q, want %q", got, combo)
	}

	service.stop()
	deadline := time.Now().Add(2 * time.Second)
	for service.isStarted() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if service.isStarted() {
		t.Fatal("hotkey service should stop after stop()")
	}
	if _, err := service.apply(hotkeyState{Global: combo}); err == nil {
		t.Fatal("apply after stop must report that nothing happened")
	}
}

// TestHotkeyApplySwitchesGlobalAndShortcuts 一次切换可以同时动全局热键和各条快捷方式的热键；
// Shortcuts 留空表示「快捷方式的热键不动」；把一个组合键从一条挪到另一条要在同一次切换里完成。
func TestHotkeyApplySwitchesGlobalAndShortcuts(t *testing.T) {
	service := startHotkeyService(t, nil)
	first, second, global := "", "", ""
	if claimed := claimHotkeyCombos(t, service, 1, 2, 3); len(claimed) == 3 {
		first, second, global = claimed[0], claimed[1], claimed[2]
	}
	// 先把第三个组合键腾出来：同一个线程上同一组合键不能同时挂两次，全局热键和快捷方式的热键从不共用组合键
	//（保存前有冲突检查），这里只是让出 global。
	if failures, _ := service.apply(hotkeyState{Shortcuts: map[int64]string{1: first, 2: second}}); failures.failed() {
		t.Fatalf("releasing = %+v", failures)
	}

	if failures, err := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{1: first, 2: second}}); err != nil || failures.failed() {
		t.Fatalf("apply = %+v, %v", failures, err)
	}
	if got := service.current(); got != global {
		t.Fatalf("current = %q, want %q", got, global)
	}
	// 停用全局热键：只注销它，快捷方式的热键原样留着。
	if failures, _ := service.apply(hotkeyState{Global: "", Shortcuts: map[int64]string{1: first, 2: second}}); failures.failed() {
		t.Fatalf("disabling = %+v", failures)
	}
	if service.current() != "" || len(service.registeredShortcuts()) != 2 {
		t.Fatalf("after disabling: global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}
	// Shortcuts 为 nil：不动。
	if failures, _ := service.apply(hotkeyState{Global: global}); failures.failed() {
		t.Fatalf("re-enabling = %+v", failures)
	}
	if len(service.registeredShortcuts()) != 2 || service.current() != global {
		t.Fatalf("nil Shortcuts must keep the bindings: %v / %q", service.registeredShortcuts(), service.current())
	}
	// 把 first 从 1 挪到 3：先注销 1，再给 3 注册，同一个组合键在一次切换里完成交接。
	if failures, _ := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{3: first, 2: second}}); failures.failed() {
		t.Fatalf("moving a combo = %+v", failures)
	}
	if got := service.registeredShortcuts(); len(got) != 2 || got[3] != first || got[2] != second {
		t.Fatalf("bindings = %v", got)
	}
	// 清空快捷方式的热键。
	if failures, _ := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{}}); failures.failed() || len(service.registeredShortcuts()) != 0 {
		t.Fatalf("clearing = %+v, %v", failures, service.registeredShortcuts())
	}
}

// TestHotkeyApplyKeepsOldBindingWhenTheNewOneIsTaken 新组合键被别的程序占着时这一项切换失败、旧的原样保留，
// 其它项不受影响；等对方放手之后再切就成了。
func TestHotkeyApplyKeepsOldBindingWhenTheNewOneIsTaken(t *testing.T) {
	occupant := startHotkeyService(t, nil)
	// 三个能注册的组合键：taken 留给 occupant 一直占着，另外两个还回去给被测的服务用。
	taken, freeGlobal, freeBinding := "", "", ""
	if claimed := claimHotkeyCombos(t, occupant, 90, 91, 92); len(claimed) == 3 {
		taken, freeGlobal, freeBinding = claimed[0], claimed[1], claimed[2]
	}
	if failures, _ := occupant.apply(hotkeyState{Shortcuts: map[int64]string{90: taken}}); failures.failed() {
		t.Fatalf("releasing = %+v", failures)
	}

	service := startHotkeyService(t, nil)
	if failures, err := service.apply(hotkeyState{Global: freeGlobal, Shortcuts: map[int64]string{1: freeBinding}}); err != nil || failures.failed() {
		t.Fatalf("apply = %+v, %v", failures, err)
	}
	failures, err := service.apply(hotkeyState{Global: taken, Shortcuts: map[int64]string{1: taken}})
	if err != nil {
		t.Fatal(err)
	}
	if failures.Global == nil || failures.Shortcuts[1] == nil {
		t.Fatalf("both the global hotkey and the binding should fail: %+v", failures)
	}
	if service.current() != freeGlobal || service.registeredShortcuts()[1] != freeBinding {
		t.Fatalf("the previous registrations must survive: global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}

	occupant.stop()
	deadline := time.Now().Add(2 * time.Second)
	for occupant.isStarted() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// 对方放手之后 taken 能用了：全局换成它，那条快捷方式换成刚腾出来的 freeGlobal。
	if failures, err := service.apply(hotkeyState{Global: taken, Shortcuts: map[int64]string{1: freeGlobal}}); err != nil || failures.failed() {
		t.Fatalf("after the other program let go: %+v, %v", failures, err)
	}
	if service.current() != taken || service.registeredShortcuts()[1] != freeGlobal {
		t.Fatalf("global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}
}

// TestHotkeyPauseReleasesCombosAndResumeTakesThemBack 录制组合键期间暂停：组合键真的从系统里放掉
// （另一个热键线程这时能注册上同一批），暂停期间改的热键不注册、只记下，恢复后原样装回。
func TestHotkeyPauseReleasesCombosAndResumeTakesThemBack(t *testing.T) {
	service := startHotkeyService(t, nil)
	combos := claimHotkeyCombos(t, service, 7, 8, 9)
	if len(combos) != 3 {
		t.Skipf("候选组合键都被占用了，跳过（已拿到 %d/3）", len(combos))
	}
	global, binding, changed := combos[0], combos[1], combos[2]
	if failures, err := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{8: binding}}); err != nil || failures.failed() {
		t.Fatalf("setup: %+v, %v", failures, err)
	}

	if _, err := service.pause(true); err != nil {
		t.Fatal(err)
	}
	if service.current() != "" || len(service.registeredShortcuts()) != 0 {
		t.Fatalf("a paused service must hold nothing: global = %q, shortcuts = %v", service.current(), service.registeredShortcuts())
	}
	// 暂停期间改第 8 条的热键：不注册，也不报错（状态要给全：Global 留空等于停用全局热键）。
	if failures, err := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{8: changed}}); err != nil || failures.failed() {
		t.Fatalf("changing a binding while paused: %+v, %v", failures, err)
	}
	if len(service.registeredShortcuts()) != 0 {
		t.Fatalf("nothing may be registered while paused: %v", service.registeredShortcuts())
	}

	// 另一个线程这时能把同一批组合键注册上，说明系统里确实已经放掉。
	other := startHotkeyService(t, nil)
	if failures, err := other.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{8: binding, 9: changed}}); err != nil || failures.failed() {
		t.Fatalf("another service must be able to take the released combos while paused: %+v, %v", failures, err)
	}
	// 暂停期间想把一条的热键设成别的程序（这里就是另一个线程）占着的组合键：当场报错，不会到恢复时才悄悄失败。
	if failures, err := service.apply(hotkeyState{Global: global, Shortcuts: map[int64]string{8: binding}}); err != nil || failures.Shortcuts[8] == nil {
		t.Fatalf("a combo taken by another program must be refused while paused too: %+v, %v", failures, err)
	}
	// Global 留空等于停用：这一步把另一个线程占着的组合键全放掉。
	if failures, err := other.apply(hotkeyState{Shortcuts: map[int64]string{}}); err != nil || failures.failed() {
		t.Fatalf("the other service letting go: %+v, %v", failures, err)
	}
	if other.current() != "" || len(other.registeredShortcuts()) != 0 {
		t.Fatalf("the other service should hold nothing here: %q %v", other.current(), other.registeredShortcuts())
	}

	if _, err := service.pause(false); err != nil {
		t.Fatal(err)
	}
	if service.current() != global {
		t.Fatalf("after resuming global = %q, want %q", service.current(), global)
	}
	// 第 8 条：被拒绝的那次设置不生效，恢复的是拒绝之前记下的 changed。
	if got := service.registeredShortcuts(); len(got) != 1 || got[8] != changed {
		t.Fatalf("after resuming shortcuts = %v, want {8: %s}", got, changed)
	}
}
