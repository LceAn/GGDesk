//go:build windows

package main

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Only the Windows wallpaper cache is sampled. No screen capture is needed,
// and no foreground pixels can end up on a tile.
type glassPaper struct {
	pixels                          []fenceColor
	width, height, screenW, screenH int
}

type paperStamp struct {
	path          string
	size          int64
	modified      int64
	width, height int
	stretch       bool
}

type paperUpdate struct {
	stamp paperStamp
	paper *glassPaper
}

type desktopGlass struct {
	paperUpdate
	loading   <-chan paperUpdate
	nextCheck time.Time
}

func wallpaperStamp() paperStamp {
	// A single TranscodedWallpaper does not describe per-monitor pictures.
	n, _, _ := procGetSystemMetrics.Call(80) // SM_CMONITORS
	if n != 1 {
		return paperStamp{}
	}
	width, _, _ := procGetSystemMetrics.Call(0)
	height, _, _ := procGetSystemMetrics.Call(1)
	dir, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return paperStamp{}
	}
	desktop, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.QUERY_VALUE)
	if err != nil {
		return paperStamp{}
	}
	defer desktop.Close()
	path, _, _ := desktop.GetStringValue("WallPaper")
	style, _, _ := desktop.GetStringValue("WallpaperStyle")
	tile, _, _ := desktop.GetStringValue("TileWallpaper")
	// A centered, tiled or letterboxed image would not match the cover projection.
	if path == "" || tile == "1" || (style != "10" && style != "22" && style != "2") {
		return paperStamp{}
	}
	file := filepath.Join(dir, "Microsoft", "Windows", "Themes", "TranscodedWallpaper")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPaperBytes || info.Size() == 0 {
		return paperStamp{}
	}
	return paperStamp{file, info.Size(), info.ModTime().UnixNano(), int(width), int(height), style == "2"}
}

const maxPaperBytes = 32 << 20

func loadPaper(stamp paperStamp) *glassPaper {
	if stamp.path == "" || stamp.width < 1 || stamp.height < 1 {
		return nil
	}
	f, err := os.Open(stamp.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	reader := io.NewSectionReader(f, 0, maxPaperBytes)
	config, kind, err := image.DecodeConfig(reader)
	if err != nil || (kind != "jpeg" && kind != "png") || config.Width < 1 || config.Height < 1 ||
		config.Width > 16384 || config.Height > 16384 || int64(config.Width)*int64(config.Height) > 36_000_000 {
		return nil
	}
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	source, _, err := image.Decode(reader)
	if err != nil {
		return nil
	}
	return softenPaper(source, stamp.width, stamp.height, stamp.stretch)
}

// The window thread only swaps immutable thumbnails. File I/O and decoding
// happen in one worker; a closed desktop layer never waits on it.
func (g *desktopGlass) poll(now time.Time) bool {
	if g.loading != nil {
		select {
		case update := <-g.loading:
			changed := g.paper != update.paper
			g.paperUpdate = update
			g.loading = nil
			return changed
		default:
			return false
		}
	}
	if now.Before(g.nextCheck) {
		return false
	}
	ch := make(chan paperUpdate, 1)
	g.loading = ch
	g.nextCheck = now.Add(15 * time.Second)
	go func(previous paperUpdate) {
		stamp := wallpaperStamp()
		if stamp != previous.stamp {
			previous = paperUpdate{stamp, loadPaper(stamp)}
		}
		ch <- previous
	}(g.paperUpdate)
	return false
}

// Project once in desktop coordinates. Two separable box passes soften the
// thumbnail so tile moves only need a small number of bilinear samples.
func softenPaper(src image.Image, width, height int, stretch bool) *glassPaper {
	bounds := src.Bounds()
	if width < 1 || height < 1 || bounds.Empty() {
		return nil
	}
	factor := max(3., float64(max(width, height))/720)
	w, h := max(1, int(float64(width)/factor)), max(1, int(float64(height)/factor))
	scaleX, scaleY := float64(bounds.Dx())/float64(width), float64(bounds.Dy())/float64(height)
	if !stretch {
		scaleX, scaleY = min(scaleX, scaleY), min(scaleX, scaleY)
	}
	stepX, stepY := scaleX*float64(width)/float64(w), scaleY*float64(height)/float64(h)
	left, top := (float64(bounds.Dx())-stepX*float64(w))/2, (float64(bounds.Dy())-stepY*float64(h))/2
	p := &glassPaper{make([]fenceColor, w*h), w, h, width, height}
	for y := 0; y < h; y++ {
		sy := bounds.Min.Y + int(top+(float64(y)+.5)*stepY)
		for x := 0; x < w; x++ {
			sx := bounds.Min.X + int(left+(float64(x)+.5)*stepX)
			r, g, b, _ := src.At(sx, sy).RGBA()
			p.pixels[y*w+x] = fenceColor{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		}
	}
	tmp := make([]fenceColor, w*h)
	for pass := 0; pass < 2; pass++ {
		blurRows(p.pixels, tmp, w, h)
		blurRows(tmp, p.pixels, h, w)
	}
	return p
}

// A 7-pixel moving window, transposed on output for the vertical pass.
func blurRows(src, dst []fenceColor, width, height int) {
	for y := 0; y < height; y++ {
		row := src[y*width : (y+1)*width]
		r, g, b := 0, 0, 0
		for i := -3; i <= 3; i++ {
			c := row[min(width-1, max(i, 0))]
			r += int(c.r)
			g += int(c.g)
			b += int(c.b)
		}
		for x := 0; x < width; x++ {
			dst[x*height+y] = fenceColor{uint8((r + 3) / 7), uint8((g + 3) / 7), uint8((b + 3) / 7)}
			a, z := row[max(x-3, 0)], row[min(x+4, width-1)]
			r += int(z.r) - int(a.r)
			g += int(z.g) - int(a.g)
			b += int(z.b) - int(a.b)
		}
	}
}

func (p *glassPaper) sample(x, y float64) fenceColor {
	x = min(float64(p.width-1), max(0., x*float64(p.width)/float64(p.screenW)-.5))
	y = min(float64(p.height-1), max(0., y*float64(p.height)/float64(p.screenH)-.5))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, p.width-1), min(y0+1, p.height-1)
	u, v := x-float64(x0), y-float64(y0)
	top := p.pixels[y0*p.width+x0].mix(p.pixels[y0*p.width+x1], u)
	bottom := p.pixels[y1*p.width+x0].mix(p.pixels[y1*p.width+x1], u)
	return top.mix(bottom, v)
}

// drawGlass keeps the keyed corners untouched. Rays bend most strongly in a
// narrow band near the edge; the middle stays quiet behind text and icons.
func (p *widgetSurface) drawGlass(paper *glassPaper, left, top int) {
	if paper == nil || left < 0 || top < 0 || left+p.W > paper.screenW || top+p.H > paper.screenH {
		p.drawBacking()
		return
	}
	mid := paper.sample(float64(left+p.W/2), float64(top+p.H/2))
	light := 0
	for y := 1; y < 6; y++ {
		for x := 1; x < 6; x++ {
			c := paper.sample(float64(left+x*p.W/6), float64(top+y*p.H/6))
			light += (int(c.r)*54 + int(c.g)*183 + int(c.b)*19) >> 8
		}
	}
	dark := light < 25*125
	p.widgetPalette = widgetPaletteFor(dark)
	white, shade := fenceColor{255, 255, 255}, fenceColor{19, 23, 30}
	tint := white
	if dark {
		tint = shade
		p.muted = fenceColor{222, 231, 243}
		p.accent = fenceColor{163, 209, 255}
	} else {
		p.text = fenceColor{30, 32, 37}
		p.muted = fenceColor{59, 65, 75}
		p.accent = fenceColor{12, 81, 178}
	}
	p.body = mid.mix(tint, .4)
	p.face = p.body.mix(tint, .3)
	p.divider = p.body.mix(p.text, .16)
	radius := float64(min(p.px(22), p.W/2, p.H/2))
	rim := float64(p.px(10))
	for y := 0; y < p.H; y++ {
		py := float64(y) + .5
		dy := py - min(float64(p.H)-radius, max(radius, py))
		fy := py / float64(p.H)
		for x := 0; x < p.W; x++ {
			px := float64(x) + .5
			dx := px - min(float64(p.W)-radius, max(radius, px))
			distance, nx, ny := radius, 0., 0.
			if dx != 0 || dy != 0 {
				length := math.Sqrt(dx*dx + dy*dy)
				distance = radius - length
				if distance < 0 {
					continue
				}
				nx, ny = dx/length, dy/length
			}
			bend := max(0., 1-distance/rim)
			offset := bend * bend * rim * .93
			raw := paper.sample(float64(left)+px-nx*offset, float64(top)+py-ny*offset)
			// Increase tint locally where the wallpaper would obscure the ink.
			luma := (float64(raw.r)*.2126 + float64(raw.g)*.7152 + float64(raw.b)*.0722) / 255
			if !dark {
				luma = 1 - luma
			}
			base := raw.mix(tint, .24+max(0., luma-.25)*.56+.07*(1-fy))
			if distance < rim {
				spec := .5 - .22*nx - .26*ny
				base = base.mix(shade, .16*bend*(1-spec))
				base = base.mix(white, .24*bend*bend*spec)
				if distance < max(1., p.scale*1.1) {
					base = base.mix(white, .23+.68*spec)
				}
			}
			p.put(p.X+x, p.Y+y, base)
		}
	}
}
