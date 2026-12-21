//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"unsafe"
)

// 本文件负责「系统位图 → 规格化 PNG」的纯内存转换，不关心图标从哪里来。
// 启动页图标看起来糊、带黑边或干脆透明，根因都在这一段。
// 约定：这条管线里的 image.RGBA 一律存预乘过的像素（Go 对这个类型的约定）。
// 系统交出的位图是直通的，读入时就乘上 alpha；缩放在预乘空间做，到 PNG 编码时才还原。

type rgbQuad struct{ Blue, Green, Red, Reserved byte }

// bitmapInfoHeader 对应 BITMAPINFOHEADER。
type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// bitmapInfo 对应 BITMAPINFO：头 + 至少两个调色板项（读 1bpp 掩码时必须留出）。
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [2]rgbQuad
}

// dibRowBytes 计算 DIB 每行的字节数（按 32 位对齐）。
func dibRowBytes(width int, bitsPerPixel int) int {
	return ((width*bitsPerPixel + 31) / 32) * 4
}

// readBitmap 把 HBITMAP 读成「自上而下、指定位深」的像素缓冲。
func readBitmap(hbm uintptr, bitsPerPixel uint16) (width, height int, data []byte, err error) {
	var bm struct {
		Type       int32
		Width      int32
		Height     int32
		WidthBytes int32
		Planes     uint16
		BitsPixel  uint16
		Bits       uintptr
	}
	if ok, _, _ := procGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); ok == 0 {
		return 0, 0, nil, errors.New("GetObjectW 失败")
	}
	width, height = int(bm.Width), int(bm.Height)
	if width <= 0 || height <= 0 {
		return 0, 0, nil, errors.New("位图尺寸异常")
	}

	var bi bitmapInfo
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = bm.Width
	bi.Header.Height = -bm.Height // 负数 = 自上而下，省去手动翻转
	bi.Header.Planes = 1
	bi.Header.BitCount = bitsPerPixel
	data = make([]byte, dibRowBytes(width, int(bitsPerPixel))*height)

	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	// 文档要求：调用 GetDIBits 时位图不能选入任何 DC，这里不选入。
	scanned, _, _ := procGetDIBits.Call(
		hdc,
		hbm,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
	)
	if scanned == 0 {
		return 0, 0, nil, errors.New("GetDIBits 失败")
	}
	return width, height, data, nil
}

// hiconToRGBA 把 HICON 转成预乘 alpha 的 RGBA。
// 这条管线里的 image.RGBA 一律存预乘过的像素（Go 对这个类型的约定），缩放在预乘空间做，
// PNG 编码时才还原成直通——半透明边缘的颜色不会跟着 alpha 变亮变暗。
// 传统图标的彩色位图没有 alpha 通道（alpha 字节全 0），透明信息只在 AND 掩码里；
// 若直接采用 alpha 字节，整张图会变成全透明。
// Shell 交出的彩色位图是直通 alpha（颜色通道可以大于 alpha，SHDefExtractIcon / 系统图像列表 /
// SHGetFileInfo 各条来源实测都如此），这里必须乘上 alpha 再存：当成已预乘的值往下传，
// 编码时会被再除一次 alpha，边缘发白，结果超过 255 的还会回绕成黑点。
func hiconToRGBA(hicon uintptr) (*image.RGBA, error) {
	var ii iconinfo
	if ok, _, _ := procGetIconInfo.Call(hicon, uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return nil, errors.New("GetIconInfo 失败")
	}
	defer func() {
		if ii.hbmMask != 0 {
			procDeleteObject.Call(ii.hbmMask)
		}
		if ii.hbmColor != 0 {
			procDeleteObject.Call(ii.hbmColor)
		}
	}()
	if ii.hbmColor == 0 {
		return nil, errors.New("单色图标没有彩色位图")
	}
	width, height, colorBits, err := readBitmap(ii.hbmColor, 32)
	if err != nil {
		return nil, err
	}

	var mask []byte
	maskStride := 0
	if ii.hbmMask != 0 {
		if maskWidth, maskHeight, maskBits, maskErr := readBitmap(ii.hbmMask, 1); maskErr == nil && maskWidth == width && maskHeight >= height {
			mask = maskBits
			maskStride = dibRowBytes(width, 1)
		}
	}

	hasAlpha := false
	for i := 3; i < len(colorBits); i += 4 {
		if colorBits[i] != 0 {
			hasAlpha = true
			break
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			src := y*width*4 + x*4
			b, g, r, a := colorBits[src], colorBits[src+1], colorBits[src+2], colorBits[src+3]
			// AND 掩码里 1 表示透明。
			transparent := mask != nil && mask[y*maskStride+x/8]&(0x80>>uint(x%8)) != 0
			if !hasAlpha {
				if transparent {
					b, g, r, a = 0, 0, 0, 0
				} else {
					a = 0xFF
				}
			}
			switch {
			case a == 0:
				// 全透明像素的 RGB 是未定义的垃圾，清零避免缩放时渗出黑边。
				b, g, r = 0, 0, 0
			case a < 0xFF:
				b, g, r = premultiply(b, a), premultiply(g, a), premultiply(r, a)
			}
			dst := img.Pix[y*img.Stride+x*4:]
			dst[0], dst[1], dst[2], dst[3] = r, g, b, a
		}
	}
	return img, nil
}

// premultiply 把直通颜色乘上 alpha，四舍五入。结果不会超过 alpha。
func premultiply(value, alpha byte) byte {
	return byte((int(value)*int(alpha) + 127) / 255)
}

// hbitmapToRGBA 把 32bpp HBITMAP（如 IShellItemImageFactory 的输出）转成预乘 alpha 的 RGBA。
// 这类位图是直通还是预乘没有定数，看它自己：有颜色大于 alpha 的像素就一定是直通的，乘上 alpha；
// 一个都没有就当它已经预乘过（再乘一遍会让半透明边缘发暗）。
func hbitmapToRGBA(hbm uintptr) (*image.RGBA, error) {
	width, height, bits, err := readBitmap(hbm, 32)
	if err != nil {
		return nil, err
	}
	straight := false
	for i := 0; i+3 < len(bits) && !straight; i += 4 {
		alpha := int(bits[i+3])
		straight = int(bits[i]) > alpha || int(bits[i+1]) > alpha || int(bits[i+2]) > alpha
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			src := y*width*4 + x*4
			b, g, r, a := bits[src], bits[src+1], bits[src+2], bits[src+3]
			switch {
			case a == 0:
				b, g, r = 0, 0, 0
			case straight && a < 0xFF:
				b, g, r = premultiply(b, a), premultiply(g, a), premultiply(r, a)
			}
			dst := img.Pix[y*img.Stride+x*4:]
			dst[0], dst[1], dst[2], dst[3] = r, g, b, a
		}
	}
	return img, nil
}

// imageToRGBA 把任意解码图像（NRGBA / Paletted / 预乘 RGBA）统一成预乘 alpha 的 RGBA。
// Set 会按 Go 的约定把直通颜色乘上 alpha。
func imageToRGBA(src image.Image) *image.RGBA {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(src.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA))
		}
	}
	return dst
}

// resampleRGBA 面积重采样（积分图法），全程在预乘 alpha 空间进行：
// 每个输出像素取它覆盖的那块区域里预乘颜色和 alpha 的面积平均。缩小时等价盒式滤波，
// 放大时等价像素混合，两种方向都不会像最近邻那样出锯齿或马赛克；
// 全透明像素的颜色是 0，自然不参与，不会渗出黑边。
func resampleRGBA(src *image.RGBA, dstWidth, dstHeight int) *image.RGBA {
	srcWidth, srcHeight := src.Rect.Dx(), src.Rect.Dy()
	if dstWidth <= 0 || dstHeight <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if srcWidth == dstWidth && srcHeight == dstHeight {
		return src
	}
	// 积分图：integral[(y*(srcWidth+1)+x)*4+c] = 以 (0,0)-(x,y) 为矩形的通道累加。
	rowWidth := srcWidth + 1
	integral := make([]float64, rowWidth*(srcHeight+1)*4)
	for y := 0; y < srcHeight; y++ {
		var row [4]float64
		for x := 0; x < srcWidth; x++ {
			offset := y*src.Stride + x*4
			base := ((y+1)*rowWidth + (x + 1)) * 4
			for c := 0; c < 4; c++ {
				row[c] += float64(src.Pix[offset+c])
				integral[base+c] = integral[base-rowWidth*4+c] + row[c]
			}
		}
	}
	clampInt := func(value, low, high int) int {
		if value < low {
			return low
		}
		if value > high {
			return high
		}
		return value
	}
	sample := func(x, y float64) (sum [4]float64) {
		x0 := clampInt(int(x), 0, srcWidth)
		y0 := clampInt(int(y), 0, srcHeight)
		x1 := clampInt(x0+1, 0, srcWidth)
		y1 := clampInt(y0+1, 0, srcHeight)
		fx := x - float64(x0)
		fy := y - float64(y0)
		i00 := (y0*rowWidth + x0) * 4
		i10 := (y0*rowWidth + x1) * 4
		i01 := (y1*rowWidth + x0) * 4
		i11 := (y1*rowWidth + x1) * 4
		for c := 0; c < 4; c++ {
			top := integral[i00+c]*(1-fx) + integral[i10+c]*fx
			bottom := integral[i01+c]*(1-fx) + integral[i11+c]*fx
			sum[c] = top*(1-fy) + bottom*fy
		}
		return sum
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))
	scaleX := float64(srcWidth) / float64(dstWidth)
	scaleY := float64(srcHeight) / float64(dstHeight)
	for y := 0; y < dstHeight; y++ {
		top, bottom := float64(y)*scaleY, float64(y+1)*scaleY
		for x := 0; x < dstWidth; x++ {
			left, right := float64(x)*scaleX, float64(x+1)*scaleX
			area := (right - left) * (bottom - top)
			a := sample(left, top)
			b := sample(right, top)
			c := sample(left, bottom)
			d := sample(right, bottom)
			acc := [4]float64{
				a[0] - b[0] - c[0] + d[0],
				a[1] - b[1] - c[1] + d[1],
				a[2] - b[2] - c[2] + d[2],
				a[3] - b[3] - c[3] + d[3],
			}
			pixel := dst.Pix[y*dst.Stride+x*4:]
			// acc[0..2] 是预乘颜色的面积和，acc[3] 是 alpha 的面积和，各除以面积就是平均。
			storePremultiplied(pixel, acc[0]/area, acc[1]/area, acc[2]/area, acc[3]/area)
		}
	}
	return dst
}

// storePremultiplied 把滤波结果写成一个合法的预乘像素：alpha 不足半个单位的算全透明（颜色清零），
// 颜色不超过 alpha。颜色哪怕只比 alpha 大 1，PNG 编码器去预乘时都会算出超过 255 的值并回绕成小数字。
func storePremultiplied(pixel []byte, red, green, blue, alpha float64) {
	a := clampByte(alpha)
	if a == 0 {
		pixel[0], pixel[1], pixel[2], pixel[3] = 0, 0, 0, 0
		return
	}
	pixel[0] = min(clampByte(red), a)
	pixel[1] = min(clampByte(green), a)
	pixel[2] = min(clampByte(blue), a)
	pixel[3] = a
}

// scaleIconTo 把图标等比缩放并居中放进 size×size 的画布。
// 缩小时先逐级减半再做最后一步，避免 256→48 这种大比例单步盒式滤波把细线条整条抹掉；
// 原图比目标小则走双三次放大——面积平均在放大时等价于像素复制，边缘会一格一格地发锯齿。
func scaleIconTo(src *image.RGBA, size int) *image.RGBA {
	srcWidth, srcHeight := src.Rect.Dx(), src.Rect.Dy()
	if srcWidth == size && srcHeight == size {
		return src
	}
	ratio := math.Min(float64(size)/float64(srcWidth), float64(size)/float64(srcHeight))
	dstWidth := max(int(math.Round(float64(srcWidth)*ratio)), 1)
	dstHeight := max(int(math.Round(float64(srcHeight)*ratio)), 1)
	scaled := src
	if srcWidth < dstWidth || srcHeight < dstHeight {
		scaled = sharpenRGBA(upscaleBicubic(src, dstWidth, dstHeight), upscaleSharpen)
	} else {
		for width, height := srcWidth, srcHeight; width/2 > dstWidth && height/2 > dstHeight; width, height = width/2, height/2 {
			scaled = resampleRGBA(scaled, width/2, height/2)
		}
		if width, height := scaled.Rect.Dx(), scaled.Rect.Dy(); width != dstWidth || height != dstHeight {
			scaled = resampleRGBA(scaled, dstWidth, dstHeight)
		}
	}
	if dstWidth == size && dstHeight == size {
		return scaled
	}
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	offsetX, offsetY := (size-dstWidth)/2, (size-dstHeight)/2
	for y := 0; y < dstHeight; y++ {
		copy(canvas.Pix[(y+offsetY)*canvas.Stride+offsetX*4:], scaled.Pix[y*scaled.Stride:y*scaled.Stride+dstWidth*4])
	}
	return canvas
}

// cubicWeight 是 Catmull-Rom 三次卷积核：比双线性锐，又不像 Lanczos 那样在硬边两侧振铃。
func cubicWeight(t float64) float64 {
	t = math.Abs(t)
	if t < 1 {
		return (1.5*t-2.5)*t*t + 1
	}
	if t < 2 {
		return ((-0.5*t+2.5)*t-4)*t + 2
	}
	return 0
}

// upscaleBicubic 用双三次插值放大，在预乘 alpha 空间取值：
// 半透明边缘的颜色和 alpha 一起插值，不会从全透明像素里渗出黑边。
// Catmull-Rom 核有很小的负瓣，结果可能略越界，写入时由 storePremultiplied 夹回来。
func upscaleBicubic(src *image.RGBA, dstWidth, dstHeight int) *image.RGBA {
	srcWidth, srcHeight := src.Rect.Dx(), src.Rect.Dy()
	clampIndex := func(value, low, high int) int {
		return min(max(value, low), high)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))
	scaleX := float64(srcWidth) / float64(dstWidth)
	scaleY := float64(srcHeight) / float64(dstHeight)
	for y := 0; y < dstHeight; y++ {
		sourceY := (float64(y)+0.5)*scaleY - 0.5
		baseY := int(math.Floor(sourceY))
		for x := 0; x < dstWidth; x++ {
			sourceX := (float64(x)+0.5)*scaleX - 0.5
			baseX := int(math.Floor(sourceX))
			var red, green, blue, alpha, weights float64
			for row := -1; row <= 2; row++ {
				weightY := cubicWeight(sourceY - float64(baseY+row))
				sourceRow := clampIndex(baseY+row, 0, srcHeight-1) * src.Stride
				for column := -1; column <= 2; column++ {
					weight := weightY * cubicWeight(sourceX-float64(baseX+column))
					pixel := src.Pix[sourceRow+clampIndex(baseX+column, 0, srcWidth-1)*4:]
					red += float64(pixel[0]) * weight
					green += float64(pixel[1]) * weight
					blue += float64(pixel[2]) * weight
					alpha += float64(pixel[3]) * weight
					weights += weight
				}
			}
			// 核的权重和为 1，除以它只是抵消浮点误差。
			if weights <= 0.0001 {
				continue
			}
			// alpha 过冲后被压回 255，颜色得按同一个比例压回去——不然边缘内侧会顶出一圈略亮的边。
			alphaValue := alpha / weights
			a := clampByte(alphaValue)
			if a == 0 {
				continue
			}
			scale := float64(a) / alphaValue
			storePremultiplied(dst.Pix[y*dst.Stride+x*4:], red/weights*scale, green/weights*scale, blue/weights*scale, alphaValue)
		}
	}
	return dst
}

// upscaleSharpen 是放大后补偿锐化的强度：双三次插值出的边缘比原生图略软，
// 轻微的钝化蒙版把它拉回来；再大就会在硬边两侧出现亮暗光晕。
const upscaleSharpen = 0.4

// sharpenRGBA 做钝化蒙版（原图 + amount × (原图 − 3×3 邻域均值)），透明像素原样保持。
// 颜色在直通空间里算，算完再乘回 alpha；邻域均值按 alpha 加权：
// 全透明像素的颜色是 0，直接平均会在图形边缘把颜色拉暗。
func sharpenRGBA(src *image.RGBA, amount float64) *image.RGBA {
	width, height := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := src.Pix[y*src.Stride+x*4:]
			if pixel[3] == 0 {
				continue // 全透明像素保持全透明黑
			}
			var red, green, blue, weight float64
			for row := max(y-1, 0); row <= min(y+1, height-1); row++ {
				for column := max(x-1, 0); column <= min(x+1, width-1); column++ {
					neighbour := src.Pix[row*src.Stride+column*4:]
					red += float64(neighbour[0])
					green += float64(neighbour[1])
					blue += float64(neighbour[2])
					weight += float64(neighbour[3])
				}
			}
			// 自己就不透明，所以 weight 一定大于 0。
			alpha := float64(pixel[3])
			boost := func(premultiplied, neighbours float64) float64 {
				straight := premultiplied * 255 / alpha
				return (straight + amount*(straight-neighbours*255/weight)) * alpha / 255
			}
			storePremultiplied(dst.Pix[y*dst.Stride+x*4:], boost(float64(pixel[0]), red), boost(float64(pixel[1]), green), boost(float64(pixel[2]), blue), alpha)
		}
	}
	return dst
}

func clampByte(value float64) byte {
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return byte(value + 0.5)
}

// encodeIconPNG 把图像编码成 PNG；图标很小，用最高压缩换取更小的 base64 体积。
func encodeIconPNG(img image.Image) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&buffer, img); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// pngDataURL 把图像编码成 <img src> 可直接使用的 data URL。
func pngDataURL(img image.Image) (string, error) {
	encoded, err := encodeIconPNG(img)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded), nil
}
