//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

// user32 与 shell32/gdi32 一起在 icon_windows.go 里声明，这里复用同一个句柄。
var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterHotKey      = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey    = user32.NewProc("UnregisterHotKey")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procPeekMessageW        = user32.NewProc("PeekMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsIconic            = user32.NewProc("IsIconic")
)

const (
	wmHotkey      = 0x0312
	wmHotkeyApply = 0x0400 + 17
	wmHotkeyStop  = 0x0400 + 18
	// hotkeyID 是全局热键的编号。快捷方式自己的热键用它们在库里的 id，所以全局的挑一个够不到的大号。
	hotkeyID             = 0xBFFF
	hotkeyHideID         = hotkeyID - 1
	hotkeySearchID       = hotkeyID - 2
	pmNoRemove           = 0
	swShow               = 5
	swRestore            = 9
	wailsWindowClassName = "wailsWindow"
	// hotkeyQueueSize 是排队等待执行的切换请求的上限；一次切换只占一个位置，瞬间排到几十个是不可能的。
	hotkeyQueueSize = 64
)

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ X, Y int32 }
}

// hotkeyService 在一条独立的、锁定 OS 线程的 goroutine 上注册全局热键。
// RegisterHotKey 传 NULL 窗口时，WM_HOTKEY 会投递到注册它的线程队列，
// 因此这里自己跑 GetMessage 循环，不去碰 Wails 的窗口过程。
//
// 它管两样东西：呼出 GGDesk 的全局热键，和每个快捷方式自己的启动热键。
type hotkeyService struct {
	mu       sync.Mutex
	started  bool
	ready    chan struct{}
	threadID uint32
	ctx      context.Context

	// 注册现状。只在热键线程上改，别的线程经 current() / registeredShortcuts() 加锁读。
	panel    [3]string        // 显示 / 隐藏、单独隐藏、显示并搜索
	bindings map[int64]string // 当前注册着的快捷方式热键：快捷方式 id → 组合键

	// paused 为真时什么都没注册：录制组合键期间先把自己的热键全放掉，否则按下已被自己占用的组合键会直接触发，
	// 录不进输入框。desired 是期间记下的目标状态，恢复时照它装回去。
	paused  bool
	desired hotkeyState

	// requests 是排队等待执行的切换请求；wmHotkeyApply 只是提醒热键线程来取。
	requests chan hotkeyRequest

	// onTrigger 是全局热键按下时的动作，默认 toggleWindow；onLaunch 是某条快捷方式的热键按下时启动它。
	// 测试里都可以换成计数器。
	onTrigger func()
	onHide    func()
	onSearch  func()
	onLaunch  func(id int64)

	// summonPosition 读「唤出位置」设置（remember / cursor / center）；为空时按记住位置。
	summonPosition func() string
}

// hotkeyRequest 是排队交给热键线程的一件事：改注册状态（state），或者暂停 / 恢复（pause）。
type hotkeyRequest struct {
	state hotkeyState
	pause pauseRequest
	reply chan hotkeyFailures
}

type pauseRequest int

const (
	pauseNone pauseRequest = iota
	pauseHold
	pauseRelease
)

func (s *hotkeyService) start(ctx context.Context, initial string) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	ready := make(chan struct{})
	s.started = true
	s.ready = ready
	s.ctx = ctx
	s.panel, s.bindings = [3]string{}, map[int64]string{}
	s.paused, s.desired = false, hotkeyState{}
	s.requests = make(chan hotkeyRequest, hotkeyQueueSize)
	s.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid, _, _ := procGetCurrentThreadID.Call()
		// 先建好消息队列再放行：线程的消息队列要到第一次调用 user32 才会创建，
		// 而 apply / stop 都靠 PostThreadMessage 投递，队列没建好时投递会悄悄失败、对方干等超时。
		var bootstrap msgStruct
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&bootstrap)), 0, 0, 0, pmNoRemove)
		s.mu.Lock()
		s.threadID = uint32(tid)
		s.mu.Unlock()
		close(ready)

		if failures := s.applyState(hotkeyState{Global: strings.TrimSpace(initial)}); failures.Global != nil {
			fmt.Println("hotkey:", failures.Global)
		}

		handler := s.toggleWindow
		if s.onTrigger != nil {
			handler = s.onTrigger
		}
		var msg msgStruct
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				s.releaseAll()
				return
			}
			switch msg.message {
			case wmHotkey:
				switch msg.wParam {
				case hotkeyID:
					go handler()
				case hotkeyHideID:
					if s.onHide != nil {
						s.onHide()
					} else if ctx != nil {
						wailsruntime.WindowHide(ctx)
					}
				case hotkeySearchID:
					if s.onSearch != nil {
						s.onSearch()
					} else if ctx != nil {
						go s.summon("search")
					}
				default:
					s.launch(int64(msg.wParam))
				}
			case wmHotkeyApply:
				select {
				case request := <-s.requests:
					request.reply <- s.runRequest(request)
				default:
				}
			case wmHotkeyStop:
				s.releaseAll()
				// 让排着队的调用方立刻拿到答复，别干等到超时。
				for {
					select {
					case pending := <-s.requests:
						pending.reply <- hotkeyFailures{Err: errors.New("热键服务已停止")}
					default:
						s.mu.Lock()
						s.started = false
						s.threadID = 0
						s.mu.Unlock()
						return
					}
				}
			}
		}
	}()
}

// registerHotkey 在调用线程上注册一个热键；combo 为空表示什么都不注册。
func registerHotkey(id int, combo string) error {
	if combo == "" {
		return nil
	}
	mods, vk, err := parseHotkey(combo)
	if err != nil {
		return err
	}
	if ret, _, _ := procRegisterHotKey.Call(0, uintptr(id), uintptr(mods), uintptr(vk)); ret == 0 {
		return fmt.Errorf("热键 %s 注册失败，可能已被其他程序占用", combo)
	}
	return nil
}

// runRequest 在热键线程上执行一件排队的事。
func (s *hotkeyService) runRequest(request hotkeyRequest) hotkeyFailures {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch request.pause {
	case pauseHold:
		s.paused = true
		s.unregisterAllLocked()
		return hotkeyFailures{}
	case pauseRelease:
		s.paused = false
		return s.installLocked(s.desired)
	}
	return s.applyStateLocked(request.state)
}

// applyState 在热键线程上执行：把注册状态改成 next。逐项处理，一项失败不影响其它项，
// 失败的项保持原样（新热键注册不上就把旧的装回去，改错一次不至于让热键彻底失效）。
// next.Shortcuts 为 nil 表示快捷方式的热键不动。
func (s *hotkeyService) applyState(next hotkeyState) hotkeyFailures {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.applyStateLocked(next)
}

func (s *hotkeyService) applyStateLocked(next hotkeyState) hotkeyFailures {
	if !s.paused {
		return s.installLocked(next)
	}
	// 暂停期间不注册，只记下 next，恢复时照记下的装回。新出现的组合键照样到系统里试一遍（见 probeLocked），
	// 试不通的项不记：记了恢复时会悄悄失败，而设置里已经写着它。
	previous := s.desired
	merged := next
	merged.Shortcuts = cloneHotkeyBindings(previous.Shortcuts)
	if next.Shortcuts != nil {
		merged.Shortcuts = cloneHotkeyBindings(next.Shortcuts)
	}
	s.desired = merged
	failures := s.probeLocked(previous, merged)
	if failures.Global != nil {
		s.desired.Global, s.desired.Hide, s.desired.Search = previous.Global, previous.Hide, previous.Search
	}
	for id := range failures.Shortcuts {
		if combo := previous.Shortcuts[id]; combo != "" {
			s.desired.Shortcuts[id] = combo
		} else {
			delete(s.desired.Shortcuts, id)
		}
	}
	return failures
}

// probeLocked 暂停期间验证 next 里新出现的组合键现在注册不注册得上：注册上了马上注销。
// 这样被别的程序占着的组合键在保存当时就报错，不用等到恢复。调用方已持有锁。
func (s *hotkeyService) probeLocked(previous, next hotkeyState) hotkeyFailures {
	failures := hotkeyFailures{}
	for i, combo := range next.panel() {
		if combo == "" || combo == previous.panel()[i] {
			continue
		}
		if err := registerHotkey(hotkeyID-i, combo); err != nil {
			failures.Global = err
			break
		}
		procUnregisterHotKey.Call(0, uintptr(hotkeyID-i))
	}
	for id, combo := range next.Shortcuts {
		if combo = strings.TrimSpace(combo); combo == "" || combo == strings.TrimSpace(previous.Shortcuts[id]) {
			continue
		}
		if err := registerHotkey(int(id), combo); err != nil {
			failures.failShortcut(id, err)
		} else {
			procUnregisterHotKey.Call(0, uintptr(id))
		}
	}
	return failures
}

// cloneHotkeyBindings 复制一份「快捷方式 id → 组合键」，nil 进 nil 出。
func cloneHotkeyBindings(bindings map[int64]string) map[int64]string {
	if bindings == nil {
		return nil
	}
	copied := make(map[int64]string, len(bindings))
	for id, combo := range bindings {
		copied[id] = combo
	}
	return copied
}

func (s *hotkeyService) installLocked(next hotkeyState) hotkeyFailures {
	failures := hotkeyFailures{}
	if s.bindings == nil {
		s.bindings = map[int64]string{}
	}
	if next.Shortcuts == nil {
		next.Shortcuts = s.bindings
	}
	// 记下这次想要的状态，暂停后恢复时照它装回；没装上的项随后改成实际留着的那个值。
	s.desired = next
	s.desired.Shortcuts = cloneHotkeyBindings(next.Shortcuts)
	for i, combo := range next.panel() {
		previous := s.panel[i]
		if combo == previous {
			continue
		}
		id := hotkeyID - i
		procUnregisterHotKey.Call(0, uintptr(id))
		if err := registerHotkey(id, combo); err != nil {
			failures.Global = errors.Join(failures.Global, err)
			combo = previous
			if registerHotkey(id, previous) != nil {
				combo = ""
			}
		}
		s.panel[i] = combo
	}
	s.desired.Global, s.desired.Hide, s.desired.Search = s.panel[0], s.panel[1], s.panel[2]

	// 先处理「改了」和「没了」的，再处理新加的。
	for id, previous := range s.bindings {
		wanted := strings.TrimSpace(next.Shortcuts[id])
		if wanted == previous {
			continue
		}
		procUnregisterHotKey.Call(0, uintptr(id))
		delete(s.bindings, id)
		if err := registerHotkey(int(id), wanted); err != nil {
			failures.failShortcut(id, err)
			if previous != "" {
				_ = registerHotkey(int(id), previous)
				s.bindings[id] = previous
				s.desired.Shortcuts[id] = previous
			} else {
				delete(s.desired.Shortcuts, id)
			}
			continue
		}
		if wanted != "" {
			s.bindings[id] = wanted
		}
	}
	for id, wanted := range next.Shortcuts {
		if wanted = strings.TrimSpace(wanted); wanted == "" {
			continue
		}
		if _, exists := s.bindings[id]; exists {
			continue
		}
		if err := registerHotkey(int(id), wanted); err != nil {
			failures.failShortcut(id, err)
			continue
		}
		s.bindings[id] = wanted
	}
	return failures
}

// launch 快捷方式的热键到了：只认自己注册着的编号（库里已经移除的条目可能还留着编号在系统里）。
func (s *hotkeyService) launch(id int64) {
	if s.onLaunch == nil {
		return
	}
	s.mu.Lock()
	_, registered := s.bindings[id]
	s.mu.Unlock()
	if registered {
		s.onLaunch(id)
	}
}

// releaseAll 注销全部热键并清空注册现状。
func (s *hotkeyService) releaseAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unregisterAllLocked()
}

// unregisterAllLocked 注销全部热键并清空注册现状。调用方已持有锁。
func (s *hotkeyService) unregisterAllLocked() {
	for i := range s.panel {
		procUnregisterHotKey.Call(0, uintptr(hotkeyID-i))
	}
	for id := range s.bindings {
		procUnregisterHotKey.Call(0, uintptr(id))
	}
	s.panel, s.bindings = [3]string{}, map[int64]string{}
}

// apply 请求热键线程把注册状态切换成 state，等它执行完再返回哪几项没成。
func (s *hotkeyService) apply(state hotkeyState) (hotkeyFailures, error) {
	return s.enqueue(hotkeyRequest{state: state})
}

// pause 暂停（paused）或恢复自己的全部热键，等热键线程做完再返回。恢复时装回去的是暂停期间记下的最新状态。
func (s *hotkeyService) pause(paused bool) (hotkeyFailures, error) {
	kind := pauseRelease
	if paused {
		kind = pauseHold
	}
	return s.enqueue(hotkeyRequest{pause: kind})
}

func (s *hotkeyService) enqueue(request hotkeyRequest) (hotkeyFailures, error) {
	s.mu.Lock()
	started, ready := s.started, s.ready
	s.mu.Unlock()
	if !started {
		return hotkeyFailures{}, errHotkeyNotRunning
	}
	if ready != nil {
		select {
		case <-ready:
		case <-time.After(1 * time.Second):
			return hotkeyFailures{}, errors.New("热键服务初始化超时，请重试")
		}
	}
	s.mu.Lock()
	tid := s.threadID
	s.mu.Unlock()
	if tid == 0 {
		return hotkeyFailures{}, errHotkeyNotRunning
	}

	request.reply = make(chan hotkeyFailures, 1)
	select {
	case s.requests <- request:
	default:
		return hotkeyFailures{}, errors.New("热键服务繁忙，请稍候再试")
	}
	if ret, _, _ := procPostThreadMessageW.Call(uintptr(tid), wmHotkeyApply, 0, 0); ret == 0 {
		// 线程已经不在了：把排队里的请求（包括自己这条）都答复掉，别让它们干等到超时。
		for drained := false; !drained; {
			select {
			case pending := <-s.requests:
				pending.reply <- hotkeyFailures{Err: errHotkeyNotRunning}
			default:
				drained = true
			}
		}
	}
	select {
	case failures := <-request.reply:
		if failures.Err != nil {
			return failures, failures.Err
		}
		return failures, nil
	case <-time.After(3 * time.Second):
		// 超时了这条请求仍可能被执行。调用方按失败处理；之后的一次完整同步会把注册状态拉回数据库里的样子。
		return hotkeyFailures{}, errors.New("热键服务没有响应，请重试")
	}
}

// set 只改全局热键，快捷方式自己的热键原样留着；传空串等于停用。
func (s *hotkeyService) set(combo string) error {
	failures, err := s.apply(hotkeyState{Global: combo})
	if err != nil {
		return err
	}
	return failures.Global
}

func (s *hotkeyService) isStarted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

func (s *hotkeyService) stop() {
	s.mu.Lock()
	tid := s.threadID
	started := s.started
	s.mu.Unlock()
	if started && tid != 0 {
		procPostThreadMessageW.Call(uintptr(tid), wmHotkeyStop, 0, 0)
	}
}

// current 返回当前注册着的全局热键；空串表示没有注册（停用，或者还没注册上）。
func (s *hotkeyService) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.panel[0]
}

// registeredShortcuts 返回当前注册着的快捷方式热键的副本。
func (s *hotkeyService) registeredShortcuts() map[int64]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make(map[int64]string, len(s.bindings))
	for id, combo := range s.bindings {
		copied[id] = combo
	}
	return copied
}

// findGGDeskWindow 按 Wails 窗口类名 + 标题精确查找主窗口，
// 避免误中标题恰好为 "GGDesk" 的资源管理器文件夹或浏览器标签页。
func findGGDeskWindow() uintptr {
	classPtr, err := syscall.UTF16PtrFromString(wailsWindowClassName)
	if err != nil {
		return 0
	}
	titlePtr, err := syscall.UTF16PtrFromString("GGDesk")
	if err != nil {
		return 0
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(titlePtr)))
	return hwnd
}

// toggleWindow 全局热键触发：已经在前台就隐藏（再按唤回），否则叫到前台。
// 这是启动器类工具的惯例——一个热键同时承担呼出与收起。
func (s *hotkeyService) toggleWindow() {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if ctx == nil {
		return
	}
	if hwnd := findGGDeskWindow(); hwnd != 0 {
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
			if fg, _, _ := procGetForegroundWindow.Call(); fg == hwnd {
				wailsruntime.WindowHide(ctx)
				return
			}
		}
	}
	s.summon("panel")
}

func (s *hotkeyService) summon(action string) {
	position := ""
	if s.summonPosition != nil {
		position = s.summonPosition()
	}
	showMainWindowFor(s.ctx, position, action)
}

// showMainWindow 把主窗口叫到前台，不管它现在是隐藏着、最小化着还是被别的窗口压着。
// 最小化着的恢复（最大化过的窗口恢复后仍是最大化），其余的只显示，不做「还原」——
// 无条件 SW_RESTORE 会把最大化的窗口打回普通大小。
// position 是「唤出位置」（见 popupWindowPosition）；空串或 remember 时窗口留在原来的位置。
func showMainWindow(ctx context.Context, position string) {
	showMainWindowFor(ctx, position, "")
}

func showMainWindowFor(ctx context.Context, position, action string) {
	if ctx == nil {
		return
	}
	if hwnd := findGGDeskWindow(); hwnd != 0 {
		if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
			procShowWindow.Call(hwnd, swRestore)
		} else {
			procShowWindow.Call(hwnd, swShow)
		}
		procSetForegroundWindow.Call(hwnd)
		positionSummonedWindow(hwnd, normalizePopupPosition(position))
	} else {
		// 找不到主窗口（还没建好）：退回 Wails 自己的显示路径。
		wailsruntime.WindowShow(ctx)
		wailsruntime.WindowUnminimise(ctx)
	}
	// WebView2 还没拿到过键盘焦点时补一次，否则唤出后打字没反应。
	ensureWebViewFocus()
	wailsruntime.EventsEmit(ctx, "window:shown", action)
}
