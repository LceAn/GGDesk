package main

import (
	"image"
	"image/color"
	"math"
)

// 几条系统命令在系统资源里找不到贴切的图标（深色 / 浅色模式、切换深浅色），自己用几何图形画：
// 月牙、太阳、半明半暗的对比度符号。画在 256px 的透明底上，交给和别的图标同一条管线缩放。
//
// 形状都按 0~100 的坐标写；每个像素取 4×4 个采样点求平均，边缘是平滑的。纯计算、不依赖系统，哪个平台都能画。

// glyphSize 是画布边长（像素）。
const glyphSize = 256

// glyphSamples 是每个像素在每个方向上的采样点数。
const glyphSamples = 4

// glyphShape 是一个形状：给出坐标点处的颜色，不在形状里时返回 false。
type glyphShape func(x, y float64) (color.RGBA, bool)

// commandGlyphs 是认得的图形名字。
var commandGlyphs = map[string]func() *image.RGBA{
	"moon":     drawMoonGlyph,
	"sun":      drawSunGlyph,
	"contrast": drawContrastGlyph,
}

// hasCommandGlyph 判断一个名字有没有对应的图形。
func hasCommandGlyph(name string) bool {
	_, ok := commandGlyphs[name]
	return ok
}

// commandGlyphImage 画出一个图形（256px 的原图）；名字不认识时返回 nil。
func commandGlyphImage(name string) *image.RGBA {
	if draw, ok := commandGlyphs[name]; ok {
		return draw()
	}
	return nil
}

func drawMoonGlyph() *image.RGBA {
	indigo := color.RGBA{0x5B, 0x6E, 0xD6, 255}
	amber := color.RGBA{0xF2, 0xB8, 0x4B, 255}
	// 月牙：一个圆挖掉右上角偏出去的另一个圆；旁边两颗小星星落在挖掉的那一块里。
	moon := glyphSubtract(glyphDisc(52, 52, 36, indigo), glyphInsideDisc(68, 38, 30))
	return rasterizeGlyph(glyphLayer(
		moon,
		glyphDisc(74, 36, 4, amber),
		glyphDisc(82, 54, 2.5, amber),
	))
}

func drawSunGlyph() *image.RGBA {
	amber := color.RGBA{0xF2, 0xA3, 0x3A, 255}
	layers := []glyphShape{glyphDisc(50, 50, 21, amber)}
	for i := 0; i < 8; i++ {
		angle := float64(i) * math.Pi / 4
		cos, sin := math.Cos(angle), math.Sin(angle)
		layers = append(layers, glyphSegment(50+31*cos, 50+31*sin, 50+43*cos, 50+43*sin, 7, amber))
	}
	return rasterizeGlyph(glyphLayer(layers...))
}

func drawContrastGlyph() *image.RGBA {
	ring := color.RGBA{0x3B, 0x5B, 0xDB, 255} // 蓝色外圈：深色和浅色的背景上都看得见
	dark := color.RGBA{0x27, 0x2C, 0x40, 255}
	white := color.RGBA{0xFF, 0xFF, 0xFF, 255}
	return rasterizeGlyph(glyphLayer(
		glyphDisc(50, 50, 41, ring),
		glyphHalf(glyphDisc(50, 50, 33, white), func(x, y float64) bool { return x >= 50 }),
		glyphHalf(glyphDisc(50, 50, 33, dark), func(x, y float64) bool { return x < 50 }),
	))
}

// rasterizeGlyph 把形状画到画布上：每个像素取 samples×samples 个点求平均。
func rasterizeGlyph(shape glyphShape) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, glyphSize, glyphSize))
	unit := 100 / float64(glyphSize)
	total := float64(glyphSamples * glyphSamples)
	for py := 0; py < glyphSize; py++ {
		for px := 0; px < glyphSize; px++ {
			// 按 alpha 加权累加颜色分量（相当于预乘后再平均）。
			var r, g, b, a float64
			for sy := 0; sy < glyphSamples; sy++ {
				for sx := 0; sx < glyphSamples; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/glyphSamples) * unit
					y := (float64(py) + (float64(sy)+0.5)/glyphSamples) * unit
					col, ok := shape(x, y)
					if !ok {
						continue
					}
					weight := float64(col.A) / 255
					r += float64(col.R) * weight
					g += float64(col.G) * weight
					b += float64(col.B) * weight
					a += weight
				}
			}
			if a == 0 {
				continue
			}
			img.SetRGBA(px, py, color.RGBA{
				R: uint8(math.Round(r / a)),
				G: uint8(math.Round(g / a)),
				B: uint8(math.Round(b / a)),
				A: uint8(math.Round(255 * a / total)),
			})
		}
	}
	return img
}

func glyphInsideDisc(cx, cy, r float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
	}
}

func glyphDisc(cx, cy, r float64, col color.RGBA) glyphShape {
	inside := glyphInsideDisc(cx, cy, r)
	return func(x, y float64) (color.RGBA, bool) {
		return col, inside(x, y)
	}
}

// glyphSegment 是两端圆头的粗线段。
func glyphSegment(ax, ay, bx, by, width float64, col color.RGBA) glyphShape {
	return func(x, y float64) (color.RGBA, bool) {
		return col, glyphDistanceToSegment(x, y, ax, ay, bx, by) <= width/2
	}
}

// glyphDistanceToSegment 返回点到线段的距离。
func glyphDistanceToSegment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	length := dx*dx + dy*dy
	if length == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / length
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// glyphSubtract 从形状里挖掉一块。
func glyphSubtract(shape glyphShape, cut func(x, y float64) bool) glyphShape {
	return func(x, y float64) (color.RGBA, bool) {
		if cut(x, y) {
			return color.RGBA{}, false
		}
		return shape(x, y)
	}
}

// glyphHalf 只保留形状里满足 keep 的那一半。
func glyphHalf(shape glyphShape, keep func(x, y float64) bool) glyphShape {
	return func(x, y float64) (color.RGBA, bool) {
		if !keep(x, y) {
			return color.RGBA{}, false
		}
		return shape(x, y)
	}
}

// glyphLayer 把几个形状叠起来：后面的盖在前面之上。
func glyphLayer(layers ...glyphShape) glyphShape {
	return func(x, y float64) (color.RGBA, bool) {
		for i := len(layers) - 1; i >= 0; i-- {
			if col, ok := layers[i](x, y); ok {
				return col, true
			}
		}
		return color.RGBA{}, false
	}
}
