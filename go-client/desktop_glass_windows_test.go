//go:build windows

package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestGlassPaperPositionContrastAndColorKey(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			c := color.RGBA{235, 174, 109, 255}
			if x > 320 {
				c = color.RGBA{13, 45, 56, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	paper := softenPaper(src, 640, 360, false)
	if paper == nil || paper.width > 720 {
		t.Fatal("invalid paper")
	}
	if c := paper.sample(0, 0); c != (fenceColor{235, 174, 109}) {
		t.Fatalf("top-left: %v", c)
	}
	if c := paper.sample(640, 360); c != (fenceColor{13, 45, 56}) {
		t.Fatalf("bottom-right: %v", c)
	}
	if c := paper.sample(320, 170); c.r <= 13 || c.r >= 235 {
		t.Fatal("abrupt transition not blurred")
	}
	w := FenceWidget{Kind: "clock", Style: "glass", W: 228, H: 128}
	canvas := &fenceCanvas{width: w.W, height: w.H, bits: make([]byte, w.W*w.H*4)}
	var before fenceColor
	for i, x := range []int{20, 380} {
		canvas.clear()
		p := widgetSurface{canvas, w, widgetPaletteFor(false), nil, 1}
		p.drawGlass(paper, x, 100)
		if (p.text.r > 200) != (i == 1) {
			t.Fatalf("incorrect foreground on pane %d: %v", i, p.text)
		}
		if p.body == before {
			t.Fatal("moving pane did not change paper sample")
		}
		before = p.body
		for _, xy := range [][2]int{{0, 0}, {w.W - 1, 0}, {0, w.H - 1}, {w.W - 1, w.H - 1}} {
			pos := (xy[1]*w.W + xy[0]) * 4
			b := canvas.bits[pos : pos+3]
			if b[0] != 255 || b[1] != 0 || b[2] != 255 {
				t.Fatalf("color key at %v: %v", xy, b)
			}
		}
		if canvas.bits[(w.H/2*w.W+w.W/2)*4+1] == 0 {
			t.Fatal("pane body is empty")
		}
	}
}

func TestGlassPaperInputLimits(t *testing.T) {
	if softenPaper(image.NewRGBA(image.Rect(0, 0, 1, 1)), 0, 0, false) != nil {
		t.Fatal("empty screen")
	}
	p := softenPaper(image.NewRGBA(image.Rect(0, 0, 1, 1)), 1, 1, true)
	if p == nil || p.sample(10, -10) != (fenceColor{}) {
		t.Fatal("unsupported tiny picture")
	}
	path := filepath.Join(t.TempDir(), "TranscodedWallpaper")
	if err := os.WriteFile(path, []byte("not an image"), 0600); err != nil {
		t.Fatal(err)
	}
	if loadPaper(paperStamp{path: path, width: 1024, height: 768}) != nil {
		t.Fatal("accepted malformed input")
	}
}

// Exercise native color keys and transparency without depending on bundled art.
func TestGlassWidgetCanvas(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	layer := &fenceLayerService{}
	defer layer.teardown()
	const width, height = 1024, 600
	for _, variant := range []string{"light", "night"} {
		base := color.RGBA{222, 228, 235, 255}
		if variant == "night" {
			base = color.RGBA{28, 33, 41, 255}
		}
		src := image.NewRGBA(image.Rect(0, 0, width, height))
		draw.Draw(src, src.Bounds(), image.NewUniform(base), image.Point{}, draw.Src)
		paper := softenPaper(src, width, height, false)
		var scene *image.RGBA
		out := os.Getenv("GGDESK_GLASS_SCREENSHOTS")
		if out != "" {
			scene = src
		}
		req := fenceLayerRequest{scale: 1, now: time.Date(2026, 12, 31, 16, 28, 0, 0, time.Local),
			weather:   &WeatherSnapshot{City: "杭州", UpdatedAt: "16:20", Current: weatherNow{Temperature: 21, Apparent: 22, Humidity: 56, WindSpeed: 9, Code: 2}, Today: weatherDay{Code: 2, High: 23, Low: 12, Weekday: "四"}, Tomorrow: weatherDay{Code: 61, High: 21, Low: 14, Rain: 60, Weekday: "五"}},
			bluetooth: &BluetoothSnapshot{Devices: []BluetoothDevice{{Name: "Studio Buds", Kind: "headphones", Battery: 84}, {Name: "MX Master 3S", Kind: "mouse", Battery: 62}}},
			items:     map[string][]panelItem{"documents": {{Name: "产品设计手册.pdf"}, {Name: "会议记录.docx"}, {Name: "发布计划.xlsx"}, {Name: "灵感笔记.md"}, {Name: "展览提案.pptx"}}},
		}
		for _, w := range []FenceWidget{
			{Kind: "clock", Title: "时钟", X: 47, Y: 72, W: 296, H: 158},
			{Kind: "weather", Title: "天气", X: 47, Y: 252, W: 296, H: 240},
			{Kind: "calendar", Title: "万年历", X: 365, Y: 72, W: 294, H: 246},
			{Kind: "bluetooth", Title: "蓝牙电量", X: 365, Y: 340, W: 294, H: 152},
			{Kind: "documents", Title: "文档", X: 681, Y: 72, W: 296, H: 244},
		} {
			w.Style = "glass"
			back, err := newFenceCanvas(w.W, w.H)
			if err != nil {
				t.Fatal(err)
			}
			defer back.close()
			c, err := newFenceCanvas(w.W, w.H)
			if err != nil {
				t.Fatal(err)
			}
			defer c.close()
			back.clear()
			tile := desktopTile{widget: w, layer: layer, canvas: c, backing: back, request: req}
			local := w
			local.X, local.Y = 0, 0
			p := widgetSurface{back, local, widgetPaletteFor(false), layer, 1}
			p.drawGlass(paper, w.X, w.Y)
			copy(c.bits, back.bits)
			p.fenceCanvas = c
			if w.isWidget() {
				p.drawWidget(req, 0)
			} else {
				tile.drawPanel(p)
			}
			procGdiFlush.Call()
			keyTileContent(c, back)
			count := 0
			alpha := float64(finishFor(w.Style, false).opacity) / 255.
			key := fenceColor{255, 0, 255}
			for y := 0; y < w.H; y++ {
				for x := 0; x < w.W; x++ {
					pos := (y*w.W + x) * 4
					b := fenceColor{back.bits[pos+2], back.bits[pos+1], back.bits[pos]}
					fg := fenceColor{c.bits[pos+2], c.bits[pos+1], c.bits[pos]}
					if fg != key {
						count++
					}
					if scene == nil || b == key {
						continue
					}
					if fg == key {
						v := scene.RGBAAt(w.X+x, w.Y+y)
						fg = fenceColor{v.R, v.G, v.B}.mix(b, alpha)
					}
					scene.SetRGBA(w.X+x, w.Y+y, color.RGBA{fg.r, fg.g, fg.b, 255})
				}
			}
			if count < 250 {
				t.Fatalf("missing %s glyphs: %d", w.Kind, count)
			}
			t.Logf("%s %s: %d foreground pixels", variant, w.Kind, count)
		}
		if out != "" {
			f, err := os.Create(filepath.Join(out, "native-"+variant+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, scene)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
