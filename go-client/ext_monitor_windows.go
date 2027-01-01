//go:build windows

package main

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	monitorTimes  = kernel32.NewProc("GetSystemTimes")
	monitorMemory = kernel32.NewProc("GlobalMemoryStatusEx")
)

type memorySnapshot struct {
	size, load                                                            uint32
	total, free, totalPage, freePage, totalVirtual, freeVirtual, extended uint64
}

func machineMetrics() (cpuTimes, SystemMetrics) {
	var idle, kernel, user uint64
	var cpu cpuTimes
	if ok, _, _ := monitorTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok != 0 {
		cpu = cpuTimes{idle, kernel + user}
	}
	m := SystemMetrics{CPU: -1, Memory: -1, Minutes: int64(windows.DurationSinceBoot() / time.Minute)}
	var s memorySnapshot
	s.size = uint32(unsafe.Sizeof(s))
	if ok, _, _ := monitorMemory.Call(uintptr(unsafe.Pointer(&s))); ok != 0 && s.total > 0 && s.free <= s.total {
		m.TotalMB = s.total >> 20
		m.UsedMB = (s.total - s.free) >> 20
		m.Memory = int(100*float64(s.total-s.free)/float64(s.total) + .5)
	}
	return cpu, m
}

func (p widgetSurface) drawMetrics(m SystemMetrics) {
	pad := min(p.px(16), p.W/14)
	width := p.W - pad*2
	header := p.H / 4
	p.label(p.Title, pad, 0, width/2, header, min(header/2, p.px(14)), 600, p.text, 0)
	if m.Minutes >= 0 {
		uptime := fmt.Sprintf("%dh %02dm", m.Minutes/60, m.Minutes%60)
		p.label(uptime, pad+width/2, 0, width/2, header, min(header/2, p.px(12)), 400, p.muted, 2)
	}
	for i, entry := range []struct {
		label string
		value int
		color fenceColor
	}{
		{"CPU", m.CPU, p.accent}, {"内存", m.Memory, p.accent.mix(fenceColor{22, 178, 135}, .8)},
	} {
		y := header + i*(p.H-header)/2
		h := (p.H - header) * 2 / 7
		text := "..."
		if entry.value >= 0 {
			text = fmt.Sprintf("%d%%", entry.value)
		}
		label := entry.label
		if i == 1 && m.TotalMB > 0 && p.W > p.px(204) {
			label += fmt.Sprintf("  %.1f / %.1f GB", float64(m.UsedMB)/1024, float64(m.TotalMB)/1024)
		}
		p.label(label, pad, y, width*7/10, h, min(h/2, p.px(13)), 500, p.text, 0)
		p.label(text, pad+width*7/10, y, width*3/10, h, min(h*2/3, p.px(19)), 600, p.text, 2)
		x1, x2, mid := float64(p.X+pad), float64(p.X+pad+width), float64(p.Y+y+h)
		r := float64(min(p.px(3), max(1, h/9)))
		p.stroke(x1, mid, x2, mid, r, p.divider)
		if entry.value > 0 {
			p.stroke(x1, mid, x1+(x2-x1)*float64(entry.value)/100, mid, r, entry.color)
		}
	}
}
