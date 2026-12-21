package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// glyphBounds 返回图形内容的外框和画了颜色的像素数（含半透明）。
func glyphBounds(img *image.RGBA) (minX, minY, maxX, maxY, painted int) {
	bounds := img.Bounds()
	minX, minY, maxX, maxY = bounds.Dx(), bounds.Dy(), -1, -1
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha == 0 {
				continue
			}
			painted++
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	return minX, minY, maxX, maxY, painted
}

// glyphNames 是库里画出来的全部图形。
var glyphNames = []string{"moon", "sun", "contrast"}

// 三个图形都画得出来：透明底上有一大块内容，居中、占住画布的一大半但不顶到边，边缘是平滑的，互相不一样。
func TestCommandGlyphsRender(t *testing.T) {
	images := map[string]*image.RGBA{}
	for _, name := range glyphNames {
		if !hasCommandGlyph(name) {
			t.Fatalf("%s 不认识", name)
		}
		img := commandGlyphImage(name)
		if img == nil || img.Bounds() != image.Rect(0, 0, glyphSize, glyphSize) {
			t.Fatalf("%s 没有画出来：%v", name, img)
		}
		minX, minY, maxX, maxY, painted := glyphBounds(img)
		if painted == 0 {
			t.Fatalf("%s 是一张空图", name)
		}
		width, height := maxX-minX+1, maxY-minY+1
		if width < glyphSize*60/100 || width > glyphSize*95/100 || height < glyphSize*60/100 || height > glyphSize*95/100 {
			t.Fatalf("%s 的内容占 %d×%d（画布 %d），want 画布的 60%%~95%%", name, width, height, glyphSize)
		}
		// 居中：外框的中心离画布中心不超过 3%。
		center := float64(glyphSize-1) / 2
		if math.Abs(float64(minX+maxX)/2-center) > glyphSize*0.03 || math.Abs(float64(minY+maxY)/2-center) > glyphSize*0.03 {
			t.Fatalf("%s 没有居中（外框 %d,%d–%d,%d）", name, minX, minY, maxX, maxY)
		}
		if share := float64(painted) / float64(glyphSize*glyphSize); share < 0.08 || share > 0.7 {
			t.Fatalf("%s 的内容占 %.0f%%，want 8%%~70%%", name, share*100)
		}
		// 边缘平滑：全不透明和半透明的像素都要有，而且半透明的不能比不透明的还多。
		full, partial := 0, 0
		for i := 3; i < len(img.Pix); i += 4 {
			switch img.Pix[i] {
			case 255:
				full++
			case 0:
			default:
				partial++
			}
		}
		if full == 0 || partial == 0 || partial > full/3 {
			t.Fatalf("%s：不透明 %d、半透明 %d，应当以不透明为主、边缘带一圈过渡", name, full, partial)
		}
		images[name] = img
	}
	if commandGlyphImage("nope") != nil || hasCommandGlyph("nope") {
		t.Fatal("不认识的名字不该画出东西")
	}
	for _, pair := range [][2]string{{"moon", "sun"}, {"moon", "contrast"}, {"sun", "contrast"}} {
		different := 0
		for i := range images[pair[0]].Pix {
			if images[pair[0]].Pix[i] != images[pair[1]].Pix[i] {
				different++
			}
		}
		if different < glyphSize*glyphSize/20 {
			t.Fatalf("%s 和 %s 几乎一样", pair[0], pair[1])
		}
	}
	// 颜色：月牙偏蓝、太阳偏橙、对比度符号一半深一半白。
	for name, check := range map[string]func(r, g, b uint32) bool{
		"moon":     func(r, g, b uint32) bool { return b > r+40 && b > g+40 },
		"sun":      func(r, g, b uint32) bool { return r > b+100 && g > b+40 },
		"contrast": func(r, g, b uint32) bool { return b > r+40 }, // 蓝色外圈占了大头
	} {
		var r, g, b, n uint32
		for y := 0; y < glyphSize; y++ {
			for x := 0; x < glyphSize; x++ {
				pr, pg, pb, a := images[name].At(x, y).RGBA()
				if a != 0xffff {
					continue
				}
				r, g, b, n = r+pr>>8, g+pg>>8, b+pb>>8, n+1
			}
		}
		if n == 0 || !check(r/n, g/n, b/n) {
			t.Fatalf("%s 的平均色是 rgb(%d,%d,%d)（%d 个像素），不对", name, r/max(n, 1), g/max(n, 1), b/max(n, 1), n)
		}
	}
	// 对比度符号：左半深、右半白。
	dark, light := images["contrast"].At(glyphSize*35/100, glyphSize/2).(color.RGBA), images["contrast"].At(glyphSize*65/100, glyphSize/2).(color.RGBA)
	if dark.A != 255 || light.A != 255 || dark.R > 80 || light.R < 200 || light.R != light.G || light.R != light.B {
		t.Fatalf("对比度符号的左右两半 = %+v / %+v, want 深 / 白", dark, light)
	}
	// 设了 GGDESK_GLYPH_DIR 就把原图写出来，给人看一眼实际效果。
	if dir := os.Getenv("GGDESK_GLYPH_DIR"); dir != "" {
		for name, img := range images {
			file, err := os.Create(filepath.Join(dir, "glyph-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, img); err != nil {
				t.Fatal(err)
			}
			file.Close()
		}
	}
}
