//go:build windows

package main

import (
	"sync"
	"time"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// 鼠标边角触发在 Windows 上的那一半：隔一小会儿看一眼鼠标在哪儿，交给 cornerTracker 判定有没有角被触发。

const (
	smXVirtualScreen  = 76 // SM_XVIRTUALSCREEN：整个桌面（所有显示器合起来）的左边
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
	vkLButton         = 0x01
	vkRButton         = 0x02
	vkMButton         = 0x04
)

var procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")

// hotCornerService 是进程里唯一的鼠标边角监听。只有开着、并且至少有一个角配了动作时才去看鼠标。
type hotCornerService struct {
	mu       sync.Mutex
	settings HotCornerSettings
	tracker  *cornerTracker
	stop     chan struct{}
	interval time.Duration

	// 下面几个在测试里换成不碰真实鼠标的实现。
	corners  func() map[hotCorner][2]int // 四个角的屏幕坐标
	cursor   func() (int, int, bool)
	dragging func() bool
	run      func(corner hotCorner, action cornerAction)
}

func newHotCornerService() *hotCornerService {
	return &hotCornerService{
		interval: cornerPollInterval,
		corners:  virtualScreenCorners,
		cursor: func() (int, int, bool) {
			point := cursorPosition()
			return int(point.X), int(point.Y), true
		},
		dragging: mouseButtonsDown,
		run:      nil, // 启动时由 App 接上
	}
}

func (s *hotCornerService) start(settings HotCornerSettings) {
	s.apply(settings)
}

// apply 让设置马上生效：没有人需要盯了就停掉，要盯就换一套角和停留时长重新开始计时。
func (s *hotCornerService) apply(settings HotCornerSettings) {
	s.mu.Lock()
	s.settings = normalizeCornerSettings(settings)
	points := map[hotCorner][2]int{}
	all := s.corners()
	for _, corner := range hotCorners {
		if s.settings.action(corner) != cornerActionNone {
			if point, ok := all[corner]; ok {
				points[corner] = point
			}
		}
	}
	starts := false
	if len(points) > 0 {
		s.tracker = newCornerTracker(points, cornerZonePX, s.settings.delay())
		if s.stop == nil {
			s.stop = make(chan struct{})
			starts = true
		}
	} else {
		s.tracker = nil
		if s.stop != nil {
			close(s.stop)
			s.stop = nil
		}
	}
	s.mu.Unlock()
	if starts {
		go s.poll()
	}
}

func (s *hotCornerService) shutdown() {
	s.mu.Lock()
	if s.stop != nil {
		close(s.stop)
		s.stop = nil
	}
	s.tracker = nil
	s.mu.Unlock()
}

func (s *hotCornerService) poll() {
	started := time.Now()
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	s.mu.Lock()
	stop := s.stop
	s.mu.Unlock()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s.tick(time.Since(started))
		}
	}
}

// tick 看一眼鼠标，有角被触发就把它的动作交出去（动作里可能有慢的，放到别的协程去跑，不耽误下一次看鼠标）。
func (s *hotCornerService) tick(elapsed time.Duration) {
	s.mu.Lock()
	tracker, settings, run := s.tracker, s.settings, s.run
	s.mu.Unlock()
	if tracker == nil || run == nil {
		return
	}
	x, y, ok := s.cursor()
	if !ok {
		return
	}
	corner, fired := tracker.update(x, y, elapsed, s.dragging())
	if !fired {
		return
	}
	action := settings.action(corner)
	if action == cornerActionNone {
		return
	}
	go run(corner, action)
}

// virtualScreenCorners 给出整个桌面四个角的坐标。多显示器时只有最外面的四个角算数：
// 夹在两块屏幕中间的角，鼠标过去就到了另一块屏幕上，不该触发。
func virtualScreenCorners() map[hotCorner][2]int {
	left, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	top, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	width, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	height, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	if int32(width) <= 0 || int32(height) <= 0 {
		return map[hotCorner][2]int{}
	}
	right, bottom := int(int32(left)+int32(width)-1), int(int32(top)+int32(height)-1)
	return map[hotCorner][2]int{
		cornerTopLeft:     {int(int32(left)), int(int32(top))},
		cornerTopRight:    {right, int(int32(top))},
		cornerBottomLeft:  {int(int32(left)), bottom},
		cornerBottomRight: {right, bottom},
	}
}

// mouseButtonsDown 报告鼠标左 / 右 / 中键有没有按着的：把窗口、文件拖到角上时鼠标也在角里，但那不是「停在角上」。
func mouseButtonsDown() bool {
	for _, key := range []uintptr{vkLButton, vkRButton, vkMButton} {
		if state, _, _ := procGetAsyncKeyState.Call(key); state&0x8000 != 0 {
			return true
		}
	}
	return false
}

// windowInForeground 报告主窗口此刻是不是看得见、并且在最前面。
func (a *App) windowInForeground() bool {
	hwnd := findGGDeskWindow()
	if hwnd == 0 {
		return false
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	foreground, _, _ := procGetForegroundWindow.Call()
	return visible != 0 && foreground == hwnd
}

// toggleDesktop 显示 / 还原桌面，和 Win+D 一样。走资源管理器自己的接口（Shell.Application 的 ToggleDesktop），不模拟按键。
func toggleDesktop() error {
	var failure error
	withComShell(func() {
		shell, err := oleutil.CreateObject("Shell.Application")
		if err != nil {
			failure = err
			return
		}
		defer shell.Release()
		dispatch, err := shell.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			failure = err
			return
		}
		defer dispatch.Release()
		if _, err := dispatch.CallMethod("ToggleDesktop"); err != nil {
			failure = err
		}
	})
	return failure
}
