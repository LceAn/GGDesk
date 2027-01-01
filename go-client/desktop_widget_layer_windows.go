//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"
)

// 小组件与文件格子共用同一套原生文本、圆角和图标绘制。
// 每种组件各有自己的排版，字号随格子的缩放走。

// widgetFontKey 是按像素大小、字重分开缓存的字体。weight 是 GDI 的字重（400 常规、600 粗、700 更粗）。
type widgetFontKey struct {
	px     int
	weight int
}

// 按绘制时的实际字号查缓存，避免预先计算的字号与最终布局不一致。
func (s *fenceLayerService) widgetFont(px, weight int) uintptr {
	key := widgetFontKey{px: px, weight: weight}
	if font := s.fonts[key]; font != 0 {
		return font
	}
	if s.fonts == nil {
		s.fonts = map[widgetFontKey]uintptr{}
	}
	face := fenceLayerFont
	if px >= 26 {
		face = "Segoe UI"
	}
	name, _ := syscall.UTF16PtrFromString(face)
	font, _, _ := procCreateFontW.Call(uintptr(int32(-px)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		fenceDefaultChar, 0, 0, fenceAntialiased, fenceVariablePitch, uintptr(unsafe.Pointer(name)))
	s.fonts[key] = font
	return font
}

type widgetPalette struct {
	body, border, text, muted, accent, accentText, divider, face, sky, gold fenceColor
}

func widgetPaletteFor(dark bool) widgetPalette {
	if dark {
		return widgetPalette{
			body: fenceColor{35, 39, 46}, border: fenceColor{80, 87, 98}, text: fenceColor{245, 248, 254},
			muted: fenceColor{181, 193, 209}, accent: fenceColor{144, 190, 255}, accentText: fenceColor{12, 41, 80},
			divider: fenceColor{67, 76, 87}, face: fenceColor{53, 70, 95}, sky: fenceColor{43, 67, 89}, gold: fenceColor{255, 198, 85},
		}
	}
	return widgetPalette{
		body: fenceColor{244, 248, 253}, border: fenceColor{255, 255, 255}, text: fenceColor{25, 39, 60},
		muted: fenceColor{82, 102, 128}, accent: fenceColor{28, 103, 220}, accentText: fenceColor{255, 255, 255},
		divider: fenceColor{211, 222, 236}, face: fenceColor{214, 232, 255}, sky: fenceColor{208, 234, 255}, gold: fenceColor{244, 156, 26},
	}
}

var weekdayFull = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

type widgetSurface struct {
	*fenceCanvas
	FenceWidget
	widgetPalette
	layer *fenceLayerService
	scale float64
}

func (c *fenceCanvas) renderWidgets(request fenceLayerRequest, layer *fenceLayerService) error {
	if request.scale <= 0 {
		request.scale = 1
	}
	if request.now.IsZero() {
		request.now = time.Now()
	}
	for _, widget := range request.widgets {
		if widget.W < widgetMinSize || widget.H < widgetMinSize {
			continue
		}
		p := widgetSurface{c, widget, finishFor(widget.Style, request.dark).palette, layer, request.scale}
		p.drawBacking()
		p.drawWidget(request, 0)
	}
	procGdiFlush.Call()
	return nil
}

func (p widgetSurface) px(n int) int { return max(1, scaled(n, p.scale)) }

func (p widgetSurface) label(text string, x, y, w, h, px, weight int, ink fenceColor, align int) {
	if x < 0 || y < 0 || w <= 0 || h < 8 {
		return
	}
	font := p.layer.widgetFont(max(8, px), weight)
	if p.Style == "clear" {
		for _, d := range [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
			p.drawText(text, p.X+x+d[0], p.Y+y+d[1], min(w, p.W-x), min(h, p.H-y), font, fenceColor{23, 31, 43}, align)
		}
	}
	p.drawText(text, p.X+x, p.Y+y, min(w, p.W-x), min(h, p.H-y), font, ink, align)
}

// align 取 0、1、2 分别对应左、中、右。选回旧字体后，换 DPI 时旧句柄才可以安全释放。
func (c *fenceCanvas) drawText(text string, x, y, w, h int, font uintptr, color fenceColor, align int) bool {
	if font == 0 || text == "" || w <= 0 || h <= 0 {
		return false
	}
	wide, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	old, _, _ := procSelectObject.Call(c.dc, font)
	defer procSelectObject.Call(c.dc, old)
	procSetBkMode.Call(c.dc, fenceBkTransparent)
	procSetTextColor.Call(c.dc, uintptr(color.colorRef()))
	rect := rectValue{left: int32(x), top: int32(y), right: int32(x + w), bottom: int32(y + h)}
	const flags = 0x20 | 0x04 | 0x800 | 0x8000 // SINGLELINE | VCENTER | NOPREFIX | END_ELLIPSIS
	ret, _, _ := procDrawTextW.Call(c.dc, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)-1), uintptr(unsafe.Pointer(&rect)), flags|uintptr(align))
	return ret != 0
}

func (p widgetSurface) drawClock(now time.Time) {
	pad := min(p.px(19), p.W/12)
	inner := p.W - 2*pad
	align := 1
	if p.W >= p.px(210) && p.H >= p.px(88) {
		r := min(p.px(47), p.W/6, p.H/3)
		p.dial(p.X+p.W-pad-r, p.Y+p.H/2, r, now)
		inner -= 2*r + pad/2
		align = 0
	}
	size := min(p.px(55), inner*10/27, p.H/2)
	line := min(p.px(22), p.H/5)
	date := fmt.Sprintf("%d月%d日  %s", now.Month(), now.Day(), weekdayFull[now.Weekday()])
	if p.fixedZone {
		date = p.Title
	}
	lunar := solarToLunar(now)
	showLunar := lunar.Text != "" && p.H >= p.px(102)
	height := size*5/4 + line
	if showLunar {
		height += line
	}
	y := (p.H - height) / 2
	p.label(now.Format("15:04"), pad, y, inner, size*5/4, size, 500, p.text, align)
	y += size * 5 / 4
	p.label(date, pad, y, inner, line, min(p.px(14), inner/9), 600, p.accent, align)
	if showLunar {
		p.label("农历"+lunar.Text, pad, y+line, inner, line, p.px(12), 400, p.muted, align)
	}
}

func (p widgetSurface) dial(cx, cy, r int, now time.Time) {
	p.disc(cx, cy, r+1, p.face.mix(p.text, .10))
	p.disc(cx, cy, r, p.face)
	line := func(hour, from, to, width float64, ink fenceColor) {
		sin, cos := math.Sincos(hour * math.Pi / 6)
		dx, dy := sin*float64(r), -cos*float64(r)
		x, y := float64(cx), float64(cy)
		p.stroke(x+from*dx, y+from*dy, x+to*dx, y+to*dy, width*float64(r), ink)
	}
	for i := 0; i < 12; i++ {
		if i%3 == 0 {
			line(float64(i), .77, .86, .031, p.accent)
		} else {
			line(float64(i), .82, .86, .019, p.muted)
		}
	}
	line(float64(now.Hour())+float64(now.Minute())/60, 0, .43, .055, p.text)
	line(float64(now.Minute())/5, 0, .68, .036, p.accent)
	p.disc(cx, cy, max(2, r/13), p.accent)
}

func (p widgetSurface) drawCalendar(now time.Time) {
	month := calendarFor(now.Year(), now.Month(), now, true)
	pad := min(p.px(14), p.W/16)
	inner := p.W - 2*pad
	head := min(p.px(29), p.H/6)
	top := min(p.px(10), p.H/20)
	year := solarToLunar(now).YearLabel
	right := 0
	if inner >= p.px(158) && year != "" {
		right = p.px(50)
		p.label(year, pad+inner-right, top, right, head, p.px(12), 400, p.muted, 2)
	}
	p.label(now.Format("2006年1月"), pad, top, inner-right, head, min(p.px(16), (inner-right)/7), 600, p.text, 0)
	top += head
	weekH := min(p.px(24), p.H/8)
	rowH := (p.H - top - weekH - min(p.px(10), p.H/20)) / len(month.Weeks)
	if rowH < 10 || inner < 7*11 {
		return
	}
	for col, weekday := range []string{"一", "二", "三", "四", "五", "六", "日"} {
		x := pad + col*inner/7
		w := pad + (col+1)*inner/7 - x
		ink := p.muted
		if col >= 5 {
			ink = p.accent
		}
		p.label(weekday, x, top, w, weekH, min(p.px(11), weekH*2/3), 400, ink, 1)
		for row, week := range month.Weeks {
			cell := week[col]
			if !cell.InMonth {
				continue
			}
			y := top + weekH + row*rowH
			dayH := rowH
			// Reserve the same annotation baseline across a whole week.
			if rowH >= p.px(31) && w >= p.px(21) {
				dayH -= p.px(10)
				if cell.Festival != "" {
					p.label(cell.Festival, x, y+dayH, w, rowH-dayH, p.px(9), 400, p.accent, 1)
				}
			}
			color, weight := p.text, 400
			if col >= 5 || cell.Festival != "" {
				color = p.accent
			}
			if cell.Today {
				r := min(p.px(13), (w-1)/2, (dayH-1)/2)
				p.disc(p.X+x+w/2, p.Y+y+dayH/2, r, p.accent)
				color, weight = p.accentText, 600
			}
			size := min(p.px(14), w*3/5, dayH*3/5)
			p.label(fmt.Sprint(cell.Day), x, y, w, dayH, size, weight, color, 1)
		}
	}
}

// 天气分成城市、实况、两日预报、体感四段。各列独立裁剪，长城市名不挤占温度。
func (p widgetSurface) drawWeather(s *WeatherSnapshot) {
	pad := min(p.px(16), p.W/12, p.H/12)
	inner := p.W - 2*pad
	if s == nil {
		r := min(p.px(31), p.H/5, p.W/5)
		p.weatherSymbol(p.X+p.W/2, p.Y+p.H*2/5, r, 2, true)
		p.label("暂无天气数据", pad, p.H*2/3, inner, p.px(23), p.px(13), 400, p.muted, 1)
		return
	}
	city := s.City
	if city == "" {
		city = "天气"
	}
	stamp := s.UpdatedAt
	if s.Stale {
		stamp = "旧数据"
	}
	head := min(p.px(22), p.H/6)
	stampW := min(p.px(50), inner/3)
	p.label(city, pad, pad, inner-stampW, head, p.px(14), 600, p.text, 0)
	p.label(stamp, pad+inner-stampW, pad, stampW, head, p.px(11), 400, p.muted, 2)
	foot := 0
	if p.H >= p.px(156) {
		foot = p.px(28)
	}
	y := pad + head
	row := min(p.px(32), (p.H-y-pad-foot)/4)
	if row < p.px(17) {
		row = 0
	}
	mid := p.H - y - pad - foot - 2*row
	size := min(p.px(51), mid*3/5, inner/4)
	if s.Current.Temperature < -9 {
		size = min(size, inner*2/9)
	}
	tempW := min(inner*51/100, 2*size)
	icon := min(mid/3, inner/7, p.px(30))
	if icon >= 10 {
		p.weatherSymbol(p.X+p.W-pad-icon, p.Y+y+mid/2, icon, s.Current.Code, s.Current.Day)
	}
	end := inner
	if icon >= 10 {
		end -= icon * 2
	}
	tempW = min(end, tempW)
	p.label(weatherTempText(s.Current.Temperature), pad, y, tempW, mid, size, 500, p.text, 0)
	if end-tempW >= p.px(28) {
		p.label(weatherText(s.Current.Code), pad+tempW, y, end-tempW, mid, min(p.px(13), (end-tempW)/4), 600, p.muted, 0)
	}
	y += mid
	if row > 0 {
		p.panel(p.X+pad, p.Y+y, inner, 1, 0, 0, p.divider, p.divider, p.divider)
		for i, day := range []weatherDay{s.Today, s.Tomorrow} {
			left := min(inner/5, p.px(36))
			right := min(inner/2, p.px(74))
			condition, temps := "", "--"
			if day.Date != "" || day.Weekday != "" {
				condition = weatherText(day.Code)
				if day.Rain > 0 {
					condition += fmt.Sprintf(" %d%%", day.Rain)
				}
				temps = weatherTempText(day.High) + " / " + weatherTempText(day.Low)
			}
			p.label([]string{"今天", "明天"}[i], pad, y, left, row, p.px(12), 600, p.text, 0)
			p.label(condition, pad+left, y, inner-left-right, row, p.px(11), 400, p.muted, 0)
			p.label(temps, pad+inner-right, y, right, row, p.px(12), 600, p.text, 2)
			y += row
		}
	}
	if foot > 0 {
		p.panel(p.X+pad, p.Y+y, inner, 1, 0, 0, p.divider, p.divider, p.divider)
		details := fmt.Sprintf("体感 %s   湿度 %d%%   风 %.0f km/h", weatherTempText(s.Current.Apparent), s.Current.Humidity, s.Current.WindSpeed)
		p.label(details, pad, y+p.px(3), inner, foot, p.px(11), 400, p.muted, 1)
	}
}

// 以同一套圆与线段画天气符号，不依赖系统彩色字体。
func (p widgetSurface) weatherSymbol(cx, cy, r, code int, day bool) {
	unit := float64(r)
	line := func(x, y, x2, y2, width float64, c fenceColor) {
		p.stroke(float64(cx)+x*unit, float64(cy)+y*unit, float64(cx)+x2*unit, float64(cy)+y2*unit, width*unit, c)
	}
	if code <= 2 {
		f, x, y := 1., 0., 0.
		if code != 0 {
			f, x, y = .65, -.32, -.32
		}
		if day {
			for i := 0; i < 8; i++ {
				a, b := math.Sincos(float64(i) * math.Pi / 4)
				line(x+a*.76*f, y+b*.76*f, x+a*.94*f, y+b*.94*f, .06*f, p.gold)
			}
			line(x, y, x, y, .55*f, p.gold)
		} else {
			line(x, y, x, y, .75*f, p.gold)
			line(x+.29*f, y-.23*f, x+.29*f, y-.23*f, .62*f, p.sky)
		}
		if code == 0 {
			return
		}
	}
	cloud := p.accent.mix(p.face, .28)
	y := -.17
	if code < 4 {
		y = .2
	}
	line(-.52, y, .54, y, .34, cloud)
	line(-.06, y-.24, -.06, y-.24, .46, cloud)
	line(.38, y-.13, .38, y-.13, .32, cloud)
	switch {
	case code == 45 || code == 48:
		line(-.61, .46, .61, .46, .065, p.muted)
		line(-.38, .72, .38, .72, .065, p.muted)
	case code >= 95:
		line(.08, .16, -.19, .56, .1, p.gold)
		line(-.19, .56, .18, .56, .1, p.gold)
		line(.18, .56, -.08, .92, .1, p.gold)
	case code >= 51:
		for _, x := range []float64{-.42, 0, .42} {
			if code >= 71 && code <= 77 || code == 85 || code == 86 {
				line(x, .58, x, .58, .105, p.accent)
			} else {
				line(x+.07, .42, x-.07, .77, .068, p.accent)
			}
		}
	}
}

func weatherTempText(value float64) string {
	return fmt.Sprintf("%d°", int(math.Round(value)))
}
