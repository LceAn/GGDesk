//go:build windows

package main

import (
	"os"
	"sync"
	"testing"
	"time"
)

// 假的鼠标和假的桌面：想要鼠标在哪它就在哪，动作只记下来。动作是别的协程里跑的，所以记下来的东西要上锁、要等。
type cornerRig struct {
	service *hotCornerService
	mu      sync.Mutex
	fired   []string
	x, y    int
	drag    bool
	all     map[hotCorner][2]int
}

func newCornerRig() *cornerRig {
	rig := &cornerRig{all: map[hotCorner][2]int{cornerTopLeft: {0, 0}, cornerTopRight: {1919, 0}, cornerBottomLeft: {0, 1079}, cornerBottomRight: {1919, 1079}}}
	rig.service = &hotCornerService{
		interval: cornerPollInterval,
		corners:  func() map[hotCorner][2]int { return rig.all },
		cursor:   func() (int, int, bool) { return rig.x, rig.y, true },
		dragging: func() bool { return rig.drag },
		run: func(corner hotCorner, action cornerAction) {
			rig.mu.Lock()
			rig.fired = append(rig.fired, hotCornerTitle(corner)+":"+string(action))
			rig.mu.Unlock()
		},
	}
	return rig
}

func (rig *cornerRig) tick(ms int) {
	rig.service.tick(time.Duration(ms) * time.Millisecond)
}

func (rig *cornerRig) recorded() []string {
	rig.mu.Lock()
	defer rig.mu.Unlock()
	return append([]string{}, rig.fired...)
}

// settle 给别的协程一点时间把已经交出去的动作记下来。
func (rig *cornerRig) settle() { time.Sleep(60 * time.Millisecond) }

func settingsFor(actions map[string]string, delayMs int) HotCornerSettings {
	return normalizeCornerSettings(HotCornerSettings{Enabled: true, DelayMs: delayMs, Actions: actions})
}

func TestHotCornerServiceFiresConfiguredCorner(t *testing.T) {
	rig := newCornerRig()
	rig.service.start(settingsFor(map[string]string{"tl": "toggle", "br": "lock"}, 300))
	defer rig.service.shutdown()
	rig.x, rig.y = 500, 500 // 屏幕中间
	rig.tick(0)
	rig.x, rig.y = 0, 0
	rig.tick(100)
	rig.tick(399)
	rig.settle()
	if got := rig.recorded(); len(got) != 0 {
		t.Fatalf("还没停满就触发了：%v", got)
	}
	rig.tick(400)
	rig.settle()
	if got := rig.recorded(); len(got) != 1 || got[0] != "左上角:toggle" {
		t.Fatalf("应当触发左上角的显示 / 隐藏，实际：%v", got)
	}
	rig.tick(900)
	rig.settle()
	if got := rig.recorded(); len(got) != 1 {
		t.Fatalf("停在角里不该重复触发：%v", got)
	}
	rig.x, rig.y = 1919, 1079
	rig.tick(1000)
	rig.tick(1400)
	rig.settle()
	if got := rig.recorded(); len(got) != 2 || got[1] != "右下角:lock" {
		t.Fatalf("应当触发右下角的锁定，实际：%v", got)
	}
	// 没配动作的角：鼠标停多久都不触发。
	rig.x, rig.y = 0, 1079
	rig.tick(1500)
	rig.tick(5000)
	rig.settle()
	if got := rig.recorded(); len(got) != 2 {
		t.Fatalf("没配动作的角不该触发：%v", got)
	}
	// 改了设置马上生效：新的停留时长、新的动作。
	rig.service.apply(settingsFor(map[string]string{"bl": "desktop"}, 100))
	rig.x, rig.y = 300, 300
	rig.tick(5100)
	rig.x, rig.y = 0, 1079
	rig.tick(5200)
	rig.tick(5300)
	rig.settle()
	if got := rig.recorded(); len(got) != 3 || got[2] != "左下角:desktop" {
		t.Fatalf("改设置之后应当按新的来，实际：%v", got)
	}
}

// 关掉开关、或者四个角都没配动作：不看鼠标，什么也不触发。拖着东西进角也不触发。
func TestHotCornerServiceStaysQuietWhenDisabled(t *testing.T) {
	rig := newCornerRig()
	off := settingsFor(map[string]string{"tl": "summon"}, 0)
	off.Enabled = false
	rig.service.start(off)
	rig.x, rig.y = 0, 0
	for ms := 0; ms < 2000; ms += 50 {
		rig.tick(ms)
	}
	rig.settle()
	if got := rig.recorded(); len(got) != 0 {
		t.Fatalf("关着的时候不该触发：%v", got)
	}
	rig.service.apply(settingsFor(map[string]string{}, 0))
	for ms := 2000; ms < 4000; ms += 50 {
		rig.tick(ms)
	}
	rig.settle()
	if got := rig.recorded(); len(got) != 0 {
		t.Fatalf("没有角配了动作时不该触发：%v", got)
	}
	rig.service.apply(settingsFor(map[string]string{"tl": "summon"}, 100))
	rig.x, rig.y = 500, 500
	rig.tick(4000)
	rig.x, rig.y = 0, 0
	rig.drag = true
	rig.tick(4100)
	rig.tick(5000)
	rig.drag = false
	rig.tick(6000)
	rig.settle()
	if got := rig.recorded(); len(got) != 0 {
		t.Fatalf("拖进角的不该触发：%v", got)
	}
	// 停下监听之后，再怎么 tick 也不触发。
	rig.service.shutdown()
	rig.x, rig.y = 500, 500
	rig.tick(6100)
	rig.x, rig.y = 0, 0
	rig.tick(6200)
	rig.tick(6400)
	rig.settle()
	if got := rig.recorded(); len(got) != 0 {
		t.Fatalf("停掉之后不该触发：%v", got)
	}
}

// 真机上四个角的坐标：能读出来，右上在左上的右边，左下在左上的下面，鼠标在整个桌面的范围里。
func TestVirtualScreenCornersShape(t *testing.T) {
	corners := virtualScreenCorners()
	if len(corners) != len(hotCorners) {
		t.Fatalf("读到的角：%v", corners)
	}
	if corners[cornerTopRight][0] <= corners[cornerTopLeft][0] || corners[cornerBottomLeft][1] <= corners[cornerTopLeft][1] {
		t.Errorf("四个角的位置不对：%v", corners)
	}
	point := cursorPosition()
	if x, y := int(point.X), int(point.Y); x < corners[cornerTopLeft][0]-4 || y < corners[cornerTopLeft][1]-4 || x > corners[cornerTopRight][0]+4 || y > corners[cornerBottomRight][1]+4 {
		t.Errorf("鼠标位置 (%d,%d) 不在整个桌面 %v 的范围里", x, y, corners)
	}
}

// ToggleDesktop 真的会显示 / 还原桌面：只在电脑空闲、并且用 GGDESK_CORNER_LIVE=1 点名时才试，来回各一次。
//
// \tGGDESK_CORNER_LIVE=1 go test -count=1 -run TestHotCornerLiveToggleDesktop -v .
func TestHotCornerLiveToggleDesktop(t *testing.T) {
	if os.Getenv("GGDESK_CORNER_LIVE") != "1" {
		t.Skip("设 GGDESK_CORNER_LIVE=1 才真的显示 / 还原一次桌面")
	}
	if idle := userIdleTime(); idle < 2*time.Minute {
		t.Skipf("有人在用电脑（空闲 %s），不动桌面", idle)
	}
	if err := toggleDesktop(); err != nil {
		t.Fatalf("显示桌面失败：%v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	if err := toggleDesktop(); err != nil {
		t.Fatalf("还原桌面失败：%v", err)
	}
}
