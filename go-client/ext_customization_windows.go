package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func readShortcutArtwork(path string) (string, error) {
	fail := errors.New("请选择有效的 PNG、JPG 或 ICO 文件（不超过 12 MB，最长边 4096 像素）")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 12<<20 {
		return "", fail
	}
	var img *image.RGBA
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ico":
		img = bestIconResource(path, 0)
	case ".png", ".jpeg", ".jpg":
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, 12<<20))
		if err != nil {
			return "", err
		}
		conf, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || conf.Width > 4096 || conf.Height > 4096 {
			return "", fail
		}
		im, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return "", fail
		}
		img = imageToRGBA(im)
	}
	if img == nil || !imageHasInk(img) {
		return "", fail
	}
	return pngDataURL(scaleIconTo(img, 128))
}

func (a *App) refreshStyledTiles() {
	a.styleRevision.Add(1)
	if a.ctx != nil && a.fence != nil && a.fence.hasTiles() {
		go a.fence.refresh()
	}
}
