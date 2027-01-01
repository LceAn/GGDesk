package main

import (
	"math"
	"time"
)

func edgeContains(r rectValue, x, y int) bool {
	return x >= int(r.left) && x < int(r.right) && y >= int(r.top) && y < int(r.bottom)
}

// 只认鼠标这一行向外没有相邻屏幕的边，保留错位副屏露出的那段。四角让给热角。
func edgeExposed(m rectValue, x, y int, side string, occupied func(int, int) bool) bool {
	if !edgeContains(m, x, y) || y < int(m.top)+20 || y >= int(m.bottom)-20 {
		return false
	}
	if side == "right" {
		return x >= int(m.right)-3 && !occupied(int(m.right), y)
	}
	return x < int(m.left)+3 && !occupied(int(m.left)-1, y)
}

func edgeFullscreen(monitor, window rectValue, class string, framedMaximized bool) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return false
	}
	return !framedMaximized && window.left <= monitor.left && window.top <= monitor.top &&
		window.right >= monitor.right && window.bottom >= monitor.bottom
}

type edgeTracker struct {
	armed   bool
	monitor rectValue
	start   time.Time
	last    time.Time
	y       int
}

// 禁止启动即弹出、拖动松手即弹出、沿边快速划过或唤醒后补发。离开边缘才重新武装。
func (t *edgeTracker) update(now time.Time, m rectValue, y int, inside, blocked bool, delay time.Duration) bool {
	if !inside {
		*t = edgeTracker{armed: true}
		return false
	}
	if blocked || !t.armed || (!t.last.IsZero() && now.Sub(t.last) > 300*time.Millisecond) {
		*t = edgeTracker{}
		return false
	}
	t.last = now
	if t.start.IsZero() || t.monitor != m || cornerDistance(t.y, y) > 6 {
		t.start, t.monitor, t.y = now, m, y
		return false
	}
	if now.Sub(t.start) < delay {
		return false
	}
	*t = edgeTracker{}
	return true
}

const (
	edgeNoHit = -1
	edgePrev  = -2
	edgeNext  = -3
	edgeClose = -4
)

type edgeLayout struct {
	bounds                  rectValue
	header, row, rows, tool int
	scale                   float64
}

func (l edgeLayout) px(n int) int {
	return max(1, int(math.Round(float64(n)*l.scale)))
}

func edgePlacement(work rectValue, side string, y, count int, scale float64) (edgeLayout, bool) {
	l := edgeLayout{scale: min(4., max(1., scale))}
	gap := l.px(6)
	w := min(l.px(244), work.width()-2*gap)
	l.header, l.row, l.tool = l.px(36), l.px(38), l.px(26)
	l.rows = min(9, max(count, 1), (work.height()-3*gap-l.header)/l.row)
	if w < l.px(164) || l.rows < 1 {
		return edgeLayout{}, false
	}
	h := l.header + l.rows*l.row + gap
	left := int(work.left) + gap
	if side == "right" {
		left = int(work.right) - gap - w
	}
	top := max(int(work.top)+gap, min(y-h/2, int(work.bottom)-gap-h))
	l.bounds = rectValue{int32(left), int32(top), int32(left + w), int32(top + h)}
	return l, true
}

func (l edgeLayout) hit(x, y, offset, count int) int {
	w := l.bounds.width()
	if x < 0 || x >= w || y < 0 {
		return edgeNoHit
	}
	if y < l.header {
		right := w - l.px(6)
		switch {
		case x >= right:
			return edgeNoHit
		case x >= right-l.tool:
			return edgeClose
		case x >= right-2*l.tool && offset+l.rows < count:
			return edgeNext
		case x >= right-3*l.tool && x < right-2*l.tool && offset > 0:
			return edgePrev
		}
		return edgeNoHit
	}
	i := (y - l.header) / l.row
	if i < l.rows && offset+i < count && x >= l.px(5) && x < w-l.px(8) {
		return offset + i
	}
	return edgeNoHit
}

type edgeList struct {
	edgeLayout
	count, offset, wheel int
	hover, pressed       int
	downX, downY         int
}

func (v *edgeList) move(x, y int) bool {
	if cornerDistance(x, v.downX) > v.px(5) || cornerDistance(y, v.downY) > v.px(5) {
		v.pressed = edgeNoHit
	}
	hit := v.hit(x, y, v.offset, v.count)
	changed := v.hover != hit
	v.hover = hit
	return changed
}

func (v *edgeList) press(x, y int) {
	v.downX, v.downY = x, y
	v.pressed = v.hit(x, y, v.offset, v.count)
}

func (v *edgeList) release(x, y int) int {
	v.move(x, y)
	hit := v.pressed
	v.pressed = edgeNoHit
	if hit != v.hover {
		return edgeNoHit
	}
	return hit
}

func (v *edgeList) scroll(lines int) bool {
	v.pressed = edgeNoHit
	next := max(0, min(v.offset+lines, v.count-v.rows))
	if next == v.offset {
		return false
	}
	v.offset, v.hover = next, edgeNoHit
	return true
}

func (v *edgeList) rotate(delta int) bool {
	v.wheel += delta
	steps := v.wheel / 120
	v.wheel %= 120
	return v.scroll(-steps * min(3, v.rows))
}

// 工作区可能被竖向任务栏向内推，给从触发点移动到面板的路径也留出通道。
func (l edgeLayout) dismiss(now time.Time, outside *time.Time, x, y int, m rectValue, side string, down bool) bool {
	if edgeContains(l.bounds, x, y) {
		*outside = time.Time{}
		return false
	}
	if down {
		return true
	}
	bridge := l.bounds
	if side == "left" {
		bridge.left = m.left
	} else {
		bridge.right = m.right
	}
	if edgeContains(bridge, x, y) {
		*outside = time.Time{}
		return false
	}
	if outside.IsZero() {
		*outside = now
	}
	return now.Sub(*outside) >= 300*time.Millisecond
}
