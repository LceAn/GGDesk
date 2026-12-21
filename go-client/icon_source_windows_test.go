//go:build windows

package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// loadAsDataFile 按 nativeIconSizes 的方式把文件当数据打开，返回模块句柄（测试结束自动释放）。
func loadAsDataFile(t *testing.T, path string) uintptr {
	t.Helper()
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	module, _, _ := procLoadLibraryExW.Call(uintptr(unsafe.Pointer(pointer)), 0, loadLibraryAsDatafile|loadLibraryAsImageResource)
	if module == 0 {
		t.Skipf("cannot open %s as a data file", path)
	}
	t.Cleanup(func() { procFreeLibrary.Call(module) })
	return module
}

// TestIconProcsResolve 图标提取用到的延迟绑定系统函数都必须真的找得到。
// 绑错 DLL（GetDC 被写到 gdi32 上）编译不报错，运行到才 panic；而 Wails 会兜住绑定调用里的 panic，
// 表现只是图标静默变成首字母占位，日志里什么都没有。
func TestIconProcsResolve(t *testing.T) {
	procs := map[string]*windows.LazyProc{
		"SHGetFileInfoW":       procSHGetFileInfo,
		"SHParseDisplayName":   procSHParseDisplayName,
		"SHDefExtractIconW":    procSHDefExtractIconW,
		"SHGetImageList":       procSHGetImageList,
		"SHGetKnownFolderPath": procSHGetKnownFolderPath,
		"CLSIDFromString":      procCLSIDFromString,
		"DestroyIcon":          procDestroyIcon,
		"GetIconInfo":          procGetIconInfo,
		"GetDC":                procGetDC,
		"ReleaseDC":            procReleaseDC,
		"DeleteObject":         procDeleteObject,
		"GetObjectW":           procGetObjectW,
		"GetDIBits":            procGetDIBits,
		"LoadLibraryExW":       procLoadLibraryExW,
		"FreeLibrary":          procFreeLibrary,
		"EnumResourceNamesW":   procEnumResourceNamesW,
		"FindResourceW":        procFindResourceW,
		"SizeofResource":       procSizeofResource,
		"LoadResource":         procLoadResource,
		"RtlMoveMemory":        procRtlMoveMemory,
	}
	for name, proc := range procs {
		if err := proc.Find(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestIconSourceCandidates 覆盖原图尺寸的挑选：贴着目标尺寸的最小一张，和不小于两倍的最小高清图；
// 全都偏小时拿最大的那张去放大。
func TestIconSourceCandidates(t *testing.T) {
	cases := []struct {
		sizes      []int
		near, high int
	}{
		{[]int{16, 20, 24, 32, 40, 48, 64, 256}, 64, 256}, // CLion：原生 64 和 256 都有
		{[]int{16, 24, 32, 48, 256}, 256, 256},            // 123云盘：根本没有 64，只剩高清图
		{[]int{16, 32, 48, 64, 96, 128, 256}, 64, 128},    // 高清图取不小于两倍的最小一张
		{[]int{16, 32, 48, 64, 96}, 64, 0},                // 没有两倍图
		{[]int{16, 24, 32, 80}, 80, 0},                    // 略大的一张自己缩
		{[]int{16, 32, 48}, 48, 0},                        // 全都偏小：取最大的放大
		{[]int{154}, 154, 154},                            // Bambu Studio：只有一个非标准尺寸
		{[]int{48, 16, 256}, 256, 256},                    // 乱序也认
		{nil, 0, 0},
		{[]int{}, 0, 0},
	}
	for _, c := range cases {
		before := slices.Clone(c.sizes)
		near, high := iconSourceCandidates(c.sizes, launcherIconSize)
		if near != c.near || high != c.high {
			t.Errorf("iconSourceCandidates(%v) = (%d, %d), want (%d, %d)", c.sizes, near, high, c.near, c.high)
		}
		if !slices.Equal(c.sizes, before) {
			t.Errorf("iconSourceCandidates(%v) must not reorder its argument", before)
		}
	}
}

// TestPreferHighResIcon 覆盖两张原图之间的取舍：照着高清图认真做的原生尺寸直接用；
// 工具粗制的（圆角带锯齿）改用高清图；画面完全不同的另一套还是信原生。
func TestPreferHighResIcon(t *testing.T) {
	// logo 画一个圆角方块加中间一个圆。step > 0 时坐标按 step 像素取整，边缘一级一级地带锯齿，
	// 相当于工具把小图放大了事。
	logo := func(size, step int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				fx, fy := float64(x)+0.5, float64(y)+0.5
				if step > 0 {
					fx, fy = float64(x/step*step)+float64(step)/2, float64(y/step*step)+float64(step)/2
				}
				dx, dy := fx-float64(size)/2, fy-float64(size)/2
				switch {
				case dx*dx+dy*dy < float64(size*size)/36:
					img.SetRGBA(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
				case roundedSquareInside(dx, dy, float64(size)):
					img.SetRGBA(x, y, color.RGBA{R: 30, G: 120, B: 220, A: 255})
				}
			}
		}
		return img
	}
	high := logo(256, 0)
	if preferHighResIcon(scaleIconTo(high, launcherIconSize), high) {
		t.Fatal("a target-size original derived from the high-res one must be kept")
	}
	jagged := logo(launcherIconSize, 4)
	if difference := iconPixelDiff(scaleIconTo(jagged, launcherIconSize), scaleIconTo(high, launcherIconSize)); difference <= iconSourceTolerance || difference > iconRedrawLimit {
		t.Fatalf("the jagged sample differs by %.2f, the test needs it between %.1f and %.1f", difference, iconSourceTolerance, iconRedrawLimit)
	}
	if !preferHighResIcon(jagged, high) {
		t.Fatal("a jagged target-size original must give way to the high-res one")
	}
	if preferHighResIcon(solidRGBA(launcherIconSize, launcherIconSize, color.RGBA{R: 220, G: 40, B: 60, A: 255}), high) {
		t.Fatal("completely different artwork is a hand-made variant, not a botched scale job: keep it")
	}
	if !preferHighResIcon(nil, high) || iconPixelDiff(high, nil) != 256 {
		t.Fatal("a missing image counts as maximally different")
	}
}

// roundedSquareInside 判断以图标中心为原点、边长 84% 的圆角方块是否包含这个点。
func roundedSquareInside(dx, dy, size float64) bool {
	half, radius := size*0.42, size*0.10
	cx, cy := max(-half+radius, min(half-radius, dx)), max(-half+radius, min(half-radius, dy))
	tx, ty := dx-cx, dy-cy
	return tx*tx+ty*ty <= radius*radius
}

// TestNativeIconSizesReadsTheIconGroup 用系统自带的程序核对：目录读出来的是升序的真实尺寸，
// 按目录挑中的尺寸向系统要就能原样拿到；不是带图标资源的文件返回 nil。
func TestNativeIconSizesReadsTheIconGroup(t *testing.T) {
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("notepad not found: %v", err)
	}
	sizes := nativeIconSizes(notepad, 0)
	if len(sizes) < 4 || !slices.IsSorted(sizes) || sizes[len(sizes)-1] != 256 || !slices.Contains(sizes, 16) || !slices.Contains(sizes, 32) {
		t.Fatalf("notepad icon group = %v, want the real sizes in ascending order up to 256", sizes)
	}

	// 正着数第 0 组和直接按资源 ID 找，必须是同一组。
	state := nthResourceName{target: 0}
	procEnumResourceNamesW.Call(loadAsDataFile(t, notepad), rtGroupIcon, nthResourceNameCallback, uintptr(unsafe.Pointer(&state)))
	runtime.KeepAlive(&state)
	if state.found == 0 || state.found>>16 != 0 {
		t.Skipf("notepad's icon group is not an integer resource id: %d", state.found)
	}
	if got := nativeIconSizes(notepad, -int(state.found)); !slices.Equal(got, sizes) {
		t.Fatalf("sizes by resource id %d = %v, want %v", state.found, got, sizes)
	}
	for _, index := range []int{99999, -60000} {
		if got := nativeIconSizes(notepad, index); got != nil {
			t.Fatalf("nativeIconSizes(notepad, %d) = %v, want nil for an icon group that does not exist", index, got)
		}
	}

	// 目录里记着的尺寸都是原图：向系统要这个尺寸，拿到的必须正好是它；最终用的也只能是这两张之一。
	near, high := iconSourceCandidates(sizes, launcherIconSize)
	for _, size := range []int{near, high} {
		if image := defExtractImage(notepad, 0, size); image == nil || image.Rect.Dx() != size {
			t.Fatalf("defExtractImage(notepad, %d) = %v, want a %dpx original", size, image, size)
		}
	}
	img := bestIconResource(notepad, 0)
	if edge := imageEdge(img); img == nil || (edge != near && edge != high) {
		t.Fatalf("bestIconResource(notepad) edge = %d, want the %dpx or %dpx original", edge, near, high)
	}

	plain := filepath.Join(t.TempDir(), "plain.txt")
	if err := os.WriteFile(plain, []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := nativeIconSizes(plain, 0); got != nil {
		t.Fatalf("nativeIconSizes(plain text) = %v, want nil", got)
	}
	missing := filepath.Join(t.TempDir(), "missing.exe")
	if got := nativeIconSizes(missing, 0); got != nil {
		t.Fatalf("nativeIconSizes(missing file) = %v, want nil", got)
	}
	if got := bestIconResource(missing, 0); got != nil {
		t.Fatal("a missing file must produce no icon")
	}
}
