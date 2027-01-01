//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"testing"
)

func TestEdgeBarOffscreenIcons(t *testing.T) {
	// 只在进程内位图上绘制，不创建 HWND，不访问鼠标、桌面或真实图标。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	img.SetRGBA(12, 12, color.RGBA{R: 230, G: 125, B: 25, A: 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes())
	icon := edgeDecodeIcon(data, 24)
	if icon == nil || edgeDecodeIcon("not an image", 24) != nil {
		t.Fatal("icon decoding")
	}

	c := defaultEdgeBarSettings()
	items := []edgeItem{{id: 1, name: "测试 & A"}, {id: 2, name: "B"}}
	l, _ := edgePlacement(rectValue{0, 0, 900, 900}, "left", 350, len(items), 1)
	list := edgeList{edgeLayout: l, count: 2, hover: 0, pressed: edgeNoHit}
	var backgrounds [2][3]byte
	for i, dark := range []bool{false, true} {
		var v edgeView
		if err := v.prepare(l, c, edgeResult{items: items, dark: dark}); err != nil {
			t.Fatal(err)
		}
		v.icons = map[int64]*image.RGBA{1: icon}
		v.render(list, items)
		pixel := func(x, y int) [3]byte {
			n := (y*v.canvas.width + x) * 4
			return [3]byte(v.canvas.bits[n : n+3])
		}
		y := l.header + l.row/2
		center, clear, bg := pixel(25, y), pixel(16, y), pixel(150, y)
		backgrounds[i] = bg
		corner, other := pixel(0, 0), pixel(150, y+l.row)
		v.close()
		if center != [3]byte{25, 125, 230} || clear != bg || bg == other || corner != [3]byte{255, 0, 255} {
			t.Fatalf("dark=%v icon=%v transparent=%v hover=%v other=%v corner=%v", dark, center, clear, bg, other, corner)
		}
		if v.canvas != nil || v.fonts.fonts != nil {
			t.Fatal("canvas not released")
		}
	}
	if backgrounds[0] == backgrounds[1] {
		t.Fatal("theme did not change")
	}
}

func TestEdgeBarRetiresIconPage(t *testing.T) {
	old := make(chan edgeIcon, 1)
	ctx, cancel := context.WithCancel(t.Context())
	v := edgeView{icons: map[int64]*image.RGBA{1: {}, 2: {}}, results: old, cancel: cancel}
	v.request(t.Context(), nil, []edgeItem{{id: 2}}, 24)
	old <- edgeIcon{id: 1}
	if ctx.Err() == nil || v.collect() || len(v.icons) != 1 || v.icons[2] == nil {
		t.Fatal("retired icon batch affected new page")
	}
}
