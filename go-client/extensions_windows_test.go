//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExtensionArtworkBounds(t *testing.T) {
	name := filepath.Join(t.TempDir(), "sample.png")
	for _, side := range []int{89, 4097} {
		var buf bytes.Buffer
		src := image.NewRGBA(image.Rect(0, 0, side, 89))
		draw.Draw(src, src.Bounds(), image.NewUniform(color.RGBA{30, 130, 60, 255}), image.Point{}, draw.Src)
		if err := png.Encode(&buf, src); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		icon, err := readShortcutArtwork(name)
		if side > 4096 {
			if err == nil || icon != "" {
				t.Fatal("accepted oversized image")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(icon, "data:image/png;base64,"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 128 || cfg.Height > 128 || cfg.Width != cfg.Height {
			t.Fatal(err, cfg)
		}
	}
}

func TestExtensionEncryptedTestFavorite(t *testing.T) {
	s := clipboardStore{
		path:      filepath.Join(t.TempDir(), "favorites.test"),
		protect:   func(data []byte) ([]byte, error) { return clipboardDPAPI(data, true) },
		unprotect: func(data []byte) ([]byte, error) { return clipboardDPAPI(data, false) },
	}
	const sample = "ggdesk-synthetic-check-2027"
	if _, err := s.save(sample); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(s.path)
	if err != nil || bytes.Contains(out, []byte(sample)) {
		t.Fatal("bad storage", err)
	}
	items, err := s.list()
	if err != nil || len(items) != 1 || items[0].Text != sample {
		t.Fatal("missing test favorite", err)
	}
	if err := s.clear(); err != nil {
		t.Fatal(err)
	}
}

func TestMonitorNativeReadoutAndCanvas(t *testing.T) {
	var samples metricSample
	values := samples.sample(time.Now())
	if values.CPU != -1 || values.Memory < 0 || values.Memory > 100 || values.TotalMB < 1 || values.UsedMB > values.TotalMB || values.Minutes < 0 {
		t.Fatal("No system counters")
	}
	s := &fenceLayerService{}
	defer s.teardown()
	for _, dim := range []int{75, 100, 125} {
		for _, style := range desktopStyles {
			w := FenceWidget{Kind: monitorKey, Template: "metrics", Title: "Monitor", Style: style, W: dim * 3, H: dim * 3 / 2}
			c, err := newFenceCanvas(w.W, w.H)
			if err != nil {
				t.Fatal(err)
			}
			p := widgetSurface{c, w, finishFor(style, false).palette, s, float64(dim) / 100}
			p.drawBacking()
			start := bytes.Clone(c.bits)
			p.drawWidget(fenceLayerRequest{}, 0)
			procGdiFlush.Call()
			if bytes.Equal(c.bits, start) {
				t.Errorf("unpainted %s %d", style, dim)
			}
			c.close()
		}
	}
}
