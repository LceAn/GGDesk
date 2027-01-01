//go:build windows

package main

import (
	"fmt"
	"math"
	"time"
)

type tileFinish struct {
	palette widgetPalette
	opacity uintptr
	radius  int
}

// Match the preview's sRGB contrast decision even on highly saturated colors.
func tintPalette(rgb uint32) widgetPalette {
	bg := fenceColor{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb)}
	if bg.colorRef() == fenceKeyColor {
		bg.g++ // Reserve the window's transparency key.
	}
	linear := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	luminance := .2126*linear(bg.r) + .7152*linear(bg.g) + .0722*linear(bg.b)
	ink := fenceColor{}
	if luminance < .179 {
		ink = fenceColor{255, 255, 255}
	}
	return widgetPalette{
		body: bg, border: bg.mix(ink, .16), text: ink, muted: ink.mix(bg, .12),
		accent: ink, accentText: bg, divider: bg.mix(ink, .22), face: bg.mix(ink, .1), sky: bg, gold: ink,
	}
}

// Only the backing pane changes opacity. The glyphs and icons stay fully opaque.
func finishFor(style string, dark bool) tileFinish {
	if rgb, ok := tileColor(style); ok {
		return tileFinish{tintPalette(rgb), 255, 20}
	}
	p := widgetPaletteFor(dark)
	switch style {
	case "clear":
		p = widgetPaletteFor(true)
		p.text = fenceColor{255, 255, 255}
		p.accent = fenceColor{196, 229, 255}
		p.muted = fenceColor{227, 236, 249}
		// Alpha 1 preserves the hit area, including the spaces between characters.
		return tileFinish{p, 1, 14}
	case "solid":
		p = widgetPaletteFor(false)
		p.body = fenceColor{253, 253, 255}
		p.border = fenceColor{225, 229, 237}
		return tileFinish{p, 255, 12}
	case "ink":
		p = widgetPaletteFor(true)
		p.body = fenceColor{25, 26, 32}
		p.border = fenceColor{74, 76, 86}
		p.face = fenceColor{53, 52, 64}
		p.sky = p.face
		p.accent = fenceColor{197, 191, 255}
		return tileFinish{p, 250, 15}
	case "mint":
		p = widgetPaletteFor(false)
		p.body = fenceColor{231, 248, 239}
		p.face = fenceColor{191, 235, 217}
		p.sky = fenceColor{213, 244, 229}
		p.border = fenceColor{240, 255, 247}
		p.accent = fenceColor{0, 116, 86}
		p.text = fenceColor{12, 59, 49}
		p.muted = fenceColor{45, 93, 77}
		return tileFinish{p, 246, 22}
	default:
		if dark {
			p.body = fenceColor{22, 31, 46}
			p.border = fenceColor{162, 180, 208}
		} else {
			p.body = fenceColor{244, 250, 255}
		}
		return tileFinish{p, 223, 22}
	}
}

func (p widgetSurface) drawBacking() {
	top := p.body.mix(p.border, .44)
	switch p.template() {
	case "clock", "countdown":
		top = p.face.mix(p.body, .55)
	case "weather":
		top = p.sky
	}
	if p.Style == "solid" || len(p.Style) > 0 && p.Style[0] == '#' {
		top = p.body
	}
	if p.Style == "glass" {
		top = p.border.mix(p.body, .65)
	}
	radius := p.px(finishFor(p.Style, false).radius)
	p.panel(p.X, p.Y, p.W, p.H, radius, 0, top, p.body, p.border)
	if p.Style != "glass" {
		return
	}
	// A curved inner reflection along the top and a narrow cool rim at the base.
	for y := 1; y < min(p.H/2, p.px(55)); y++ {
		for x := radius; x < p.W-radius; x++ {
			rel := float64(x) / float64(p.W)
			limit := float64(p.px(9)) + float64(p.px(33))*(1-rel)*(1-rel)
			if float64(y) >= limit {
				continue
			}
			v := 1 - float64(y)/limit
			p.put(p.X+x, p.Y+y, top.mix(p.border, .26*v))
		}
	}
	for x := radius; x < p.W-radius; x++ {
		p.put(p.X+x, p.Y+p.H-2, p.body.mix(p.accent, .15))
	}
}

func (p widgetSurface) drawCountdown(now time.Time) {
	days := daysUntil(p.date, now)
	note := "天后"
	if days < 0 {
		note = "天前"
		days = -days
	}
	value := fmt.Sprint(days)
	if days == 0 {
		value, note = "今天", ""
	}
	pad := min(p.px(18), p.W/10)
	p.label(p.Title, pad, pad, p.W-2*pad, p.H/6, p.px(16), 600, p.text, 0)
	p.label(value, pad, p.H/4, p.W-2*pad, p.H/3, min(p.px(54), p.H/4, p.W/5), 600, p.accent, 1)
	p.label(note, pad, p.H*7/12, p.W-2*pad, p.H/8, p.px(15), 500, p.text, 1)
	p.label(p.date, pad, p.H*3/4, p.W-2*pad, p.H/6, p.px(13), 400, p.muted, 1)
}

func (p widgetSurface) drawWidget(req fenceLayerRequest, offset int) {
	now := req.now
	switch p.template() {
	case "clock":
		p.drawClock(p.localTime(now))
	case "metrics":
		p.drawMetrics(monitorData.sample(time.Now()))
	case "calendar":
		p.drawCalendar(now)
	case "weather":
		p.drawWeather(req.weather)
	case "bluetooth":
		p.drawBluetooth(req.bluetooth, offset)
	case "countdown":
		p.drawCountdown(now)
	}
}

// GDI antialiases against the material, never the magenta key. Remove only
// unchanged backing pixels before presenting the upper, click-through pane.
func keyTileContent(face, back *fenceCanvas) {
	for i := 0; i+3 < len(face.bits); i += 4 {
		f, b := face.bits[i:i+3], back.bits[i:i+3]
		if f[0] == b[0] && f[1] == b[1] && f[2] == b[2] {
			f[0], f[1], f[2] = 255, 0, 255
		}
	}
}
