//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"slices"
	"strings"
	"sync/atomic"
)

var tileIconWorkers = make(chan struct{}, 2)
var procTilePostMessage = user32.NewProc("PostMessageW")

// 只保留可见页的五张小图。旧请求完成后只通知重绘，不把过时的图标写进新一页。
type tileIconBatch struct {
	page      []panelItem
	size      int
	images    [tileRows]*image.RGBA
	ready     atomic.Bool
	cancelled atomic.Bool
}

func (t *desktopTile) requestIcons(page []panelItem, size int) {
	if t.icons != nil {
		if t.icons.size == size && slices.Equal(t.icons.page, page) {
			return
		}
		t.icons.cancelled.Store(true)
		t.icons = nil
	}
	load := t.request.icon
	if size < 1 || load == nil || len(page) == 0 || page[0].ShortcutID == 0 {
		return
	}
	batch := &tileIconBatch{page: slices.Clone(page), size: size}
	t.icons = batch
	hwnd := t.hwnd
	go func() {
		tileIconWorkers <- struct{}{}
		defer func() { <-tileIconWorkers }()
		for i, item := range batch.page {
			if batch.cancelled.Load() {
				return
			}
			batch.images[i] = decodeTileIcon(load(item), size)
		}
		batch.ready.Store(true)
		if !batch.cancelled.Load() && hwnd != 0 {
			procTilePostMessage.Call(hwnd, tileIconsReady, 0, 0)
		}
	}()
}

func decodeTileIcon(data string, size int) *image.RGBA {
	body, ok := strings.CutPrefix(data, "data:image/png;base64,")
	if !ok || len(body) > 2<<20 || size < 1 || size > 512 {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil
	}
	header, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || header.Width > 1024 || header.Height > 1024 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return scaleIconTo(imageToRGBA(img), size)
}

func (t *desktopTile) paintIcon(index, x, y int) bool {
	if t.icons == nil || !t.icons.ready.Load() {
		return false
	}
	img := t.icons.images[index]
	if img == nil || x < 0 || y < 0 || x+img.Rect.Dx() > t.canvas.width || y+img.Rect.Dy() > t.canvas.height {
		return false
	}
	// RGBA 已预乘，GDI 位图按 BGRA 存储；直接与当前玻璃底色混合。
	for row := 0; row < img.Rect.Dy(); row++ {
		for col := 0; col < img.Rect.Dx(); col++ {
			p := img.RGBAAt(col, row)
			i := ((y+row)*t.canvas.width + x + col) * 4
			b := t.canvas.bits[i : i+3]
			rem := uint16(255 - p.A)
			b[0] = p.B + uint8(rem*uint16(b[0])/255)
			b[1] = p.G + uint8(rem*uint16(b[1])/255)
			b[2] = p.R + uint8(rem*uint16(b[2])/255)
		}
	}
	return true
}
