//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// 桌面小组件怎么画：和格子画在同一张画布上（WM_PAINT 时整张贴给窗口），所以文字、圆角、色键的规矩和格子一样。
// 时钟 / 万年历 / 天气三块各有各的排版，字号随格子的缩放走。

// widgetFontKey 是按像素大小、字重分开缓存的字体。weight 是 GDI 的字重（400 常规、600 粗、700 更粗）。
type widgetFontKey struct {
	px     int
	weight int
}

// widgetFonts 是画这一帧要用的几把字体（都来自缓存）。
type widgetFonts map[widgetFontKey]uintptr

// widgetFontSet 给这一帧要画的小组件把所有用得到的字体都准备好（按缓存建好），返回一份查找表。
// 字体只在这里建，画的时候（fontFor）只查不建，省得在画到一半时出错。
func (s *fenceLayerService) widgetFontSet(request fenceLayerRequest) widgetFonts {
	scale := request.scale
	if scale <= 0 {
		scale = 1
	}
	fonts := widgetFonts{}
	want := func(px, weight int) {
		key := widgetFontKey{px: px, weight: weight}
		if fonts[key] == 0 {
			fonts[key] = s.widgetFont(px, weight)
		}
	}
	for _, widget := range request.widgets {
		switch widget.Kind {
		case "clock":
			clockPx := widgetPx(float64(widget.H)/2.6, scale)
			if clockPx > widgetPx(52, scale) {
				clockPx = widgetPx(52, scale)
			}
			datePx := widgetPx(13, scale)
			want(clockPx, 700)
			want(datePx, 600)
			want(datePx-widgetPx(1, scale), 400)
		case "calendar":
			want(widgetPx(12, scale), 600)
			want(widgetPx(10, scale), 400)
			cellH := widgetPx(16, scale)
			dayPx := int(float64(cellH) * 0.72)
			if dayPx > widgetPx(12, scale) {
				dayPx = widgetPx(12, scale)
			}
			want(dayPx, 400)
			want(dayPx, 700)
			for _, festivalPx := range []int{7, 8, widgetPx(8, scale), widgetPx(9, scale)} {
				want(festivalPx, 400)
			}
		case "weather":
			headPx := widgetPx(12, scale)
			want(headPx, 600)
			want(headPx-widgetPx(2, scale), 400)
			want(widgetPx(12, scale), 400)
			tempPx := widgetPx(float64(widget.H)/5.2, scale)
			if tempPx > widgetPx(44, scale) {
				tempPx = widgetPx(44, scale)
			}
			want(tempPx, 700)
			want(widgetPx(11, scale), 400)
			want(widgetPx(10, scale), 400)
		}
	}
	return fonts
}

func (s *fenceLayerService) widgetFont(px int, weight int) uintptr {
	key := widgetFontKey{px: px, weight: weight}
	if font := s.fonts[key]; font != 0 {
		return font
	}
	if s.fonts == nil {
		s.fonts = map[widgetFontKey]uintptr{}
	}
	name, err := syscall.UTF16PtrFromString(fenceLayerFont)
	if err != nil {
		return 0
	}
	font, _, _ := procCreateFontW.Call(uintptr(int32(-px)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		fenceDefaultChar, 0, 0, fenceAntialiased, fenceVariablePitch, uintptr(unsafe.Pointer(name)))
	if font == 0 {
		return 0
	}
	s.fonts[key] = font
	return font
}

// widgetPalette 是小组件用的一套颜色：底、边、主要文字、次要文字、强调色。
type widgetPalette struct {
	body, border, text, muted, accent, accentText fenceColor
	divider                                       fenceColor
}

func widgetPaletteFor(dark bool) widgetPalette {
	if dark {
		return widgetPalette{
			body: fenceColor{32, 35, 42}, border: fenceColor{96, 104, 122}, text: fenceColor{236, 238, 242},
			muted: fenceColor{154, 162, 178}, accent: fenceColor{92, 156, 255}, accentText: fenceColor{16, 20, 28},
			divider: fenceColor{70, 76, 92},
		}
	}
	return widgetPalette{
		body: fenceColor{232, 237, 244}, border: fenceColor{120, 132, 150}, text: fenceColor{32, 38, 48},
		muted: fenceColor{92, 102, 120}, accent: fenceColor{26, 115, 232}, accentText: fenceColor{255, 255, 255},
		divider: fenceColor{188, 198, 214},
	}
}

// widgetClockText 是时钟上的时间文字：24 小时制，带秒时用 HH:MM:SS。
func widgetClockText(now time.Time) string {
	return fmt.Sprintf("%02d:%02d", now.Hour(), now.Minute())
}

func widgetDateText(now time.Time) string {
	return fmt.Sprintf("%s %d月%d日", weekdayFull[now.Weekday()], int(now.Month()), now.Day())
}

var weekdayFull = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// 字体大小相对小组件高度定（像素），再乘缩放。字号太小就收成一行。
func widgetPx(base float64, scale float64) int {
	px := int(math.Round(base * scale))
	if px < 8 {
		px = 8
	}
	return px
}

// renderWidgets 在已经画好的格子上接着画小组件：每个组件一块圆角面板，里面按种类画内容。
func (c *fenceCanvas) renderWidgets(request fenceLayerRequest, fonts widgetFonts) error {
	request = request.withDefaults()
	for _, widget := range request.widgets {
		palette := widgetPaletteFor(request.dark)
		radius := int(math.Round(fenceRadiusPX * request.scale))
		c.fill(fenceShape{x0: widget.X, y0: widget.Y, x1: widget.X + widget.W, y1: widget.Y + widget.H, radius: radius, top: true, bottom: true}, palette.body, palette.border)
		switch widget.Kind {
		case "clock":
			c.drawClockWidget(widget, request, palette, fonts)
		case "calendar":
			c.drawCalendarWidget(widget, request, palette, fonts)
		case "weather":
			c.drawWeatherWidget(widget, request, palette, fonts)
		}
	}
	return nil
}

func (r fenceLayerRequest) withDefaults() fenceLayerRequest {
	if r.scale <= 0 {
		r.scale = 1
	}
	if r.now.IsZero() {
		r.now = time.Now()
	}
	return r
}

// drawText 在画布上的一段矩形里写一行字：font 是已经在 s.fonts 里缓存过的那把字体。
// align 是 0 左对齐、1 居中、2 右对齐。
func (c *fenceCanvas) drawText(text string, x, y, w, h int, font uintptr, color fenceColor, align int) {
	if font == 0 || text == "" || w <= 0 || h <= 0 {
		return
	}
	procSelectObject.Call(c.dc, font)
	procSetBkMode.Call(c.dc, fenceBkTransparent)
	procSetTextColor.Call(c.dc, uintptr(color.colorRef()))
	wide, _ := syscall.UTF16FromString(text)
	rect := rectValue{left: int32(x), top: int32(y), right: int32(x + w), bottom: int32(y + h)}
	flags := uintptr(widgetDrawSingle | widgetDrawVCenter | widgetDrawNoPrefix | widgetDrawEnd)
	switch align {
	case 1:
		flags |= widgetDrawCenter
	case 2:
		flags |= widgetDrawRight
	}
	procDrawTextW.Call(c.dc, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)-1), uintptr(unsafe.Pointer(&rect)), flags)
}

const (
	widgetDrawSingle   = 0x20   // DT_SINGLELINE
	widgetDrawVCenter  = 0x04   // DT_VCENTER
	widgetDrawNoPrefix = 0x8000 // DT_NOPREFIX
	widgetDrawCenter   = 0x01   // DT_CENTER
	widgetDrawRight    = 0x02   // DT_RIGHT
	widgetDrawEnd      = 0x2000 // DT_END_ELLIPSIS
)

// drawClockWidget：大号时间在中间偏上，下面是星期和日期，再下一行是农历。
func (c *fenceCanvas) drawClockWidget(widget FenceWidget, request fenceLayerRequest, palette widgetPalette, fonts widgetFonts) {
	scale := request.scale
	padX := widgetPx(14, scale)
	inner := widget.W - 2*padX
	clockPx := widgetPx(float64(widget.H)/2.6, scale)
	if clockPx > widgetPx(52, scale) {
		clockPx = widgetPx(52, scale)
	}
	timeFont := c.fontFor(fonts, clockPx, 700)
	c.drawText(widgetClockText(request.now), widget.X+padX, widget.Y+widgetPx(6, scale), inner, clockPx+widgetPx(12, scale), timeFont, palette.text, 1)

	datePx := widgetPx(13, scale)
	dateFont := c.fontFor(fonts, datePx, 600)
	dateY := widget.Y + widgetPx(6, scale) + clockPx + widgetPx(14, scale)
	// 下面两行放不下时只写日期。
	date := widgetDateText(request.now)
	lunar := solarToLunar(request.now)
	if datesFit(widget, dateY, scale, 2) {
		c.drawText(date, widget.X+padX, dateY, inner, datePx+widgetPx(8, scale), dateFont, palette.text, 1)
		if lunar.Text != "" {
			c.drawText(lunar.Text, widget.X+padX, dateY+datePx+widgetPx(8, scale), inner, datePx+widgetPx(6, scale), c.fontFor(fonts, datePx-widgetPx(1, scale), 400), palette.muted, 1)
		}
	} else {
		line := date
		if lunar.Text != "" {
			line += " · " + lunar.Text
		}
		c.drawText(line, widget.X+padX, widget.Y+widget.H-widgetPx(10, scale)-datePx, inner, datePx+widgetPx(8, scale), dateFont, palette.muted, 1)
	}
}

// datesFit 报告从 y 往下还能放下几行（每行 lineH 左右）。
func datesFit(widget FenceWidget, y int, scale float64, lines int) bool {
	return y+lines*widgetPx(18, scale) <= widget.Y+widget.H-widgetPx(4, scale)
}

// drawCalendarWidget：标题行（年月 + 干支），下面七列的星期，再下面是 6 行日期。今天用强调色的圆点标出来。
// 格子太矮时只画这个月的日期（不画上一月 / 下一月的占位）。
func (c *fenceCanvas) drawCalendarWidget(widget FenceWidget, request fenceLayerRequest, palette widgetPalette, fonts widgetFonts) {
	scale := request.scale
	padX := widgetPx(10, scale)
	inner := widget.W - 2*padX
	month := calendarFor(request.now.Year(), request.now.Month(), request.now, true)
	titlePx := widgetPx(12, scale)
	titleY := widget.Y + widgetPx(6, scale)
	c.drawText(month.Title, widget.X+padX, titleY, inner, titlePx+widgetPx(6, scale), c.fontFor(fonts, titlePx, 600), palette.text, 0)

	weeks := month.Weeks
	weekdayPx := widgetPx(10, scale)
	cellH := widgetPx(16, scale)
	top := titleY + titlePx + widgetPx(8, scale)
	available := widget.Y + widget.H - widgetPx(6, scale) - top
	if available < cellH*2 {
		return
	}
	rows := len(weeks) + 1
	if cellH > 0 && available/rows < cellH {
		cellH = available / rows
	}
	if cellH < widgetPx(9, scale) {
		// 太矮了：只画标题（日期号都挤在一起没意义）。
		return
	}
	dayPx := int(float64(cellH) * 0.72)
	if dayPx > widgetPx(12, scale) {
		dayPx = widgetPx(12, scale)
	}
	colW := widget.W / 7
	baseX := widget.X + (widget.W-colW*7)/2

	// 星期几：周一开头。
	for col := 0; col < 7; col++ {
		label := []string{"一", "二", "三", "四", "五", "六", "日"}[col]
		c.drawText(label, baseX+col*colW, top, colW, cellH, c.fontFor(fonts, weekdayPx, 400), palette.muted, 1)
	}
	dayFont := c.fontFor(fonts, dayPx, 400)
	todayFont := c.fontFor(fonts, dayPx, 700)
	for rowIndex, week := range weeks {
		y := top + (rowIndex+1)*cellH
		for col, cell := range week {
			if !cell.InMonth {
				continue
			}
			x := baseX + col*colW
			text := fmt.Sprintf("%d", cell.Day)
			if cell.Festival != "" && cellH >= widgetPx(13, scale) && len([]rune(cell.Festival)) > 1 {
				// 节日字小一号放在日期下面。
				c.drawText(text, x, y, colW, cellH-2, dayFont, calendarDayColor(cell, palette), 1)
				festivalPx := int(float64(cellH) * 0.32)
				if festivalPx >= 7 {
					c.drawText(cell.Festival, x, y+int(float64(cellH)*0.62), colW, festivalPx*2, c.fontFor(fonts, festivalPx, 400), palette.accent, 1)
				}
				continue
			}
			if cell.Today {
				// 今天的圆点：直径是行高的一半多。
				d := int(float64(cellH) * 0.78)
				if d > colW-widgetPx(6, scale) {
					d = colW - widgetPx(6, scale)
				}
				cx := x + colW/2
				cy := y + cellH/2
				c.disc(cx, cy, d/2, palette.accent)
				c.drawText(text, x, y, colW, cellH, todayFont, palette.accentText, 1)
			} else {
				c.drawText(text, x, y, colW, cellH, dayFont, palette.text, 1)
			}
		}
	}
}

func calendarDayColor(cell calendarCell, palette widgetPalette) fenceColor {
	if cell.Today {
		return palette.accentText
	}
	return palette.text
}

// drawWeatherWidget：顶部一行城市 + 天气文字，下面左边大号气温、右边今天 / 明天的最高最低（降水概率），最下面一行更新时间。
func (c *fenceCanvas) drawWeatherWidget(widget FenceWidget, request fenceLayerRequest, palette widgetPalette, fonts widgetFonts) {
	scale := request.scale
	padX := widgetPx(14, scale)
	inner := widget.W - 2*padX
	snapshot := request.weather
	if snapshot == nil {
		c.drawText("天气", widget.X+padX, widget.Y+widgetPx(8, scale), inner, widgetPx(20, scale), c.fontFor(fonts, widgetPx(12, scale), 600), palette.text, 0)
		c.drawText("还没有取到天气", widget.X+padX, widget.Y+widget.H/2-widgetPx(8, scale), inner, widgetPx(20, scale), c.fontFor(fonts, widgetPx(12, scale), 400), palette.muted, 1)
		return
	}
	city := snapshot.City
	if city == "" {
		city = "天气"
	}
	headPx := widgetPx(12, scale)
	headY := widget.Y + widgetPx(8, scale)
	c.drawText(city+" · "+weatherText(snapshot.Current.Code), widget.X+padX, headY, inner, headPx+widgetPx(6, scale), c.fontFor(fonts, headPx, 600), palette.text, 0)
	if snapshot.Stale {
		c.drawText("旧数据", widget.X+padX, headY, inner, headPx+widgetPx(6, scale), c.fontFor(fonts, headPx-widgetPx(2, scale), 400), palette.muted, 2)
	}

	tempPx := widgetPx(float64(widget.H)/5.2, scale)
	if tempPx > widgetPx(44, scale) {
		tempPx = widgetPx(44, scale)
	}
	tempY := headY + headPx + widgetPx(14, scale)
	c.drawText(weatherTempText(snapshot.Current.Temperature), widget.X+padX-widgetPx(2, scale), tempY, inner, tempPx+widgetPx(8, scale), c.fontFor(fonts, tempPx, 700), palette.text, 0)

	// 今天 / 明天：两行小的，摆在温度右边靠下的位置。
	rowPx := widgetPx(11, scale)
	rowH := rowPx + widgetPx(8, scale)
	rowsY := tempY + tempPx - rowH*2 + widgetPx(4, scale)
	if rowsY < tempY {
		rowsY = tempY
	}
	c.drawText(weatherLine("今天", snapshot.Today), widget.X+padX, rowsY, inner, rowH, c.fontFor(fonts, rowPx, 400), palette.text, 2)
	c.drawText(weatherLine("明天", snapshot.Tomorrow), widget.X+padX, rowsY+rowH, inner, rowH, c.fontFor(fonts, rowPx, 400), palette.muted, 2)

	// 最下面一行：体感温度 · 湿度 · 风速 · 取的时候。
	footPx := widgetPx(10, scale)
	foot := fmt.Sprintf("体感 %.0f°  湿度 %d%%  风 %.0f km/h", snapshot.Current.Apparent, snapshot.Current.Humidity, snapshot.Current.WindSpeed)
	footY := widget.Y + widget.H - footPx - widgetPx(10, scale)
	if footY < tempY+tempPx {
		footY = rowsY + rowH*2 + widgetPx(2, scale)
		if footY+footPx > widget.Y+widget.H {
			return
		}
	}
	c.drawText(foot, widget.X+padX, footY, inner, footPx+widgetPx(6, scale), c.fontFor(fonts, footPx, 400), palette.muted, 0)
}

// fontFor 是这一帧里某个字号字重的字体：缓存里没有就现建（画这一帧的字体集合）。
func (c *fenceCanvas) fontFor(fonts widgetFonts, px int, weight int) uintptr {
	if fonts == nil {
		return 0
	}
	if font := fonts[widgetFontKey{px: px, weight: weight}]; font != 0 {
		return font
	}
	return 0
}

// disc 在画布上画一个实心圆（今天的那颗圆点）。
func (c *fenceCanvas) disc(cx, cy, r int, color fenceColor) {
	if r <= 0 {
		return
	}
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= r*r {
				c.put(x, y, color)
			}
		}
	}
}

// weatherLine 把天气写成一行：城市 · 天气文字 · 气温范围 · 降水概率。
func weatherLine(label string, day weatherDay) string {
	line := fmt.Sprintf("%s %s %s %.0f/%.0f°", label, day.Weekday, weatherText(day.Code), day.High, day.Low)
	if day.Rain > 0 {
		line += fmt.Sprintf(" %d%%", day.Rain)
	}
	return line
}

func weatherTempText(value float64) string {
	return strings.TrimSpace(fmt.Sprintf("%.0f", value)) + "°"
}
