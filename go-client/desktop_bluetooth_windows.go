//go:build windows

package main

import (
	"fmt"
	"math"
)

const bluetoothPageSize = 4

func (p widgetSurface) drawBluetooth(snapshot *BluetoothSnapshot, offset int) {
	pad := min(p.px(16), p.W/12, p.H/10)
	inner := p.W - 2*pad
	if snapshot == nil || snapshot.Unavailable || len(snapshot.Devices) == 0 {
		label := "暂无已连接设备"
		if snapshot == nil {
			label = "正在读取蓝牙设备…"
		} else if snapshot.Unavailable {
			label = "暂时无法读取蓝牙设备"
		}
		r := min(p.px(26), p.H/5, p.W/6)
		x, y := p.X+p.W/2, p.Y+p.H*2/5
		p.disc(x, y, r, p.face)
		p.bluetoothIcon(x, y, r, "bluetooth", p.accent)
		p.label(label, pad, p.H*2/3, inner, p.H/6, min(p.px(13), inner/10), 500, p.muted, 1)
		return
	}

	total := len(snapshot.Devices)
	offset = min(offset, (total-1)/bluetoothPageSize*bluetoothPageSize)
	devices := snapshot.Devices[offset:min(offset+bluetoothPageSize, total)]
	header := min(p.px(22), p.H/6)
	caption := fmt.Sprintf("已连接 %d 台", total)
	if total > bluetoothPageSize {
		caption += fmt.Sprintf("  ·  %d/%d", offset/bluetoothPageSize+1, (total+bluetoothPageSize-1)/bluetoothPageSize)
	}
	top := pad * 2 / 3
	p.bluetoothIcon(p.X+pad+header/3, p.Y+top+header/2, header*2/3, "bluetooth", p.accent)
	p.label("蓝牙电量", pad+header, top, inner/2-header, header, min(p.px(14), inner/12), 600, p.text, 0)
	p.label(caption, pad+inner/2, top, inner-inner/2, header, min(p.px(12), inner/13), 400, p.muted, 2)

	top += header
	height := p.H - top - pad
	if len(devices) == 1 {
		d := devices[0]
		r := min(height*2/5, inner/5, p.px(43))
		p.batteryRing(p.X+pad+r+pad/2, p.Y+top+height/2, r, d)
		left := pad*3 + 2*r
		width := p.W - pad - left
		size := min(p.px(38), width/3, height/2)
		if d.Battery < 0 {
			size = min(size, p.px(20))
		}
		line := min(p.px(22), height/4)
		y := top + (height-line-size*5/4)/2
		p.label(d.Name, left, y, width, line, min(p.px(14), line*2/3), 500, p.muted, 0)
		p.label(d.batteryText(), left, y+line, width, size*5/4, size, 600, p.text, 0)
		return
	}
	cell := inner / len(devices)
	line := min(p.px(19), height/5)
	value := min(p.px(25), height/4)
	r := min(p.px(34), (height-line-value)/2-p.px(4), cell*2/5)
	if r < 4 {
		return
	}
	y := top + (height-line-value-2*r+p.px(4))/2
	for i, d := range devices {
		x := pad + i*cell
		p.batteryRing(p.X+x+cell/2, p.Y+y+r, r, d)
		size := min(p.px(18), cell/3, value*3/4)
		if d.Battery < 0 {
			size = min(p.px(12), cell/4)
		}
		p.label(d.batteryText(), x, y+2*r+p.px(3), cell, value, size, 600, p.text, 1)
		p.label(d.Name, x+p.px(2), y+2*r+p.px(3)+value, cell-p.px(4), line, min(p.px(12), line*2/3), 400, p.muted, 1)
	}
}

func (d BluetoothDevice) batteryText() string {
	if d.Battery < 0 {
		return "未上报"
	}
	return fmt.Sprintf("%d%%", d.Battery)
}

// 从 12 点沿顺时针绘制，圆头仅用于有电量的弧线。0% 用红色图标，未知值用中性灰。
func (p widgetSurface) batteryRing(cx, cy, r int, d BluetoothDevice) {
	if r < 3 {
		return
	}
	color := fenceColor{24, 186, 94}
	if p.text.r > 160 {
		color = fenceColor{65, 222, 124}
	}
	if d.Battery <= 20 {
		color = fenceColor{241, 155, 29}
	}
	if d.Battery <= 10 {
		color = fenceColor{246, 74, 69}
	}
	ink := p.text
	if d.Battery < 0 {
		ink = p.muted
	} else if d.Battery <= 10 {
		ink = color
	}
	thickness := math.Max(1, float64(r)*.092)
	radius := float64(r) - thickness
	arc := func(percent int, c fenceColor) {
		length := float64(percent) * 2 * math.Pi / 100
		n := int(math.Ceil(radius * length / 2))
		x, y := float64(cx), float64(cy)-radius
		for i := 1; i <= n; i++ {
			sin, cos := math.Sincos(length * float64(i) / float64(n))
			nextX, nextY := float64(cx)+sin*radius, float64(cy)-cos*radius
			p.stroke(x, y, nextX, nextY, thickness, c)
			x, y = nextX, nextY
		}
	}
	arc(100, p.body.mix(p.muted, .24))
	if d.Battery > 0 {
		arc(d.Battery, color)
	}
	p.bluetoothIcon(cx, cy, r, d.Kind, ink)
}

// 归一到 24×24 的设备符号，不依赖系统图标字体。
func (p widgetSurface) bluetoothIcon(cx, cy, r int, kind string, ink fenceColor) {
	unit := float64(r) / 19
	x := func(v float64) float64 { return float64(cx) + (v-12)*unit }
	y := func(v float64) float64 { return float64(cy) + (v-12)*unit }
	path := func(points ...float64) {
		for i := 2; i < len(points); i += 2 {
			p.stroke(x(points[i-2]), y(points[i-1]), x(points[i]), y(points[i+1]), math.Max(.72, unit), ink)
		}
	}
	arc := func(a, b, radius, start, sweep float64) {
		for i := 0; i < 16; i++ {
			s, c := math.Sincos(start + sweep*float64(i)/16)
			s2, c2 := math.Sincos(start + sweep*float64(i+1)/16)
			path(a+c*radius, b+s*radius, a+c2*radius, b+s2*radius)
		}
	}
	switch kind {
	case "headphones":
		arc(12, 12, 9, math.Pi, math.Pi)
		path(3, 12, 3, 18, 5, 20, 8, 20, 8, 13, 3, 13)
		path(21, 12, 21, 18, 19, 20, 16, 20, 16, 13, 21, 13)
	case "mouse":
		arc(12, 9, 7, math.Pi, math.Pi)
		arc(12, 15, 7, 0, math.Pi)
		path(5, 9, 5, 15)
		path(19, 9, 19, 15)
		path(12, 6, 12, 10)
	case "keyboard":
		path(3, 5, 21, 5, 22, 6, 22, 18, 2, 18, 2, 6, 3, 5)
		for _, row := range []float64{9, 12} {
			for col := 6.; col <= 18; col += 4 {
				path(col, row, col, row)
			}
		}
		path(8, 15, 16, 15)
	case "speaker":
		path(6, 2, 18, 2, 19, 3, 19, 21, 5, 21, 5, 3, 6, 2)
		arc(12, 14, 4, 0, 2*math.Pi)
		path(12, 6, 12, 6)
	case "phone":
		path(7, 2, 17, 2, 18, 3, 18, 21, 17, 22, 7, 22, 6, 21, 6, 3, 7, 2)
		path(11, 18, 13, 18)
	default:
		path(6, 7, 17, 17, 12, 22, 12, 2, 17, 7, 6, 17)
	}
}
