//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	procSHGetFileInfo      = shell32.NewProc("SHGetFileInfoW")
	procSHParseDisplayName = shell32.NewProc("SHParseDisplayName")
	procSHGetImageList     = shell32.NewProc("SHGetImageList")
	procDestroyIcon        = user32.NewProc("DestroyIcon")
	procGetIconInfo        = user32.NewProc("GetIconInfo")
	procCreateIcon         = user32.NewProc("CreateIcon")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procGetDIBits          = gdi32.NewProc("GetDIBits")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procGetObjectW         = gdi32.NewProc("GetObjectW")
)

const (
	shellGetIcon = 0x000000100 // SHGFI_ICON
	// SHGFI_LARGEICON = 0（默认大图标，无需额外位）
)

// SHFILEINFOW 结构（仅用到的字段）。
type shfileinfo struct {
	hIcon      uintptr
	iIcon      int32
	dwAttr     uint32
	szDispName [260]uint16
	szTypeName [80]uint16
}

// ICONINFO 结构。
type iconinfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

// 进程级图标缓存：key = exePath/lnkPath，value = base64 PNG（或空串表示无图标）。
var iconCache sync.Map

// invalidateIconCacheEntries 清掉进程内与磁盘缓存里指定目标的图标。
// 修改目标路径后旧图标必须作废，否则会显示上一个程序的图标。
func (a *App) invalidateIconCache(targets []string) {
	seen := map[string]bool{}
	for _, target := range targets {
		key := strings.TrimSpace(target)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		iconCache.Delete(iconCacheKey(key))
		// 当前版本前缀 + 无前缀的历史键，一起清掉。
		_, _ = a.db.Exec(`DELETE FROM icon_cache WHERE key = ? OR key = ?`, iconCacheKey(key), key)
	}
}

// GetIconBase64 提取一个快捷方式的图标，返回 data:image/png;base64,... 字符串。
// 前端用 <img src> 直接渲染。命中缓存时 O(1)。
// 两级缓存：进程内 sync.Map + SQLite icon_cache 表，重启后无需重新提取。
// 对应 Python icon_utils.shortcut_icon 的提取逻辑。
func (a *App) GetIconBase64(exePath, lnkPath, sourceType string) string {
	// 选取主目标：优先 exe，其次 lnk。
	target := exePath
	if target == "" {
		target = lnkPath
	}
	if target == "" {
		return ""
	}
	// key 带尺寸版本号：提取规格升级后旧缓存自然失效，由 VACUUM 清理孤儿行。
	cacheKey := iconCacheKey(target)
	if v, ok := iconCache.Load(cacheKey); ok {
		s, _ := v.(string)
		return s
	}
	if stored, ok := a.loadIconFromDisk(cacheKey); ok {
		iconCache.Store(cacheKey, stored)
		return stored
	}

	var dataURL string
	if sourceType == "uwp" && !looksLikeFilesystemPath(target) {
		// 真 UWP：通过 IShellItemImageFactory 提取。
		dataURL = uwpIconToBase64(target)
		if dataURL == "" {
			// 部分 AppsFolder 条目是传统桌面程序注册项，无法解析为 PIDL；
			// 通过 App Paths 注册表项找到真实 exe 后继续使用原生图标提取。
			dataURL = registeredAppIconToBase64(target)
		}
	}
	if dataURL == "" {
		// exe / lnk：通过 SHGetFileInfo 提取。
		dataURL = fileIconToBase64(target)
	}
	if dataURL == "" && lnkPath != "" && lnkPath != target {
		// 兜底：用 lnk 文件自身的图标。
		dataURL = fileIconToBase64(lnkPath)
	}
	// 空结果同样落缓存：目标文件已删除的条目不值得每次启动重试。
	a.storeIconOnDisk(cacheKey, dataURL)
	iconCache.Store(cacheKey, dataURL)
	return dataURL
}

// iconCacheKey 图标缓存的键：版本前缀 + 目标路径。
func iconCacheKey(target string) string {
	return "48|" + target
}

// loadIconFromDisk 从 icon_cache 表读缓存；表可能尚不存在，失败按未命中处理。
func (a *App) loadIconFromDisk(key string) (string, bool) {
	if a.db == nil {
		return "", false
	}
	var stored string
	err := a.db.QueryRow(`SELECT data_url FROM icon_cache WHERE key = ?`, key).Scan(&stored)
	if err != nil {
		return "", false
	}
	return stored, true
}

// storeIconOnDisk 异步写盘，失败静默：缓存只是加速，不值得打断用户。
func (a *App) storeIconOnDisk(key, dataURL string) {
	if a.db == nil || key == "" {
		return
	}
	go func() {
		_, _ = a.db.Exec(`INSERT OR REPLACE INTO icon_cache (key, data_url) VALUES (?, ?)`, key, dataURL)
	}()
}

// fileIconToBase64 提取 exe/lnk 图标转 base64 PNG；优先 48px 系统大图，失败退回 32px。
func fileIconToBase64(path string) string {
	hicon := extractHIconLarge(path)
	if hicon == 0 {
		hicon = extractHIcon(path)
	}
	if hicon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(hicon)
	pngBytes, err := hiconToPNG(hicon, 48)
	if err != nil {
		lastSHGetFileError = "hiconToPNG: " + err.Error()
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
}

// SHIL_EXTRALARGE = 2：系统 48px 图标列表。
const (
	shellImageListLarge = 2
	shgfiSysIconIndex   = 0x000004000
	ildTransparent      = 0x000000001
)

// IID_IImageList: 46eb5926-582e-4017-9fdf-e8998daa267c
var iidImageList = syscall.GUID{
	Data1: 0x46eb5926, Data2: 0x582e, Data3: 0x4017,
	Data4: [8]byte{0x9f, 0xdf, 0xe8, 0x99, 0x8d, 0xaa, 0x26, 0x7c},
}

// extractHIconLarge 通过 SHGetImageList 拿 48px 图标；失败返回 0 由调用方回退。
func extractHIconLarge(path string) uintptr {
	// 先取系统图标索引，再从 48px ImageList 里取对应 HICON。
	pPath, _ := windows.UTF16PtrFromString(path)
	var fi shfileinfo
	ret, _, _ := procSHGetFileInfo.Call(
		uintptr(unsafe.Pointer(pPath)),
		0,
		uintptr(unsafe.Pointer(&fi)),
		unsafe.Sizeof(fi),
		uintptr(shgfiSysIconIndex),
	)
	if ret == 0 {
		return 0
	}

	var imageList unsafe.Pointer
	hr, _, _ := procSHGetImageList.Call(
		uintptr(shellImageListLarge),
		uintptr(unsafe.Pointer(&iidImageList)),
		uintptr(unsafe.Pointer(&imageList)),
	)
	if hr != 0 || imageList == nil {
		return 0
	}
	defer iunknownRelease(imageList)

	// GetIcon(i, flags, *hicon) —— IImageList vtable 索引 8。
	var hicon uintptr
	getIconAddr := iunknownVtable(imageList, 8)
	hr, _, _ = syscall.Syscall6(getIconAddr, 4,
		uintptr(imageList),
		uintptr(fi.iIcon),
		uintptr(ildTransparent),
		uintptr(unsafe.Pointer(&hicon)),
		0, 0,
	)
	if hr != 0 {
		return 0
	}
	return hicon
}

// extractHIcon 调 SHGetFileInfoW 获取大图标 HICON。
func extractHIcon(path string) uintptr {
	pPath, _ := windows.UTF16PtrFromString(path)
	var fi shfileinfo
	flags := uintptr(shellGetIcon) // SHGFI_ICON（隐含 LARGEICON）
	// SHGetFileInfoW(pszPath, dwFileAttributes, psfi, cbFileInfo, uFlags)
	ret, _, lastErr := procSHGetFileInfo.Call(
		uintptr(unsafe.Pointer(pPath)),
		0,
		uintptr(unsafe.Pointer(&fi)),
		unsafe.Sizeof(fi),
		flags,
	)
	if ret == 0 {
		// 调试用：记录失败原因。
		lastSHGetFileError = "ret=0 lastErr=" + lastErr.Error()
		return 0
	}
	if fi.hIcon == 0 {
		lastSHGetFileError = fmt.Sprintf("ret=%d 但 hIcon=0（可能 flags 或结构布局问题）", ret)
		return 0
	}
	return fi.hIcon
}

// 保存最近一次 SHGetFileInfo 失败信息，供测试/调试。
var lastSHGetFileError string

// hiconToPNG 将 HICON 转换为 PNG 字节（指定目标尺寸）。
// 链路：GetIconInfo → 取色位图 → GetDIBits 读像素 → image.RGBA → png.Encode。
func hiconToPNG(hicon uintptr, size int) ([]byte, error) {
	var ii iconinfo
	ret, _, _ := procGetIconInfo.Call(hicon, uintptr(unsafe.Pointer(&ii)))
	if ret == 0 {
		return nil, fmt.Errorf("GetIconInfo 失败")
	}
	// 释放 mask 位图，color 位图交给 GetDIBits 用完再删。
	if ii.hbmMask != 0 {
		procDeleteObject.Call(ii.hbmMask)
	}
	hbmColor := ii.hbmColor
	if hbmColor == 0 {
		return nil, fmt.Errorf("无色位图")
	}
	defer procDeleteObject.Call(hbmColor)

	// 读取位图尺寸。Win32 BITMAP 结构：bmType/bmWidth/bmHeight/bmWidthBytes(LONG×4)
	// + bmPlanes/bmBitsPixel(WORD×2) + bmBits(LPVOID) = 28 字节（64位）。
	var bmp struct {
		bmType       int32
		bmWidth      int32
		bmHeight     int32
		bmWidthBytes int32
		bmPlanes     uint16
		bmBitsPixel  uint16
		bmBits       uintptr
	}
	procGetObjectW.Call(hbmColor, unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))

	srcW := int(bmp.bmWidth)
	srcH := int(bmp.bmHeight)
	// icon 位图高度是宽度的 2 倍（含 mask），色位图高度正常。
	iconH := srcH
	if iconH > srcW*2 {
		iconH = srcH / 2
	}
	// 尺寸为零保护：GetObjectW 失败或异常位图时直接放弃。
	if srcW <= 0 || iconH <= 0 {
		return nil, fmt.Errorf("位图尺寸异常 %dx%d", srcW, iconH)
	}

	// 准备 BITMAPINFO 请求 32 位 BGRA 像素。
	var bi struct {
		biSize          uint32
		biWidth         int32
		biHeight        int32
		biPlanes        uint16
		biBitCount      uint16
		biCompression   uint32
		biSizeImage     uint32
		biXPelsPerMeter int32
		biYPelsPerMeter int32
		biClrUsed       uint32
		biClrImportant  uint32
	}
	bi.biSize = uint32(unsafe.Sizeof(bi))
	bi.biWidth = int32(srcW)
	bi.biHeight = int32(iconH) // 正数 = 自下而上
	bi.biPlanes = 1
	bi.biBitCount = 32
	bi.biCompression = 0 // BI_RGB

	pixelLen := srcW * iconH * 4
	pixels := make([]byte, pixelLen)

	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	hdcMem, _, _ := procCreateCompatibleDC.Call(hdc)
	defer procDeleteDC.Call(hdcMem)
	procSelectObject.Call(hdcMem, hbmColor)

	ok, _, _ := procGetDIBits.Call(
		hdcMem,
		hbmColor,
		0,
		uintptr(iconH),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
	)
	if ok == 0 {
		return nil, fmt.Errorf("GetDIBits 失败")
	}

	// BGRA → RGBA，构建 image.RGBA。
	img := image.NewRGBA(image.Rect(0, 0, srcW, iconH))
	for y := 0; y < iconH; y++ {
		for x := 0; x < srcW; x++ {
			off := (y*srcW + x) * 4
			b := pixels[off]
			g := pixels[off+1]
			r := pixels[off+2]
			a := pixels[off+3]
			// 自下而上 → 翻转 y。
			dstY := iconH - 1 - y
			di := (dstY*srcW + x) * 4
			// 若 alpha 为 0，背景透明即可；否则预乘处理由 PNG 自带 alpha 表达。
			img.Pix[di] = r
			img.Pix[di+1] = g
			img.Pix[di+2] = b
			img.Pix[di+3] = a
		}
	}

	// 缩放到目标尺寸（若不同）。
	final := image.Image(img)
	if srcW != size || iconH != size {
		final = resizeNearest(img, srcW, iconH, size, size)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, final); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// resizeNearest 最近邻缩放（图标小，质量足够且快速）。
func resizeNearest(src *image.RGBA, sw, sh, dw, dh int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	sx := float64(sw) / float64(dw)
	sy := float64(sh) / float64(dh)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			si := (int(float64(y)*sy)*sw + int(float64(x)*sx)) * 4
			di := (y*dw + x) * 4
			if si+3 < len(src.Pix) {
				dst.Pix[di] = src.Pix[si]
				dst.Pix[di+1] = src.Pix[si+1]
				dst.Pix[di+2] = src.Pix[si+2]
				dst.Pix[di+3] = src.Pix[si+3]
			}
		}
	}
	return dst
}

// uwpIconToBase64 通过 IShellItemImageFactory 提取 UWP 应用图标。
// 对应 Python _icon_from_shell_app_id。
func uwpIconToBase64(appID string) string {
	parseName := "shell:AppsFolder\\" + appID
	if dataURL := packageIconToBase64(appID); dataURL != "" {
		return dataURL
	}
	if dataURL := shellNamespaceIconToBase64(parseName); dataURL != "" {
		return dataURL
	}

	ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	defer ole.CoUninitialize()

	// SHCreateItemFromParsingName 需要 shell32，但 go-ole 不直接暴露。
	// 用 Shell.Application 的 Namespace + Items 难拿位图。
	// 改用 IShellItemImageFactory：通过 CoCreateInstance 创建，或用 SHCreateItemFromParsingName。
	// 这里用 syscall 直接调 SHCreateItemFromParsingName。
	pName, _ := windows.UTF16PtrFromString(parseName)

	// IID_IShellItem: 43826d1e-e718-42ee-bc55-a1e268c37e95
	shellItemIID := syscall.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x68, 0xc3, 0x7e, 0x95}}
	// IID_IShellItemImageFactory: bcc18b79-ba16-442f-80c4-8a59c30c463b
	factoryIID := syscall.GUID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x04, 0x63, 0x3b}}

	procSHCreateItemFromParsingName := shell32.NewProc("SHCreateItemFromParsingName")
	var shellItem unsafe.Pointer
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(pName)),
		0,
		uintptr(unsafe.Pointer(&shellItemIID)),
		uintptr(unsafe.Pointer(&shellItem)),
	)
	if hr != 0 || shellItem == nil {
		return ""
	}
	defer iunknownRelease(shellItem)

	// QueryInterface 拿 IShellItemImageFactory —— 直接通过 IUnknown vtable[0] 调用，
	// 因为 go-ole 的 QueryInterface 强制返回 *IDispatch，不适合非自动化接口。
	var factory unsafe.Pointer
	qiAddr := iunknownVtable(shellItem, 0) // QueryInterface = vtable[0]
	hr, _, _ = syscall.Syscall6(qiAddr, 4,
		uintptr(shellItem),
		uintptr(unsafe.Pointer(&factoryIID)),
		uintptr(unsafe.Pointer(&factory)),
		0, 0, 0,
	)
	if hr != 0 || factory == nil {
		return ""
	}
	defer iunknownRelease(factory)

	// GetImage(size, flags, *hbitmap) —— vtable 第 4 个方法（索引 3）。
	// flags = SIIGBF_ICONONLY(0x1) | SIIGBF_BIGGERSIZEOK(0x4) = 0x5
	const siigbf = 0x5
	var hbitmap uintptr
	getImageAddr := iunknownVtable(factory, 3)
	type sizeT struct{ CX, CY int32 }
	sz := sizeT{CX: 48, CY: 48}
	hr, _, _ = syscall.Syscall6(getImageAddr, 4,
		uintptr(factory),
		uintptr(unsafe.Pointer(&sz)),
		uintptr(siigbf),
		uintptr(unsafe.Pointer(&hbitmap)),
		0, 0,
	)
	if hr != 0 || hbitmap == 0 {
		return ""
	}
	defer procDeleteObject.Call(hbitmap)

	pngBytes, err := hbitmapToPNG(hbitmap)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
}

// shellNamespaceIconToBase64 用 Shell PIDL 提取 AppsFolder 项的图标。
// UWP/AUMID 项通常不支持直接通过 SHCreateItemFromParsingName 请求
// IShellItem，因此先解析为 PIDL，再交给 SHGetFileInfoW。
func shellNamespaceIconToBase64(parseName string) string {
	pName, err := windows.UTF16PtrFromString(parseName)
	if err != nil {
		return ""
	}
	var pidl uintptr
	var attributes uint32
	hr, _, _ := procSHParseDisplayName.Call(
		uintptr(unsafe.Pointer(pName)),
		0,
		uintptr(unsafe.Pointer(&pidl)),
		0,
		uintptr(unsafe.Pointer(&attributes)),
	)
	if hr != 0 || pidl == 0 {
		return ""
	}
	defer ole.CoTaskMemFree(pidl)

	var fi shfileinfo
	const shgfiPIDL = 0x000000008
	ret, _, _ := procSHGetFileInfo.Call(
		pidl,
		0,
		uintptr(unsafe.Pointer(&fi)),
		unsafe.Sizeof(fi),
		shellGetIcon|shgfiPIDL,
	)
	if ret == 0 || fi.hIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(fi.hIcon)
	pngBytes, err := hiconToPNG(fi.hIcon, 48)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
}

// packageIconToBase64 从当前用户的 AppModel 包注册信息和 AppxManifest
// 读取应用清单中的方形图标。它覆盖了不能被 SHParseDisplayName 直接
// 解析的 Microsoft Store 应用。
func packageIconToBase64(appID string) string {
	packageKey, packageID, root := findPackageRoot(appID)
	if packageKey == 0 || packageID == "" || root == "" {
		return ""
	}
	defer packageKey.Close()

	manifestPath := filepath.Join(root, "AppxManifest.xml")
	manifest, err := os.Open(manifestPath)
	if err != nil {
		return ""
	}
	defer manifest.Close()

	wantedApp := ""
	if marker := strings.IndexByte(appID, '!'); marker >= 0 {
		wantedApp = appID[marker+1:]
	}
	logos := manifestLogos(manifest, wantedApp)
	for _, logo := range logos {
		if dataURL := readPackageLogo(root, logo); dataURL != "" {
			return dataURL
		}
	}
	return ""
}

func findPackageRoot(appID string) (registry.Key, string, string) {
	base := appID
	if marker := strings.IndexByte(base, '!'); marker >= 0 {
		base = base[:marker]
	}
	base = strings.ToLower(strings.TrimSpace(base))
	if base == "" {
		return 0, "", ""
	}

	const packagePath = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
	rootKey, err := registry.OpenKey(registry.CURRENT_USER, packagePath, registry.READ)
	if err != nil {
		return 0, "", ""
	}
	defer rootKey.Close()
	names, err := rootKey.ReadSubKeyNames(-1)
	if err != nil {
		return 0, "", ""
	}
	for _, name := range names {
		packageIDName := strings.ToLower(name)
		if !packageMatchesAppID(packageIDName, base) {
			continue
		}
		key, err := registry.OpenKey(rootKey, name, registry.READ)
		if err != nil {
			continue
		}
		packageID, _, _ := key.GetStringValue("PackageID")
		root, _, _ := key.GetStringValue("PackageRootFolder")
		if root == "" {
			root = filepath.Join(os.Getenv("ProgramFiles"), "WindowsApps", name)
		}
		if packageID != "" && root != "" {
			return key, packageID, root
		}
		key.Close()
	}
	return 0, "", ""
}

func packageMatchesAppID(packageID, appBase string) bool {
	if strings.HasPrefix(packageID, appBase+"_") {
		return true
	}
	// AUMIDs use PackageName_PublisherId while package registry keys use
	// PackageName_Version_Architecture_ResourceId__PublisherId.
	marker := strings.LastIndexByte(appBase, '_')
	if marker <= 0 || marker == len(appBase)-1 {
		return false
	}
	packageName := appBase[:marker]
	publisherID := appBase[marker+1:]
	return strings.HasPrefix(packageID, packageName+"_") &&
		strings.HasSuffix(packageID, "__"+publisherID)
}

type manifestLogo struct {
	Path  string
	AppID string
}

// manifestLogos keeps XML parsing namespace-agnostic because Appx manifests
// mix default, uap and desktop namespaces across package versions.
func manifestLogos(file *os.File, wantedApp string) []string {
	decoder := xml.NewDecoder(file)
	currentApp := ""
	logos := []string{}
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local == "Application" {
				currentApp = xmlAttribute(element.Attr, "Id")
			}
			if element.Name.Local != "VisualElements" {
				continue
			}
			path := xmlAttribute(element.Attr, "Square44x44Logo")
			if path == "" {
				path = xmlAttribute(element.Attr, "Square150x150Logo")
			}
			if path == "" {
				path = xmlAttribute(element.Attr, "Logo")
			}
			if path != "" && (wantedApp == "" || strings.EqualFold(currentApp, wantedApp)) {
				logos = append(logos, path)
			}
		}
	}
	return logos
}

func xmlAttribute(attributes []xml.Attr, name string) string {
	for _, attribute := range attributes {
		if attribute.Name.Local == name {
			return strings.TrimSpace(attribute.Value)
		}
	}
	return ""
}

func readPackageLogo(root, logo string) string {
	logo = filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(logo), `\`, "/"))
	logo = filepath.Clean(logo)
	if logo == "." || filepath.IsAbs(logo) || strings.HasPrefix(logo, ".."+string(filepath.Separator)) {
		return ""
	}
	path := filepath.Join(root, logo)
	candidates := []string{path, filepath.Join(root, "images", logo), filepath.Join(root, "Assets", logo)}
	ext := filepath.Ext(path)
	for _, candidate := range append([]string(nil), candidates...) {
		if ext != "" {
			matches, _ := filepath.Glob(strings.TrimSuffix(candidate, ext) + "*" + ext)
			candidates = append(candidates, matches...)
			// filepath.Glob is case-sensitive on some Windows Go runtimes,
			// while Appx manifest resource names are case-insensitive.
			if entries, err := os.ReadDir(filepath.Dir(candidate)); err == nil {
				prefix := strings.ToLower(strings.TrimSuffix(filepath.Base(candidate), ext))
				for _, entry := range entries {
					name := entry.Name()
					if !entry.IsDir() && strings.HasPrefix(strings.ToLower(strings.TrimSuffix(name, ext)), prefix) && strings.EqualFold(filepath.Ext(name), ext) {
						candidates = append(candidates, filepath.Join(filepath.Dir(candidate), name))
					}
				}
			}
		}
	}
	for _, candidate := range candidates {
		if strings.EqualFold(filepath.Ext(candidate), ".png") {
			if content, err := os.ReadFile(candidate); err == nil && len(content) > 8 {
				return "data:image/png;base64," + base64.StdEncoding.EncodeToString(content)
			}
		}
	}
	return ""
}

func registeredAppIconToBase64(appID string) string {
	base := strings.TrimSuffix(strings.TrimSpace(appID), filepath.Ext(appID))
	base = strings.ToLower(base)
	known := map[string]string{"chrome": "chrome.exe", "msedge": "msedge.exe"}
	candidates := []string{base + ".exe"}
	if name, ok := known[base]; ok {
		candidates = append([]string{name}, candidates...)
	}
	const appPaths = `Software\Microsoft\Windows\CurrentVersion\App Paths`
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		root, err := registry.OpenKey(hive, appPaths, registry.READ)
		if err != nil {
			continue
		}
		subkeys, _ := root.ReadSubKeyNames(-1)
		for _, subkey := range subkeys {
			match := false
			for _, candidate := range candidates {
				if strings.EqualFold(subkey, candidate) {
					match = true
					break
				}
			}
			if !match {
				continue
			}
			key, err := registry.OpenKey(root, subkey, registry.READ)
			if err != nil {
				continue
			}
			executable, _, _ := key.GetStringValue("")
			key.Close()
			if icon := fileIconToBase64(executable); icon != "" {
				root.Close()
				return icon
			}
		}
		root.Close()
	}
	return ""
}

// iunknownVtable 取 COM 对象 vtable 中第 index 个方法地址。
// COM 对象首字段是指向 vtable 的指针，vtable 前 3 项是 IUnknown 方法。
// 指针全程以 unsafe.Pointer 保存，只在真正调用 syscall 时才转 uintptr，
// 避免 uintptr→unsafe.Pointer 的反向转换（go vet unsafeptr 会判为误用）。
func iunknownVtable(comObj unsafe.Pointer, index int) uintptr {
	vtable := *(*unsafe.Pointer)(comObj)
	return *(*uintptr)(unsafe.Add(vtable, uintptr(index)*unsafe.Sizeof(uintptr(0))))
}

// iunknownRelease 调用 IUnknown::Release（vtable[2]）。
func iunknownRelease(comObj unsafe.Pointer) {
	releaseAddr := iunknownVtable(comObj, 2)
	syscall.Syscall(releaseAddr, 1, uintptr(comObj), 0, 0)
}

// hbitmapToPNG 将 HBITMAP（32位 BGRA）转为 PNG。
func hbitmapToPNG(hbm uintptr) ([]byte, error) {
	var bmp struct {
		bmType       int32
		bmWidth      int32
		bmHeight     int32
		bmWidthBytes int32
		bmPlanes     uint16
		bmBitsPixel  uint16
		bmBits       uintptr
	}
	procGetObjectW.Call(hbm, unsafe.Sizeof(bmp), uintptr(unsafe.Pointer(&bmp)))
	if bmp.bmWidth == 0 || bmp.bmHeight == 0 {
		return nil, fmt.Errorf("空位图")
	}
	w := int(bmp.bmWidth)
	h := int(bmp.bmHeight)

	var bi struct {
		biSize          uint32
		biWidth         int32
		biHeight        int32
		biPlanes        uint16
		biBitCount      uint16
		biCompression   uint32
		biSizeImage     uint32
		biXPelsPerMeter int32
		biYPelsPerMeter int32
		biClrUsed       uint32
		biClrImportant  uint32
	}
	bi.biSize = uint32(unsafe.Sizeof(bi))
	bi.biWidth = int32(w)
	bi.biHeight = int32(h)
	bi.biPlanes = 1
	bi.biBitCount = 32

	pixels := make([]byte, w*h*4)
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	hdcMem, _, _ := procCreateCompatibleDC.Call(hdc)
	defer procDeleteDC.Call(hdcMem)
	procSelectObject.Call(hdcMem, hbm)
	ok, _, _ := procGetDIBits.Call(hdcMem, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if ok == 0 {
		return nil, fmt.Errorf("GetDIBits 失败")
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 4
			b := pixels[off]
			g := pixels[off+1]
			r := pixels[off+2]
			a := pixels[off+3]
			dstY := h - 1 - y
			di := (dstY*w + x) * 4
			img.Pix[di] = r
			img.Pix[di+1] = g
			img.Pix[di+2] = b
			img.Pix[di+3] = a
		}
	}
	_ = color.RGBAModel
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
