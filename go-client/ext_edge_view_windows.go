//go:build windows

package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"strings"
	"unsafe"
)

type edgeIcon struct {
	id     int64
	pixels *image.RGBA
}

type edgeView struct {
	canvas       *fenceCanvas
	fonts        fenceLayerService
	palette      widgetPalette
	title, empty string
	icons        map[int64]*image.RGBA
	results      <-chan edgeIcon
	cancel       context.CancelFunc
}

func (v *edgeView) prepare(l edgeLayout, c EdgeBarSettings, data edgeResult) error {
	canvas, err := newFenceCanvas(l.bounds.width(), l.bounds.height())
	if err != nil {
		return err
	}
	v.canvas = canvas
	v.palette = widgetPaletteFor(data.dark)
	v.title = map[string]string{
		"frequent": "常用", "recent": "最近使用", "pinned": "已置顶", "category": c.Category,
	}[c.Source]
	v.empty = "暂无快捷方式"
	if data.err != nil {
		v.empty = "快捷方式库暂不可用"
	}
	return nil
}

func (v *edgeView) close() {
	if v.cancel != nil {
		v.cancel()
	}
	v.canvas.close()
	for _, font := range v.fonts.fonts {
		if font != 0 {
			procDeleteObject.Call(font)
		}
	}
	*v = edgeView{}
}

func (a *App) edgeIconData(item edgeItem) string {
	if a.extensionEnabled("ggdesk.customize") {
		if icon, _ := a.ShortcutIconOverride(item.id); icon != "" {
			return icon
		}
	}
	return a.GetIconBase64(item.path, item.link, item.kind, item.name)
}

// 滚动仅保留重叠行。旧页的慢图标即使晚到也只会进入旧页通道。
func (v *edgeView) request(parent context.Context, a *App, page []edgeItem, size int) {
	if v.cancel != nil {
		v.cancel()
	}
	next := make(map[int64]*image.RGBA, len(page))
	var missing []edgeItem
	for _, item := range page {
		if img, ok := v.icons[item.id]; ok {
			next[item.id] = img
		} else {
			missing = append(missing, item)
		}
	}
	v.icons, v.results, v.cancel = next, nil, nil
	if len(missing) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	results := make(chan edgeIcon, len(missing))
	v.results, v.cancel = results, cancel
	go func() {
		select {
		case tileIconWorkers <- struct{}{}:
			defer func() { <-tileIconWorkers }()
		case <-ctx.Done():
			return
		}
		for _, item := range missing {
			if ctx.Err() != nil || !a.extensionEnabled(edgeID) {
				return
			}
			results <- edgeIcon{item.id, edgeDecodeIcon(a.edgeIconData(item), size)}
		}
	}()
}

func (v *edgeView) collect() bool {
	changed := false
	for {
		select {
		case icon := <-v.results:
			v.icons[icon.id] = icon.pixels
			changed = true
		default:
			return changed
		}
	}
}

func edgeDecodeIcon(data string, size int) *image.RGBA {
	img := decodeTileIcon(data, size)
	if img != nil {
		// 预乘 RGBA -> GDI 自上而下的 BGRA；透明边缘由 draw.Over 合成。
		for i := 0; i+3 < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		}
	}
	return img
}

func (p *edgePanel) paint() {
	var paint fencePaintStruct
	dc, _, _ := procBeginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&paint)))
	if c := p.view.canvas; c != nil && dc != 0 {
		p.view.render(p.edgeList, p.items)
		procBitBlt.Call(dc, 0, 0, uintptr(c.width), uintptr(c.height), c.dc, 0, 0, fenceSrcCopy)
	}
	procEndPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&paint)))
}

func (v *edgeView) render(l edgeList, items []edgeItem) {
	c, colors, px := v.canvas, v.palette, l.px
	w, h := c.width, c.height
	c.clear()
	c.panel(0, 0, w, h, px(12), l.header, colors.body.mix(colors.face, .44), colors.body, colors.border)
	pixels := &image.RGBA{Pix: c.bits, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
	padding, icon := px(13), px(24)
	bg := colors.body.mix(colors.accent, .14)
	for i := l.offset; i < min(l.count, l.offset+l.rows); i++ {
		top := l.header + (i-l.offset)*l.row
		if i == l.hover {
			c.panel(px(5), top+px(1), w-px(14), l.row-px(2), px(7), 0, bg, bg, bg)
		}
		y := top + (l.row-icon)/2
		if img := v.icons[items[i].id]; img != nil {
			draw.Draw(pixels, image.Rect(padding, y, padding+icon, y+icon), img, img.Rect.Min, draw.Over)
		} else {
			c.panel(padding, y, icon, icon, px(6), 0, colors.face, colors.face, colors.face)
		}
	}
	if l.count > l.rows {
		track := l.rows*l.row - px(6)
		size := max(px(14), track*l.rows/l.count)
		y := l.header + px(3) + (track-size)*l.offset/(l.count-l.rows)
		bar := colors.muted.mix(colors.body, .4)
		c.panel(w-px(6), y, px(3), size, px(2), 0, bar, bar, bar)
	}
	tools := v.drawTools(l, bg)
	title := v.title
	if l.count > 0 {
		title += fmt.Sprintf("  ·  %d", l.count)
	}
	c.drawText(title, padding, 0, w-tools-padding-px(6), l.header, v.fonts.widgetFont(px(12), 600), colors.muted, 0)
	body := v.fonts.widgetFont(px(13), 400)
	if l.count == 0 {
		c.drawText(v.empty, padding, l.header, w-2*padding, l.row, body, colors.muted, 1)
	}
	for i := l.offset; i < min(l.count, l.offset+l.rows); i++ {
		top := l.header + (i-l.offset)*l.row
		name := strings.TrimSpace(items[i].name)
		if v.icons[items[i].id] == nil && name != "" {
			initial := []rune(name)[0]
			c.drawText(string(initial), padding, top, icon, l.row, body, colors.accent, 1)
		}
		left := padding + icon + px(10)
		c.drawText(name, left, top, w-left-padding, l.row, body, colors.text, 0)
	}
	procGdiFlush.Call()
}

func (v *edgeView) drawTools(l edgeList, bg fenceColor) int {
	c, colors, px := v.canvas, v.palette, l.px
	x, y := c.width-px(6)-l.tool/2, l.header/2
	tools := []int{edgeClose}
	if l.count > l.rows {
		tools = append(tools, edgeNext, edgePrev)
	}
	for _, hit := range tools {
		ink := colors.muted
		if l.hover == hit {
			c.panel(x-l.tool/2, y-l.tool/2, l.tool, l.tool, px(6), 0, bg, bg, bg)
			ink = colors.accent
		} else if (hit == edgeNext && l.offset+l.rows >= l.count) || (hit == edgePrev && l.offset == 0) {
			ink = colors.muted.mix(colors.body, .65)
		}
		d := px(4)
		line := func(x1, y1, x2, y2 int) {
			c.stroke(float64(x1), float64(y1), float64(x2), float64(y2), .8*l.scale, ink)
		}
		if hit == edgeClose {
			line(x-d, y-d, x+d, y+d)
			line(x-d, y+d, x+d, y-d)
		} else {
			dy := d / 2
			if hit == edgePrev {
				dy = -dy
			}
			line(x-d, y-dy, x, y+dy)
			line(x, y+dy, x+d, y-dy)
		}
		x -= l.tool
	}
	return len(tools)*l.tool + px(6)
}
