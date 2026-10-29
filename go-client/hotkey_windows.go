//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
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
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
)

const (
	hotkeyModAlt      = 0x0001
	hotkeyModControl  = 0x0002
	hotkeyModShift    = 0x0004
	hotkeyModWin      = 0x0008
	hotkeyNoRepeat    = 0x4000
	wmHotkey          = 0x0312
	wmHotkeyReload    = 0x0400 + 17
	hotkeyID          = 0xA1
	swRestore         = 9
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
type hotkeyService struct {
	mu       sync.Mutex
	started  bool
	active   string
	pending  string
	result   chan error
	threadID uint32
	ctx      context.Context

	// onTrigger 默认是 showWindow，测试里可以换成计数器来验证消息循环。
	onTrigger func()
}

// parseHotkey 把 "Ctrl+Alt+G" 之类的写法解析成 Win32 的修饰符与虚拟键码。
func parseHotkey(value string) (uint32, uint32, error) {
	clean := strings.TrimSpace(value)
	if clean == "" {
		return 0, 0, errors.New("热键不能为空")
	}
	var mods uint32
	var vk uint32
	for _, token := range strings.Split(clean, "+") {
		part := strings.ToLower(strings.TrimSpace(token))
		switch part {
		case "ctrl", "control":
			mods |= hotkeyModControl
		case "alt":
			mods |= hotkeyModAlt
		case "shift":
			mods |= hotkeyModShift
		case "win", "meta", "super":
			mods |= hotkeyModWin
		case "space":
			vk = 0x20
		case "enter", "return":
			vk = 0x0D
		case "esc", "escape":
			vk = 0x1B
		case "tab":
			vk = 0x09
		case "":
			return 0, 0, errors.New("热键里有空的按键，检查是否多写了 +")
		default:
			switch {
			case len(part) == 1 && part[0] >= 'a' && part[0] <= 'z':
				vk = uint32(part[0] - 'a' + 'A')
			case len(part) == 1 && part[0] >= '0' && part[0] <= '9':
				vk = uint32(part[0])
			case strings.HasPrefix(part, "f"):
				n, err := strconv.Atoi(part[1:])
				if err != nil || n < 1 || n > 24 {
					return 0, 0, fmt.Errorf("无法识别按键 %q", token)
				}
				vk = uint32(0x70 + n - 1)
			default:
				return 0, 0, fmt.Errorf("无法识别按键 %q", token)
			}
		}
	}
	if vk == 0 {
		return 0, 0, errors.New("热键需要一个主键，例如 Ctrl+Alt+G")
	}
	if mods == 0 {
		return 0, 0, errors.New("热键至少需要一个修饰键（Ctrl / Alt / Shift / Win）")
	}
	return mods | hotkeyNoRepeat, vk, nil
}

func (s *hotkeyService) start(ctx context.Context, initial string) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.ctx = ctx
	s.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		tid, _, _ := procGetCurrentThreadID.Call()
		s.mu.Lock()
		s.threadID = uint32(tid)
		s.mu.Unlock()

		if err := s.register(initial); err != nil {
			fmt.Println("hotkey:", err)
		} else {
			s.mu.Lock()
			s.active = strings.TrimSpace(initial)
			s.mu.Unlock()
		}

		var msg msgStruct
		handler := s.toggleWindow
		if s.onTrigger != nil {
			handler = s.onTrigger
		}
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			switch msg.message {
			case wmHotkey:
				if msg.wParam == hotkeyID {
					handler()
				}
			case wmHotkeyReload:
				s.mu.Lock()
				next := s.pending
				result := s.result
				s.pending = ""
				s.result = nil
				s.mu.Unlock()
				err := s.register(next)
				if err == nil {
					s.mu.Lock()
					s.active = strings.TrimSpace(next)
					s.mu.Unlock()
				}
				if result != nil {
					result <- err
				}
			}
		}
	}()
}

// register 先注销旧热键再注册新的；失败时把旧热键装回去，避免改错一次就彻底失效。
func (s *hotkeyService) register(combo string) error {
	mods, vk, err := parseHotkey(combo)
	if err != nil {
		return err
	}
	procUnregisterHotKey.Call(0, hotkeyID)
	if s.tryRegister(mods, vk) {
		return nil
	}

	s.mu.Lock()
	prev := s.active
	s.mu.Unlock()
	if prev != "" && prev != combo {
		if pm, pv, perr := parseHotkey(prev); perr == nil {
			s.tryRegister(pm, pv)
		}
	}
	return fmt.Errorf("热键 %s 注册失败，可能已被其他程序占用", strings.TrimSpace(combo))
}

func (s *hotkeyService) tryRegister(mods, vk uint32) bool {
	ret, _, _ := procRegisterHotKey.Call(0, hotkeyID, uintptr(mods), uintptr(vk))
	return ret != 0
}

func (s *hotkeyService) set(combo string) error {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return errors.New("热键服务尚未启动")
	}
	if s.pending != "" {
		// 上一次切换还在消息线程处理中；并发 set 会互相覆盖 pending/result。
		s.mu.Unlock()
		return errors.New("正在切换热键，请稍候再试")
	}
	tid := s.threadID
	result := make(chan error, 1)
	s.pending = combo
	s.result = result
	s.mu.Unlock()

	procPostThreadMessageW.Call(uintptr(tid), wmHotkeyReload, 0, 0)
	select {
	case err := <-result:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("热键设置超时，请重试")
	}
}

func (s *hotkeyService) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// toggleWindow 热键触发：已经在前台就隐藏（再按唤回），否则唤到前台。
// 这是启动器类工具的惯例——一个热键同时承担呼出与收起。
func (s *hotkeyService) toggleWindow() {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if ctx == nil {
		return
	}
	title, err := syscall.UTF16PtrFromString("GGDesk")
	if err != nil {
		return
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd != 0 {
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
			if fg, _, _ := procGetForegroundWindow.Call(); fg == hwnd {
				wailsruntime.WindowHide(ctx)
				return
			}
		}
	}
	wailsruntime.WindowShow(ctx)
	wailsruntime.WindowUnminimise(ctx)
	if hwnd != 0 {
		procShowWindow.Call(hwnd, swRestore)
		procSetForegroundWindow.Call(hwnd)
	}
}
