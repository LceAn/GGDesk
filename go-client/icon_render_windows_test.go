//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func solidRGBA(width, height int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestResampleRGBAPreservesSolidColor(t *testing.T) {
	// 放大后每个像素都应保持原色与不透明；颜色被错误地乘上面积或 alpha 会在这里露馅。
	for _, c := range []color.RGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 200, G: 40, B: 90, A: 255}} {
		scaled := resampleRGBA(solidRGBA(32, 32, c), 48, 48)
		if scaled.Rect.Dx() != 48 || scaled.Rect.Dy() != 48 {
			t.Fatalf("size = %dx%d, want 48x48", scaled.Rect.Dx(), scaled.Rect.Dy())
		}
		for y := 0; y < 48; y++ {
			for x := 0; x < 48; x++ {
				if got := scaled.RGBAAt(x, y); got != c {
					t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, c)
				}
			}
		}
	}
}

func TestResampleRGBATransparentStaysTransparent(t *testing.T) {
	scaled := resampleRGBA(solidRGBA(32, 32, color.RGBA{}), 48, 48)
	for i := 3; i < len(scaled.Pix); i += 4 {
		if scaled.Pix[i] != 0 {
			t.Fatalf("alpha = %d at byte %d, want 0", scaled.Pix[i], i)
		}
	}
}

func TestScaleIconToHandlesLargeDownscale(t *testing.T) {
	src := solidRGBA(256, 256, color.RGBA{G: 128, A: 255})
	scaled := scaleIconTo(src, launcherIconSize)
	if scaled.Rect.Dx() != launcherIconSize || scaled.Rect.Dy() != launcherIconSize {
		t.Fatalf("size = %dx%d, want %dx%d", scaled.Rect.Dx(), scaled.Rect.Dy(), launcherIconSize, launcherIconSize)
	}
	for i := 0; i < len(scaled.Pix); i += 4 {
		if scaled.Pix[i+1] < 126 || scaled.Pix[i+1] > 130 {
			t.Fatalf("green = %d at pixel %d, want ~128", scaled.Pix[i+1], i/4)
		}
	}
	// 同尺寸直接原样返回，不做无谓的重采样。
	if got := scaleIconTo(src, 256); got != src {
		t.Fatal("same-size scale should return the source image")
	}
}

func decodeIconDataURL(t *testing.T, dataURL string) image.Image {
	t.Helper()
	if !strings.HasPrefix(dataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected data URL prefix: %.40q", dataURL)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png decode: %v", err)
	}
	return img
}

// opaqueShare 统计图像里不透明像素的占比（0~1）。
func opaqueShare(img image.Image) float64 {
	bounds := img.Bounds()
	opaque := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a >= 128<<8 {
				opaque++
			}
		}
	}
	return float64(opaque) / float64(bounds.Dx()*bounds.Dy())
}

func TestFileIconToBase64UsesNativeResources(t *testing.T) {
	systemRoot := os.Getenv("SystemRoot")
	notepad := filepath.Join(systemRoot, "System32", "notepad.exe")
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("notepad not found: %v", err)
	}
	img := decodeIconDataURL(t, fileIconToBase64(notepad))
	if img.Bounds().Dx() != launcherIconSize || img.Bounds().Dy() != launcherIconSize {
		t.Fatalf("icon size = %v, want %dx%d", img.Bounds(), launcherIconSize, launcherIconSize)
	}
	if share := opaqueShare(img); share < 0.2 || share > 0.95 {
		t.Fatalf("opaque share = %.2f, icon looks broken", share)
	}

	// 文件夹没有自己的图标资源，必须走「系统指派的图标位置」这条路。
	folder := decodeIconDataURL(t, fileIconToBase64(systemRoot))
	if share := opaqueShare(folder); share < 0.3 {
		t.Fatalf("folder icon opaque share = %.2f, want a filled folder", share)
	}

	if fileIconToBase64(filepath.Join(t.TempDir(), "missing.exe")) != "" {
		t.Fatal("missing file should produce no icon")
	}
}

// TestHiconToRGBAUsesMaskWhenNoAlpha 覆盖传统图标：彩色位图不带 alpha 通道，
// 透明信息只在 AND 掩码里。若直接采用 alpha 字节，整张图会变成全透明。
func TestHiconToRGBAUsesMaskWhenNoAlpha(t *testing.T) {
	procCreateIcon := user32.NewProc("CreateIcon")
	const size = 16
	// XOR 位图：32bpp、自下而上，全部纯蓝且 alpha 字节为 0。
	xor := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			xor[(y*size+x)*4] = 0xFF // B
		}
	}
	// AND 掩码：每行按 16 位对齐；左半 1（透明），右半 0（不透明）。
	and := make([]byte, ((size+15)/16)*2*size)
	for y := 0; y < size; y++ {
		and[y*2] = 0xFF
	}
	hicon, _, _ := procCreateIcon.Call(0, size, size, 1, 32,
		uintptr(unsafe.Pointer(&and[0])), uintptr(unsafe.Pointer(&xor[0])))
	if hicon == 0 {
		t.Skip("CreateIcon failed")
	}
	defer procDestroyIcon.Call(hicon)

	img, err := hiconToRGBA(hicon)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < size; y++ {
		if _, _, _, a := img.At(2, y).RGBA(); a != 0 {
			t.Fatalf("left half should be transparent via mask, alpha at (2,%d) = %d", y, a)
		}
		r, g, b, a := img.At(size-3, y).RGBA()
		if a != 0xFFFF || r != 0 || g != 0 || b != 0xFFFF {
			t.Fatalf("right half should be opaque blue, got r=%d g=%d b=%d a=%d", r>>8, g>>8, b>>8, a>>8)
		}
	}
}

func writePNG(t *testing.T, path string, size int, c color.RGBA) {
	t.Helper()
	var raw bytes.Buffer
	if err := png.Encode(&raw, solidRGBA(size, size, c)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestPickLogoVariantPrefersSizedOriginal 覆盖包图标变体的挑选。
// 清单里写的一个 Logo 在包里是一串带限定词的文件；按文件名取第一张拿到的往往是 16px 的小图，
// 放大到启动页尺寸只能一片糊。
func TestPickLogoVariantPrefersSizedOriginal(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "Assets", "AppIcon")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	opaque := color.RGBA{R: 30, G: 144, B: 255, A: 255}
	files := map[string]int{
		"Square44x44Logo.scale-100.png":                           44,
		"Square44x44Logo.scale-200.png":                           88,
		"Square44x44Logo.scale-400.png":                           176,
		"Square44x44Logo.targetsize-16.png":                       16,
		"Square44x44Logo.targetsize-256.png":                      256,
		"Square44x44Logo.targetsize-16_altform-unplated.png":      16,
		"Square44x44Logo.targetsize-256_altform-unplated.png":     256,
		"Square44x44Logo.targetsize-24_altform-lightunplated.png": 24,
		"Square44x44Logo.contrast-black_scale-200.png":            88,
		"Square44x44Logo.theme-dark_scale-400.png":                176,
		"Square44x44Logo.scale-100.jpg":                           44,
		"Square44x44LogoExtended.scale-100.png":                   44,
	}
	for name, size := range files {
		writePNG(t, filepath.Join(assets, name), size, opaque)
	}

	variants := logoVariants(root, filepath.Join("Assets", "AppIcon", "Square44x44Logo.png"))
	if len(variants) != len(files)-2 {
		t.Fatalf("got %d PNG variants, want %d (jpg and other logo names excluded)", len(variants), len(files)-3)
	}
	best, ok := pickLogoVariant(variants, launcherIconSize)
	if !ok || filepath.Base(best.path) != "Square44x44Logo.scale-200.png" {
		t.Fatalf("picked %+v (found=%v), want Square44x44Logo.scale-200.png: the smallest original that is not smaller than the launcher size", best, ok)
	}

	// 原图只有 44px 小图、大图只在去底板变体里：同一套图，像素优先。
	lowRes := []logoVariant{
		{kind: logoKindScale, size: 44},
		{kind: logoKindUnplated, size: 256},
		{kind: logoKindAlternate, size: 256},
	}
	if best, _ := pickLogoVariant(lowRes, launcherIconSize); best.kind != logoKindUnplated || best.size != 256 {
		t.Fatalf("picked %+v, want the 256px unplated original over an upscaled 44px one", best)
	}
	// 为目标像素专门画的 targetsize 最贴合；没有时取不小于目标的最小一张，而不是最大的。
	authored := []logoVariant{
		{kind: logoKindScale, size: 88},
		{kind: logoKindTarget, size: 64},
		{kind: logoKindTarget, size: 256},
	}
	if best, _ := pickLogoVariant(authored, launcherIconSize); best.kind != logoKindTarget || best.size != launcherIconSize {
		t.Fatalf("picked %+v, want the %dpx targetsize render", best, launcherIconSize)
	}
	if best, _ := pickLogoVariant(authored[1:], launcherIconSize); best.size != 64 {
		t.Fatalf("picked size %d, want the smallest one that is not smaller than the launcher size", best.size)
	}
	// 同尺寸时 scale > targetsize > 去底板。
	tie := []logoVariant{{kind: logoKindUnplated, size: 256}, {kind: logoKindTarget, size: 256}}
	if best, _ := pickLogoVariant(tie, launcherIconSize); best.kind != logoKindTarget {
		t.Fatalf("picked kind %d, want targetsize over unplated at equal size", best.kind)
	}
	// 全都不够大时取最大的一张。
	small := []logoVariant{{kind: logoKindScale, size: 16}, {kind: logoKindScale, size: 44}, {kind: logoKindAlternate, size: 44}}
	if best, _ := pickLogoVariant(small, launcherIconSize); best.size != 44 || best.kind != logoKindScale {
		t.Fatalf("picked %+v, want the largest non-alternate of a set that is entirely too small", best)
	}
	if _, ok := pickLogoVariant(nil, launcherIconSize); ok {
		t.Fatal("no variants must report not found")
	}
}

// TestManifestLogosListsEveryLogoInOrder 覆盖清单解析：一个应用只认自己的 VisualElements，
// 三个 Logo 属性按「应用列表图标 > 中磁贴 > 通用」的顺序全部列出，供像素不够时依次回退。
func TestManifestLogosListsEveryLogoInOrder(t *testing.T) {
	manifestXML := `
		<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
		  <Applications>
		    <Application Id="App"><uap:VisualElements Square44x44Logo="Assets\AppList\Square44x44Logo.png" Square150x150Logo="Assets\MediumTile\Square150x150Logo.png" /></Application>
		    <Application Id="Other"><uap:VisualElements Square44x44Logo="Assets\Other.png" /></Application>
		    <Application Id="Legacy"><uap:VisualElements Logo="Assets\Legacy.png" /></Application>
		  </Applications>
		</Package>`
	got := manifestLogos(strings.NewReader(manifestXML), "App")
	want := []string{`Assets\AppList\Square44x44Logo.png`, `Assets\MediumTile\Square150x150Logo.png`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("logos = %q, want %q", got, want)
	}
	if got := manifestLogos(strings.NewReader(manifestXML), "Legacy"); len(got) != 1 || got[0] != `Assets\Legacy.png` {
		t.Fatalf("legacy Logo attribute not picked up: %q", got)
	}
}

func TestLogoVariantKindAndPNGSize(t *testing.T) {
	cases := map[string]int{
		"Square44x44Logo.scale-200.png":                           logoKindScale,
		"Square44x44Logo.png":                                     logoKindScale,
		"Square44x44Logo.targetsize-48.png":                       logoKindTarget,
		"Square44x44Logo.altform-unplated_targetsize-48.png":      logoKindUnplated,
		"Square44x44Logo.targetsize-48_altform-unplated.png":      logoKindUnplated,
		"Square44x44Logo.targetsize-48_altform-lightunplated.png": logoKindUnplated,
		"Square44x44Logo.contrast-white_scale-200.png":            logoKindAlternate,
		"Square44x44Logo.theme-light_scale-200.png":               logoKindAlternate,
	}
	for name, want := range cases {
		if got := logoVariantKind(name, "Square44x44Logo"); got != want {
			t.Errorf("logoVariantKind(%q) = %d, want %d", name, got, want)
		}
	}
	if got := pngSize([]byte("GIF89a not a png at all...........")); got != 0 {
		t.Fatalf("pngSize(non-PNG) = %d, want 0", got)
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, solidRGBA(12, 34, color.RGBA{A: 255})); err != nil {
		t.Fatal(err)
	}
	if got := pngSize(raw.Bytes()); got != 12 {
		t.Fatalf("pngSize(12x34 PNG) = %d, want the smaller edge 12", got)
	}
}

// TestBestPackageLogoFallsBackToLargest 覆盖几个候选 Logo 之间的取舍：
// 第一张够大的直接采用；全都不够大时退回像素最多的一张，免得拿到更小的那张。
func TestBestPackageLogoFallsBackToLargest(t *testing.T) {
	root := t.TempDir()
	images := filepath.Join(root, "images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	opaque := color.RGBA{R: 30, G: 144, B: 255, A: 255}
	// 清单写 Assets\Logo44x44.png，文件却在包根的 images 目录里。
	writePNG(t, filepath.Join(images, "logo44x44.scale-100.png"), 44, opaque)
	writePNG(t, filepath.Join(images, "Logo150x150.scale-100.png"), 150, opaque)
	img := bestPackageLogo(root, []string{filepath.Join("Assets", "Logo44x44.png"), filepath.Join("Assets", "Logo150x150.png")})
	if img == nil || img.Rect.Dx() != 150 {
		t.Fatalf("logo = %v, want the 150px one because the 44px logo cannot fill the launcher size", img)
	}
	if got := bestPackageLogo(root, []string{filepath.Join("..", "escape", "Logo.png")}); got != nil {
		t.Fatal("a logo path escaping the package root must be ignored")
	}
	if got := bestPackageLogo(root, []string{"Missing.png"}); got != nil {
		t.Fatal("missing logo must produce no image")
	}
}

// TestScaleIconToUpscalesSmoothlyAndKeepsAspect 覆盖「原图比目标小」与非正方形原图：
// 放大不能改变实心色块的颜色，也不能在图形边缘顶出亮边；长图等比缩放后居中，透明部分留空。
func TestScaleIconToUpscalesSmoothlyAndKeepsAspect(t *testing.T) {
	c := color.RGBA{R: 200, G: 40, B: 90, A: 255}
	scaled := scaleIconTo(solidRGBA(32, 32, c), launcherIconSize)
	if scaled.Rect.Dx() != launcherIconSize || scaled.Rect.Dy() != launcherIconSize {
		t.Fatalf("size = %dx%d, want %dx%d", scaled.Rect.Dx(), scaled.Rect.Dy(), launcherIconSize, launcherIconSize)
	}
	for i := 0; i < len(scaled.Pix); i += 4 {
		if got := scaled.RGBAAt((i/4)%launcherIconSize, (i/4)/launcherIconSize); got != c {
			t.Fatalf("pixel %d = %+v, want %+v (solid colour must survive bicubic + sharpening)", i/4, got, c)
		}
	}

	// 中间一个不透明方块，四周透明：放大后边缘外的像素必须仍然全透明。
	src := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 8; y < 24; y++ {
		for x := 8; x < 24; x++ {
			src.SetRGBA(x, y, c)
		}
	}
	scaled = scaleIconTo(src, launcherIconSize)
	if _, _, _, a := scaled.At(2, 32).RGBA(); a != 0 {
		t.Fatal("pixels outside the artwork must stay fully transparent after upscaling")
	}
	if got := scaled.RGBAAt(32, 32); got.R < c.R-2 || got.R > c.R+2 || got.A != 255 {
		t.Fatalf("centre pixel = %+v, want %+v", got, c)
	}

	wide := scaleIconTo(solidRGBA(128, 32, c), launcherIconSize)
	if wide.Rect.Dx() != launcherIconSize || wide.Rect.Dy() != launcherIconSize {
		t.Fatalf("size = %dx%d, want a square canvas", wide.Rect.Dx(), wide.Rect.Dy())
	}
	if _, _, _, a := wide.At(32, 2).RGBA(); a != 0 {
		t.Fatal("a wide source must be letterboxed, not stretched")
	}
	if _, _, _, a := wide.At(32, 32).RGBA(); a != 0xffff {
		t.Fatal("the letterboxed artwork must be centred")
	}
}

func TestPremultiplyAndClamp(t *testing.T) {
	cases := map[[2]byte]byte{
		{255, 255}: 255, {255, 128}: 128, {255, 51}: 51, {200, 0}: 0, {0, 200}: 0, {60, 253}: 60,
	}
	for input, want := range cases {
		if got := premultiply(input[0], input[1]); got != want {
			t.Errorf("premultiply(%d,%d) = %d, want %d", input[0], input[1], got, want)
		}
	}
	// 预乘过的颜色不可能超过 alpha：PNG 编码器去预乘时靠这个不变量，超了就会回绕成小数字。
	for alpha := 0; alpha <= 255; alpha++ {
		for _, value := range []byte{0, 1, 60, 128, 200, 254, 255} {
			if got := premultiply(value, byte(alpha)); int(got) > alpha {
				t.Fatalf("premultiply(%d,%d) = %d, must not exceed the alpha", value, alpha, got)
			}
		}
	}
	if got := clampByte(-1); got != 0 {
		t.Fatalf("clampByte(-1) = %d, want 0", got)
	}
	if got := clampByte(300); got != 255 {
		t.Fatalf("clampByte(300) = %d, want 255", got)
	}
}

// storePremultiplied 写出的像素必须满足预乘不变量：颜色不超过 alpha，alpha 为 0 时颜色也是 0。
func TestStorePremultipliedKeepsTheInvariant(t *testing.T) {
	pixel := make([]byte, 4)
	storePremultiplied(pixel, 300, -5, 128.4, 128.6)
	if *(*[4]byte)(pixel) != [4]byte{129, 0, 128, 129} {
		t.Fatalf("pixel = %v, want [129 0 128 129]", pixel)
	}
	// 颜色 127.6 进位成 128、alpha 127.4 舍成 127：不能让颜色超过 alpha。
	storePremultiplied(pixel, 127.6, 127.6, 127.6, 127.4)
	if *(*[4]byte)(pixel) != [4]byte{127, 127, 127, 127} {
		t.Fatalf("pixel = %v, colour must be clamped to the rounded alpha", pixel)
	}
	storePremultiplied(pixel, 200, 200, 200, 0.49)
	if *(*[4]byte)(pixel) != [4]byte{0, 0, 0, 0} {
		t.Fatalf("pixel = %v, an alpha below half a unit means fully transparent black", pixel)
	}
}

// createAlphaIcon 造一张带半透明像素的图标，彩色位图按 Shell 的习惯存直通 alpha（BGRA）。
func createAlphaIcon(t *testing.T, pixels [][4]byte) uintptr {
	t.Helper()
	const size = 4
	if len(pixels) != size*size {
		t.Fatal("test icon must be 4x4")
	}
	var header struct {
		Size          uint32
		Width, Height int32
		Planes, Bits  uint16
		Compression   uint32
	}
	header.Size, header.Width, header.Height, header.Planes, header.Bits = 40, size, -size, 1, 32
	var bits unsafe.Pointer
	color, _, _ := gdi32.NewProc("CreateDIBSection").Call(0, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 || bits == nil {
		t.Skip("CreateDIBSection failed")
	}
	// 全 0 的单色位图：所有像素都不透明。
	mask, _, _ := gdi32.NewProc("CreateBitmap").Call(size, size, 1, 1, 0)
	if mask == 0 {
		procDeleteObject.Call(color)
		t.Skip("CreateBitmap failed")
	}
	defer procDeleteObject.Call(mask)
	defer procDeleteObject.Call(color)
	raw := unsafe.Slice((*byte)(bits), size*size*4)
	for i, pixel := range pixels {
		copy(raw[i*4:], pixel[:])
	}
	info := iconinfo{fIcon: 1, hbmMask: mask, hbmColor: color}
	hicon, _, _ := user32.NewProc("CreateIconIndirect").Call(uintptr(unsafe.Pointer(&info)))
	if hicon == 0 {
		procDeleteObject.Call(color)
		procDeleteObject.Call(mask)
		t.Skip("CreateIconIndirect failed")
	}
	return hicon
}

// TestHiconToRGBAStoresPremultiplied 覆盖回归：Shell 交出的位图是直通的，
// 以前被当成预乘过的值一路带到 PNG 编码，又除了一次 alpha——半透明像素发白，
// 算出来超过 255 的回绕成黑点（QQ 圆角外的黑点、123云盘底边的黑点）。
func TestHiconToRGBAStoresPremultiplied(t *testing.T) {
	hicon := createAlphaIcon(t, [][4]byte{
		{0, 0, 255, 255},     // 不透明红
		{0, 0, 255, 128},     // 半透明红
		{255, 255, 255, 253}, // 几乎不透明的白：以前去预乘后是 256，回绕成 0
		{10, 200, 30, 0},     // 全透明但颜色是垃圾
		{0, 0, 255, 51},      // 两成不透明的红
		{}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {},
	})
	defer procDestroyIcon.Call(hicon)
	img, err := hiconToRGBA(hicon)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.RGBA{{R: 255, A: 255}, {R: 128, A: 128}, {R: 253, G: 253, B: 253, A: 253}, {}, {R: 51, A: 51}}
	for i, expected := range want {
		if got := img.RGBAAt(i%4, i/4); got != expected {
			t.Fatalf("pixel %d = %+v, want %+v (straight input must be stored premultiplied)", i, got, expected)
		}
	}

	// 编码再解码：颜色必须原样回到直通值，尤其是那颗 253 的白。
	decoded := decodeIconDataURL(t, mustPNGDataURL(t, img))
	straight := []color.NRGBA{{R: 255, A: 255}, {R: 255, A: 128}, {R: 255, G: 255, B: 255, A: 253}, {}, {R: 255, A: 51}}
	for i, expected := range straight {
		if got := color.NRGBAModel.Convert(decoded.At(i%4, i/4)).(color.NRGBA); got != expected {
			t.Fatalf("decoded pixel %d = %+v, want %+v", i, got, expected)
		}
	}
}

func mustPNGDataURL(t *testing.T, img image.Image) string {
	t.Helper()
	dataURL, err := pngDataURL(img)
	if err != nil {
		t.Fatal(err)
	}
	return dataURL
}

// softEdgeImage 画一张直通 alpha 的图：一种颜色的色块，左上到右下是一条渐变软边，其余全透明。
func softEdgeImage(size int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// 边界线斜着穿过整张图，过渡带宽约 6 个像素。
			t := (float64(x) + 0.6*float64(y) - float64(size)*0.5) / 6
			cover := 1 - min(max(t, 0), 1)
			if cover > 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: uint8(cover*255 + 0.5)})
			}
		}
	}
	return img
}

// TestScaledEdgesKeepTheirColour 覆盖回归：缩放之后，半透明边缘的颜色必须还是色块自己的颜色，
// 只有 alpha 在变。以前边缘像素被多除了一次 alpha：越透明越白，颜色通道超过 255 的还会回绕发黑。
func TestScaledEdgesKeepTheirColour(t *testing.T) {
	c := color.NRGBA{R: 250, G: 60, B: 200}
	for _, source := range []int{256, 128, 96, 48, 32} {
		dataURL := mustPNGDataURL(t, scaleIconTo(imageToRGBA(softEdgeImage(source, c)), launcherIconSize))
		decoded := decodeIconDataURL(t, dataURL)
		for y := 0; y < launcherIconSize; y++ {
			for x := 0; x < launcherIconSize; x++ {
				got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
				// 预乘后只留 8 位精度，alpha 越小还原出的颜色误差越大：255/a 是上界，再放宽 3 级。
				tolerance := int(255/max(int(got.A), 1)) + 3
				for channel, want := range []int{int(c.R), int(c.G), int(c.B)} {
					value := []int{int(got.R), int(got.G), int(got.B)}[channel]
					if value > want+tolerance || value < want-tolerance {
						t.Fatalf("source %d: pixel (%d,%d) = %+v, straight colour drifted from %+v by more than %d",
							source, x, y, got, c, tolerance)
					}
				}
				if got.A == 0 && (got.R != 0 || got.G != 0 || got.B != 0) {
					t.Fatalf("source %d: fully transparent pixel (%d,%d) must not carry colour", source, x, y)
				}
			}
		}
	}
}

// 全透明的图标资源当作取不到。imageres.dll 的 #10、#222–#224 在 Windows 11 上只剩一张 16px 的空图，
// 提取照样「成功」，启动页上就是一个空格子；别的 Windows 版本上这几个序号要不是空图，就跳过。
func TestBlankResourceIconIsTreatedAsMissing(t *testing.T) {
	blank := solidRGBA(64, 64, color.RGBA{})
	if visibleIcon(blank) != nil || visibleIcon(nil) != nil {
		t.Fatal("全透明的图和 nil 都应当归一成 nil")
	}
	painted := solidRGBA(64, 64, color.RGBA{255, 0, 0, 255})
	if visibleIcon(painted) != painted {
		t.Fatal("有可见内容的图要原样返回")
	}

	location, err := expandEnvStrings(`%SystemRoot%\System32\imageres.dll`)
	if err != nil {
		t.Fatal(err)
	}
	checked := false
	for _, index := range []int{10, 222, 223, 224} {
		// 不经 visibleIcon 直接取原图，独立判断这个序号是不是空的。
		raw := defExtractImage(location, index, 16)
		if raw == nil || imageHasInk(raw) {
			continue
		}
		checked = true
		if img := bestIconResource(location, index); img != nil {
			t.Errorf("imageres.dll #%d 是空图标组，bestIconResource 却返回了一张 %dx%d 的图", index, img.Rect.Dx(), img.Rect.Dy())
		}
	}
	if !checked {
		t.Skip("这版 Windows 的 imageres.dll #10 / #222–#224 都不是空图标组")
	}
}

// 系统命令的图标只在内存里缓存：它写在命令定义里，不随文件走。
// 落了盘的话，换一次图标序号，磁盘上的旧图就一直顶着新定义显示。
func TestSystemCommandIconIsNotCachedOnDisk(t *testing.T) {
	app := newShortcutFixture(t)
	clearIconMemoryCache()
	t.Cleanup(clearIconMemoryCache)
	if _, err := app.db.Exec(`CREATE TABLE icon_cache (key TEXT PRIMARY KEY, data_url TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	// 上一版构建留在磁盘上的旧图：不能再被读到，也不能被新结果覆盖后继续留着。
	stale := "data:image/png;base64,STALE"
	key := iconCacheKey("sys:lock")
	if _, err := app.db.Exec(`INSERT INTO icon_cache (key, data_url) VALUES (?, ?)`, key, stale); err != nil {
		t.Fatal(err)
	}

	icon := app.GetIconBase64("sys:lock", "", "system", "锁定")
	if !strings.HasPrefix(icon, "data:image/png;base64,") || icon == stale {
		t.Fatalf("系统命令的图标读到了磁盘上的旧缓存：%.48q", icon)
	}
	if again := app.GetIconBase64("sys:lock", "", "system", "锁定"); again != icon {
		t.Fatal("同一进程里两次取同一个系统命令的图标应当一致")
	}
	// 落盘是异步的：等一小会儿，确认那一行没被新结果覆盖。
	for deadline := time.Now().Add(time.Second); ; {
		var stored string
		if err := app.db.QueryRow(`SELECT data_url FROM icon_cache WHERE key = ?`, key).Scan(&stored); err != nil || stored != stale {
			t.Fatalf("系统命令的图标被写进了磁盘缓存：%.48q（%v）", stored, err)
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// 文件搜索 / 切换窗口的临时条目：图标照样提取得出来，但不落盘、不进进程缓存——搜一次就留一张，缓存只会越攒越大。
func TestAdHocIconSourceIsNotCached(t *testing.T) {
	app := newShortcutFixture(t)
	clearIconMemoryCache()
	t.Cleanup(clearIconMemoryCache)
	if _, err := app.db.Exec(`CREATE TABLE icon_cache (key TEXT PRIMARY KEY, data_url TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, sourceType := range []string{"file", "window"} {
		if !isAdHocIconSource(sourceType) {
			t.Fatalf("%s 应当算临时条目", sourceType)
		}
		icon := app.GetIconBase64(exe, "", sourceType, "测试")
		if !strings.HasPrefix(icon, "data:image/png;base64,") {
			t.Fatalf("sourceType %s 没有取到图标：%.48q", sourceType, icon)
		}
		if _, cached := iconCache.Load(iconCacheKey(exe)); cached {
			t.Fatalf("sourceType %s 的图标进了进程缓存", sourceType)
		}
	}
	for _, sourceType := range []string{"", "custom", "system", "start_menu", "url"} {
		if isAdHocIconSource(sourceType) {
			t.Fatalf("%s 不是临时条目", sourceType)
		}
	}
	// 落盘是异步的：等一小会儿，确认什么都没写进去。
	for deadline := time.Now().Add(time.Second); ; {
		var rows int
		if err := app.db.QueryRow(`SELECT COUNT(*) FROM icon_cache`).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("临时条目的图标被写进了磁盘缓存：%d 行（%v）", rows, err)
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
