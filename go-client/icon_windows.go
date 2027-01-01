//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	ole32   = windows.NewLazySystemDLL("ole32.dll")

	procSHGetFileInfo        = shell32.NewProc("SHGetFileInfoW")
	procSHParseDisplayName   = shell32.NewProc("SHParseDisplayName")
	procSHDefExtractIconW    = shell32.NewProc("SHDefExtractIconW")
	procSHGetImageList       = shell32.NewProc("SHGetImageList")
	procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	procCLSIDFromString      = ole32.NewProc("CLSIDFromString")
	procDestroyIcon          = user32.NewProc("DestroyIcon")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procGetIconInfo          = user32.NewProc("GetIconInfo")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procGetObjectW           = gdi32.NewProc("GetObjectW")
	procGetDIBits            = gdi32.NewProc("GetDIBits")
	procLoadLibraryExW       = kernel32.NewProc("LoadLibraryExW")
	procFreeLibrary          = kernel32.NewProc("FreeLibrary")
	procEnumResourceNamesW   = kernel32.NewProc("EnumResourceNamesW")
	procFindResourceW        = kernel32.NewProc("FindResourceW")
	procSizeofResource       = kernel32.NewProc("SizeofResource")
	procLoadResource         = kernel32.NewProc("LoadResource")
	procRtlMoveMemory        = kernel32.NewProc("RtlMoveMemory")
)

const (
	shellGetIcon      = 0x000000100 // SHGFI_ICON
	shgfiDisplayName  = 0x000000200 // SHGFI_DISPLAYNAME
	shgfiIconLocation = 0x000001000 // SHGFI_ICONLOCATION：只查图标所在的资源文件与序号
	shgfiPIDL         = 0x000000008 // SHGFI_PIDL：第一个参数是 PIDL 而不是路径
	shgfiUseAttrs     = 0x000000010 // SHGFI_USEFILEATTRIBUTES: ask for the file type without opening its target.
)

const (
	loadLibraryAsDatafile      = 0x00000002 // LOAD_LIBRARY_AS_DATAFILE：只当数据读，不执行任何代码
	loadLibraryAsImageResource = 0x00000020 // LOAD_LIBRARY_AS_IMAGE_RESOURCE：按镜像映射，资源接口照常可用
	rtGroupIcon                = 14         // RT_GROUP_ICON：图标组目录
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

// invalidateIconCache 清掉进程内与磁盘缓存里指定目标的图标。
// 修改目标路径后旧图标必须作废，否则会显示上一个程序的图标。
func (a *App) invalidateIconCache(targets []string) error {
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		key := strings.TrimSpace(target)
		if key != "" {
			seen[key] = true
			iconCache.Delete(iconCacheKey(key))
		}
	}
	db := a.currentDB()
	if len(seen) == 0 || db == nil {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("DELETE FROM icon_cache WHERE key IN (?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for key := range seen {
		if _, err = stmt.Exec(iconCacheKey(key), key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// clearIconMemoryCache 清空进程内图标缓存（重置或恢复数据库后调用）。
func clearIconMemoryCache() {
	iconCache.Range(func(key, _ any) bool {
		iconCache.Delete(key)
		return true
	})
}

// GetIconBase64 提取一个快捷方式的图标，返回 data:image/png;base64,... 字符串。
// 前端用 <img src> 直接渲染。命中缓存时 O(1)。
// 两级缓存：进程内 sync.Map + SQLite icon_cache 表，重启后无需重新提取。
// name 是条目显示名：AppsFolder 里的桌面程序靠它找回开始菜单快捷方式，以取到高清图标。
// 对应 Python icon_utils.shortcut_icon 的提取逻辑。
func (a *App) GetIconBase64(exePath, lnkPath, sourceType, name string) string {
	// 选取主目标：优先 exe，其次 lnk。
	target := exePath
	if target == "" {
		target = lnkPath
	}
	if target == "" {
		return ""
	}
	// Preview is transient: never queue database writes ahead of the snapshot.
	if sourceType == "desktop_preview" {
		if isShellVirtualPath(target) {
			icon, _ := extractIconDataURL(target, "", "desktop_shell", name, target)
			return icon
		}
		if isDesktopLink(target) {
			return desktopLinkIcon(target)
		}
		return desktopFileIcon(target)
	}
	// key 带尺寸版本号：提取规格升级后旧缓存自然失效，由 VACUUM 清理孤儿行。
	cacheKey := iconCacheKey(target)
	// 系统命令的图标写在命令定义里，不随磁盘上的文件走：只放内存，不落盘。
	// 落了盘的话，以后换一个图标序号，旧图会一直顶着新定义显示。
	// 文件搜索结果、切换窗口列表里的程序这类临时条目（见 isAdHocIconSource）：两边都不缓存。
	adHoc := isAdHocIconSource(sourceType)
	memoryOnly := sourceType == "system" || adHoc
	if v, ok := iconCache.Load(cacheKey); ok {
		s, _ := v.(string)
		return s
	}
	if !memoryOnly {
		if stored, ok := a.loadIconFromDisk(cacheKey); ok {
			iconCache.Store(cacheKey, stored)
			return stored
		}
	}

	dataURL, upscaled := extractIconDataURL(exePath, lnkPath, sourceType, name, target)
	// 空结果同样落缓存：目标文件已删除的条目不值得每次启动重试。
	// 「放大的小图」只留在内存里：下次启动会重试更高清的来源，不让一次不理想的解析被永久固化。
	if isDesktopLink(target) && !memoryOnly {
		// Finish link writes before a subsequent refresh can invalidate them.
		// A disconnected target should be retried the next time GGDesk starts.
		if db := a.currentDB(); db != nil && dataURL != "" {
			_, _ = db.Exec("INSERT OR REPLACE INTO icon_cache (key, data_url) VALUES (?, ?)", cacheKey, dataURL)
		}
	} else if (dataURL == "" || !upscaled) && !memoryOnly {
		a.storeIconOnDisk(cacheKey, dataURL)
	}
	if !adHoc {
		iconCache.Store(cacheKey, dataURL)
	}
	return dataURL
}

// isAdHocIconSource 判断图标请求是不是来自临时条目：文件搜索结果（file）和切换窗口列表里的程序（window）。
// 它们不是库里的快捷方式，搜过的文件五花八门，图标既不落盘也不进进程缓存（只会越攒越大）；
// 界面自己记着这一次会话里取到的图。碰巧和库里某条快捷方式同一个文件时，照样能用到它已缓存的图。
func isAdHocIconSource(sourceType string) bool {
	return sourceType == "file" || sourceType == "window"
}

// extractIconDataURL 是不带缓存的图标提取，按清晰度从高到低依次尝试各条来源。
// target 是主目标（exe 优先，其次 lnk）。第二个返回值表示这是「放大的小图」。
func extractIconDataURL(exePath, lnkPath, sourceType, name, target string) (dataURL string, upscaled bool) {
	if isDesktopLink(target) {
		return desktopLinkIcon(target), false
	}
	if sourceType == "desktop_shell" && isShellVirtualPath(target) {
		withComShell(func() { dataURL = shellNamespaceIconToBase64(strings.TrimPrefix(target, "shell:")) })
		return dataURL, false
	}
	if sourceType == "desktop_file" || sourceType == "folder" {
		return desktopFileIcon(target), false
	}
	// 系统命令的图标写在命令定义里（系统资源、Shell 命名空间项或目标文件），不走文件提取。
	if sourceType == "system" {
		cmd, ok := lookupSystemCommand(target)
		if !ok {
			return "", false
		}
		return systemCommandIconToBase64(cmd), false
	}
	// 开始菜单条目的 ID 常以已知文件夹 GUID 开头（"{1AC14E77-…}\cmd.exe"）：展开成真实路径后
	// 直接走原生图标提取，比 Shell 给命名空间项的 32px 小图清晰得多。
	if real := expandKnownFolderPrefix(target); real != target {
		dataURL = fileIconToBase64(real)
	}
	if dataURL == "" && sourceType == "uwp" && !looksLikeFilesystemPath(target) {
		// 真 UWP：先走包清单 / 开始菜单快捷方式。
		dataURL, upscaled = uwpIconToBase64(target, name)
		if dataURL == "" {
			// 部分 AppsFolder 条目是传统桌面程序注册项，通过 App Paths 注册表项找到真实 exe 后继续使用原生图标提取。
			dataURL = registeredAppIconToBase64(target)
		}
	}
	if dataURL == "" {
		// exe / lnk / 文件夹：直接从图标资源提取。
		dataURL = fileIconToBase64(target)
	}
	if dataURL == "" && lnkPath != "" && lnkPath != target {
		// 兜底：用 lnk 文件自身的图标。
		dataURL = fileIconToBase64(lnkPath)
	}
	if dataURL == "" {
		// 最后按显示名找开始菜单里的同名快捷方式（.lnk / .url）：目标本身提不出图标时
		// （steam:// / 网页地址、已失效的路径），同名快捷方式往往还留着正确的图标。
		if img := startMenuShortcutImage(name); img != nil {
			dataURL, _ = pngDataURL(scaleIconTo(img, launcherIconSize))
		}
	}
	return dataURL, upscaled
}

// iconCacheKey 图标缓存的键：版本前缀 + 目标路径。
func iconCacheKey(target string) string {
	return iconCacheVersion + "|" + target
}

// knownFolderGUIDLen 是 "{XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}" 的长度。
const knownFolderGUIDLen = 38

// expandKnownFolderPrefix 把 "{1AC14E77-…}\cmd.exe" 这种以已知文件夹 GUID 开头的写法展开成真实路径。
// 开始菜单条目在 AppsFolder 里的 ID 就长这样：ShellExecute 和图标提取都不认，
// 按 GUID 查到文件夹后把后面的相对路径拼回去即可。不是这种写法或查不到文件夹时原样返回。
func expandKnownFolderPrefix(target string) string {
	if len(target) < knownFolderGUIDLen || target[0] != '{' || target[knownFolderGUIDLen-1] != '}' {
		return target
	}
	rest := target[knownFolderGUIDLen:]
	if rest != "" && rest[0] != '\\' {
		return target
	}
	guidText, err := syscall.UTF16PtrFromString(target[:knownFolderGUIDLen])
	if err != nil {
		return target
	}
	var folderID windows.GUID
	ret, _, _ := procCLSIDFromString.Call(uintptr(unsafe.Pointer(guidText)), uintptr(unsafe.Pointer(&folderID)))
	if ret != 0 {
		return target
	}
	var pathPtr *uint16
	ret, _, _ = procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&folderID)), 0, 0, uintptr(unsafe.Pointer(&pathPtr)))
	if ret != 0 || pathPtr == nil {
		return target
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(pathPtr)))
	folder := windows.UTF16PtrToString(pathPtr)
	if folder == "" {
		return target
	}
	return filepath.Join(folder, rest)
}

// loadIconFromDisk 从 icon_cache 表读缓存；表可能尚不存在，失败按未命中处理。
func (a *App) loadIconFromDisk(key string) (string, bool) {
	db := a.currentDB()
	if db == nil {
		return "", false
	}
	var stored string
	err := db.QueryRow(`SELECT data_url FROM icon_cache WHERE key = ?`, key).Scan(&stored)
	if err != nil {
		return "", false
	}
	return stored, true
}

// storeIconOnDisk 异步写盘，失败静默：缓存只是加速，不值得打断用户。
func (a *App) storeIconOnDisk(key, dataURL string) {
	db := a.currentDB()
	if db == nil || key == "" {
		return
	}
	go func() {
		_, _ = db.Exec(`INSERT OR REPLACE INTO icon_cache (key, data_url) VALUES (?, ?)`, key, dataURL)
	}()
}

// launcherIconSize 是图标缓存的输出边长（像素）。
// 取启动页允许的最大图标尺寸（设置里的滑块上限）：显示尺寸更小时由浏览器等比缩小，
// 这样 64px 档位不会拿 48px 的图去糊化放大。
const launcherIconSize = 64

// iconSourceSizes 是读不到图标组目录时（.ico 文件之类）向图标资源要尺寸的顺序。
// SHDefExtractIconW 在请求的尺寸不存在时不会报错，而是拿别的尺寸缩一张顶上，照样返回 S_OK，
// 所以这条兜底路径拿到的是不是原图无从判断；能用目录判断的都走 nativeIconSizes。
var iconSourceSizes = []int{launcherIconSize, 96, 128, 256, 48, 32}

// fileIconToBase64 提取 exe/lnk/文件夹图标并规格化为启动页尺寸的 PNG。
// 数据源优先用文件自带的图标资源（原生 48px 最贴合显示尺寸），
// 文件夹等没有图标资源的目标再退回系统为它选定的图标。
func fileIconToBase64(path string) string {
	img := fileIconImage(path)
	if img == nil {
		return ""
	}
	dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize))
	if err != nil {
		return ""
	}
	return dataURL
}

// fileIconImage 取文件的图标原图：先用文件自带的图标资源，
// 没有的话（文件夹、.url 这类由 Shell 分配图标的目标）退回系统图像缓存里的 32px 小图标。
func fileIconImage(path string) *image.RGBA {
	if img := bestIconImage(path); img != nil {
		return img
	}
	if hicon := extractHIcon(path); hicon != 0 {
		img, _ := hiconToRGBA(hicon)
		procDestroyIcon.Call(hicon)
		return visibleIcon(img)
	}
	return nil
}

// bestIconImage 取文件的最佳图标原图（不缩放）：文件自己的图标资源，
// 没有资源可取时（文件夹、.msc 这类由 Shell 分配图标的目标）退回系统为它选定的图标。
// 按文件直接取到的只有小图时（.html / .url 这类文件类型图标常只给 32px），
// 也去问一次图标所在的资源文件——那里往往有更大的原图。
func bestIconImage(path string) *image.RGBA {
	img := bestIconResource(path, 0)
	if img == nil {
		return systemAssignedIcon(path)
	}
	if imageEdge(img) < launcherIconSize {
		if assigned := systemAssignedIcon(path); assigned != nil && imageEdge(assigned) > imageEdge(img) {
			return assigned
		}
	}
	return img
}

// imageEdge 返回图像的短边像素数。
func imageEdge(img *image.RGBA) int {
	return min(img.Rect.Dx(), img.Rect.Dy())
}

// bestIconResource 取「资源文件, 序号」的最佳图标原图（不缩放）。
// 先读图标组目录，从真实存在的尺寸里挑原图；读不到目录时退回逐个尺寸去要，拿到什么算什么。
// 没有可见内容的图一律当取不到（见 visibleIcon），免得空图占着位置不让调用方走兜底。
func bestIconResource(location string, index int) *image.RGBA {
	near, high := iconSourceCandidates(nativeIconSizes(location, index), launcherIconSize)
	if near != 0 {
		nearImage := visibleIcon(defExtractImage(location, index, near))
		highImage := nearImage
		if high > near {
			highImage = visibleIcon(defExtractImage(location, index, high))
		}
		switch {
		case nearImage == nil && highImage == nil: // 都要不到，走下面的兜底
		case highImage == nil, high == near:
			return nearImage
		case nearImage == nil:
			return highImage
		case preferHighResIcon(nearImage, highImage):
			return highImage
		default:
			return nearImage
		}
	}
	for _, size := range iconSourceSizes {
		if img := visibleIcon(defExtractImage(location, index, size)); img != nil {
			return img
		}
	}
	return nil
}

// visibleIcon 把 nil 和没有可见内容的图统一成 nil，其余原样返回。
// imageres.dll 里有几组图标只剩一张 16px 的空图（Windows 11 的 #10、#222–#224 等），
// 照常提取照样「成功」，交出去的是一张全透明的图，启动页上就是一个空格子；
// 当成取不到，调用方才会去走别的来源。
func visibleIcon(img *image.RGBA) *image.RGBA {
	if img == nil || !imageHasInk(img) {
		return nil
	}
	return img
}

// iconSourceCandidates 从图标组里真实存在的尺寸里挑两张原图（用哪张见 bestIconResource）：
// near 是不小于目标的最小尺寸（原生 64 直接用，80 / 96 自己缩；全都偏小时取最大的一张放大），
// high 是不小于目标两倍的最小尺寸（128 / 256 这类高清图，自己缩下去边缘最平滑）。
// 没有那样的高清图时 high 为 0；没有可用尺寸时两者都是 0；两者可能是同一张。
func iconSourceCandidates(sizes []int, target int) (near, high int) {
	if len(sizes) == 0 {
		return 0, 0
	}
	ordered := slices.Clone(sizes)
	slices.Sort(ordered)
	near, high = ordered[len(ordered)-1], 0
	for _, size := range ordered {
		if size >= target && near > size {
			near = size
		}
		if size >= target*2 && (high == 0 || high > size) {
			high = size
		}
	}
	return near, high
}

// preferHighResIcon 决定两张原图里该用高清图还是贴着目标尺寸的那张（都缩到目标尺寸后比）。
// 差得不多，说明后一张是照着高清图认真做的，直接用它（文本文档的细描边就是按 64px 画的，缩出来的偏粗）；
// 差了一截，多半是工具粗制的中间尺寸（CLion、雷神加速器的 64px 圆角带锯齿），用高清图自己缩；
// 差得离谱则是另一套画面（Notepad++ 的 64px 是单独手绘的，比缩 128px 清楚），还是信原生。
func preferHighResIcon(near, high *image.RGBA) bool {
	if near == nil || high == nil {
		return near == nil // 缺了贴着目标尺寸的那张，能用的只剩高清图
	}
	difference := iconPixelDiff(scaleIconTo(near, launcherIconSize), scaleIconTo(high, launcherIconSize))
	return difference > iconSourceTolerance && difference <= iconRedrawLimit
}

const (
	// 两张原图缩到目标尺寸后的平均像素差（RGBA 各通道绝对差的平均，0~255）的下界与上界。
	// 在本机 35 个两种尺寸都有的图标上实测：认真做的 ≤ 1.6，粗制的 2.5~4.5，另一套画面的 25。
	iconSourceTolerance = 2.0
	iconRedrawLimit     = 12.0
)

// iconPixelDiff 返回两张同尺寸预乘图像的平均像素差（RGBA 四个通道一起算）。
func iconPixelDiff(a, b *image.RGBA) float64 {
	if a == nil || b == nil || a.Rect.Dx() != b.Rect.Dx() || a.Rect.Dy() != b.Rect.Dy() {
		return 256
	}
	total := 0
	for i := 0; i+3 < len(a.Pix) && i+3 < len(b.Pix); i += 4 {
		for c := 0; c < 4; c++ {
			total += absDiff(int(a.Pix[i+c]), int(b.Pix[i+c]))
		}
	}
	return float64(total) / float64(a.Rect.Dx()*a.Rect.Dy()*4)
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// defExtractImage 向图标资源要一张指定尺寸的原图并转成 RGBA。
// 拿不到、或系统给的尺寸对不上（说明它悄悄换了别的尺寸）时返回 nil。
func defExtractImage(location string, index, size int) *image.RGBA {
	hicon := defExtractIcon(location, index, size)
	if hicon == 0 {
		return nil
	}
	defer procDestroyIcon.Call(hicon)
	img, err := hiconToRGBA(hicon)
	if err != nil || img.Rect.Dx() != size || img.Rect.Dy() != size {
		return nil
	}
	return img
}

// nthResourceName 配合 EnumResourceNamesW：数到第 target 个资源时记下它的名字并停止枚举。
type nthResourceName struct {
	target int
	seen   int
	found  uintptr
}

// syscall.NewCallback 的回调总数有上限，只在包初始化时注册一次。
var nthResourceNameCallback = syscall.NewCallback(func(_, _, name, param uintptr) uintptr {
	// 参数是 Windows 递过来的uintptr，先经过一层 *unsafe.Pointer 再解引用（vet 认这种写法）。
	state := (*nthResourceName)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if state.seen == state.target {
		state.found = name
		return 0 // 返回 0 让 EnumResourceNamesW 停止枚举
	}
	state.seen++
	return 1
})

// nativeIconSizes 读「资源文件」里第 index 组图标的目录（index 为负数时是资源 ID），
// 返回真实存在的方形尺寸，升序；读不到（不是带图标资源的文件）时返回 nil。
// 必须问目录：SHDefExtractIconW 在请求的尺寸不存在时会拿别的尺寸缩一张顶上，照样返回 S_OK，
// 123云盘没有 64px 原图，照它要 64px 拿到的其实是系统从 256px 缩出来的。
func nativeIconSizes(location string, index int) []int {
	pLocation, err := windows.UTF16PtrFromString(location)
	if err != nil {
		return nil
	}
	// 只当数据读：不执行这个文件里的任何代码。
	module, _, _ := procLoadLibraryExW.Call(
		uintptr(unsafe.Pointer(pLocation)),
		0,
		loadLibraryAsDatafile|loadLibraryAsImageResource,
	)
	if module == 0 {
		return nil
	}
	defer procFreeLibrary.Call(module)

	var name uintptr
	if index < 0 {
		name = uintptr(-index)
	} else {
		state := nthResourceName{target: index}
		procEnumResourceNamesW.Call(module, rtGroupIcon, nthResourceNameCallback, uintptr(unsafe.Pointer(&state)))
		runtime.KeepAlive(&state)
		if state.found == 0 {
			return nil
		}
		name = state.found
	}
	info, _, _ := procFindResourceW.Call(module, name, rtGroupIcon)
	if info == 0 {
		return nil
	}
	size, _, _ := procSizeofResource.Call(module, info)
	loaded, _, _ := procLoadResource.Call(module, info)
	// GRPICONDIR 头 6 字节，之后每项 14 字节；一个图标组远用不到 64 KB。
	if loaded == 0 || size < 6+14 || size > 1<<16 {
		return nil
	}
	// 把资源拷进 Go 的切片再解析：句柄不往 unsafe.Pointer 里转。
	data := make([]byte, size)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&data[0])), loaded, size)

	count := int(binary.LittleEndian.Uint16(data[4:6]))
	sizes := make([]int, 0, count)
	for i := 0; i < count && 6+(i+1)*14 <= len(data); i++ {
		entry := data[6+i*14:]
		width, height := int(entry[0]), int(entry[1]) // 宽高写 0 表示 256
		if width == 0 {
			width = 256
		}
		if height == 0 {
			height = 256
		}
		// 只收方形；非方形条目极少见，留给兜底逻辑。
		if width == height {
			sizes = append(sizes, width)
		}
	}
	slices.Sort(sizes)
	return sizes
}

// defExtractIcon 通过 SHDefExtractIconW 从图标资源里取指定尺寸的图标；index 为负数时表示资源 ID。
// 别拿它判断「是不是原图」：尺寸不存在时它不报错，缩一张顶上照样成功。
func defExtractIcon(location string, index, size int) uintptr {
	pLocation, err := windows.UTF16PtrFromString(location)
	if err != nil {
		return 0
	}
	var hicon uintptr
	procSHDefExtractIconW.Call(
		uintptr(unsafe.Pointer(pLocation)),
		uintptr(int64(int32(index))),
		0,
		uintptr(unsafe.Pointer(&hicon)),
		0,
		uintptr(uint32(size)),
	)
	return hicon
}

// systemAssignedIcon 处理「文件自己没有图标资源」的目标（文件夹、部分系统组件）：
// 先问系统这个目标该用哪个图标文件的第几号图标，再去那个资源文件里取原生大图。
func systemAssignedIcon(path string) *image.RGBA {
	fi, ok := shellFileInfo(path, shgfiIconLocation)
	if !ok {
		return nil
	}
	location := strings.Trim(windows.UTF16ToString(fi.szDispName[:]), `"`)
	if location == "" {
		return nil
	}
	return bestIconResource(location, int(fi.iIcon))
}

// Serialize access to the Shell's shared image list during cold start. Native
// resource extraction, resizing and PNG encoding remain concurrent.
var shellFileInfoMu sync.Mutex

// SHGetFileInfoW requires COM on the calling thread, including file and directory lookups.
func shellFileInfo(path string, flags uintptr) (fi shfileinfo, ok bool) {
	pPath, err := windows.UTF16PtrFromString(path)
	if err != nil || path == "" {
		return fi, false
	}
	shellFileInfoMu.Lock()
	defer shellFileInfoMu.Unlock()
	withComShell(func() {
		ret, _, _ := procSHGetFileInfo.Call(
			uintptr(unsafe.Pointer(pPath)), 0, uintptr(unsafe.Pointer(&fi)), unsafe.Sizeof(fi), flags,
		)
		// A busy file-specific handler can return no icon. Keep missing paths
		// missing, but let existing files use the registered type icon.
		if flags == shellGetIcon && fi.hIcon == 0 && filepath.IsAbs(path) {
			if info, statErr := os.Stat(path); statErr == nil {
				attrs := uintptr(windows.FILE_ATTRIBUTE_NORMAL)
				if info.IsDir() {
					attrs = windows.FILE_ATTRIBUTE_DIRECTORY
				}
				ret, _, _ = procSHGetFileInfo.Call(
					uintptr(unsafe.Pointer(pPath)), attrs, uintptr(unsafe.Pointer(&fi)), unsafe.Sizeof(fi), flags|shgfiUseAttrs,
				)
			}
		}
		ok = ret != 0
	})
	return fi, ok
}

// extractHIcon 调 SHGetFileInfoW 获取大图标 HICON（系统图标缓存里的 32px 版本）。
func extractHIcon(path string) uintptr {
	fi, ok := shellFileInfo(path, shellGetIcon)
	if !ok {
		if fi.hIcon != 0 {
			procDestroyIcon.Call(fi.hIcon)
		}
		return 0
	}
	return fi.hIcon
}

// withComShell 把 fn 放在「锁定 OS 线程 + 已初始化 STA COM」的环境里执行。
// Shell 的 COM 接口按线程区分初始化状态，而 goroutine 随时可能被调度到别的线程，
// 不锁线程会出现「同一段代码时灵时不灵」的 CO_E_NOTINITIALIZED。
// COM 已被别的代码以其他模型初始化时不再重复初始化，也不做多余的配平释放。
func withComShell(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE is a successful nested initialization; it also needs a matching release.
	err := windows.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	if err == nil || err == syscall.Errno(windows.S_FALSE) {
		defer windows.CoUninitialize()
	} else if err != syscall.Errno(windows.RPC_E_CHANGED_MODE) {
		return
	}
	fn()
}

// uwpIconToBase64 提取 AppsFolder 条目的图标。条目分两类：真正的应用包
// （图标在包清单的 Logo 里）和注册到 AppsFolder 的桌面程序（图标来自它自己的 exe），
// 所以顺序是：包清单 Logo → 开始菜单同名快捷方式的目标原图 → Shell 小图标 → ImageFactory。
// 第二个返回值表示这是「放大的小图」：调用方不该把这种结果永久缓存。
// 对应 Python _icon_from_shell_app_id。
func uwpIconToBase64(appID, name string) (string, bool) {
	if dataURL := packageIconToBase64(appID); dataURL != "" {
		return dataURL, false
	}
	// 桌面程序在 AppsFolder 里的条目本就来自开始菜单快捷方式、显示名相同；
	// 顺着这条线能直接拿到目标程序的原生大图，而不只是 Shell 给的 32px 小图。
	if img := startMenuShortcutImage(name); img != nil {
		if dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize)); err == nil {
			return dataURL, false
		}
	}
	var result string
	withComShell(func() {
		parseName := "shell:AppsFolder\\" + appID
		if result = shellNamespaceIconToBase64(parseName); result != "" {
			return
		}
		if result = shellFactoryIconToBase64(parseName); result != "" {
			return
		}
	})
	if result != "" {
		return result, true
	}
	return "", false
}

// startMenuShortcutIndex 返回「小写快捷方式名 → 快捷方式路径」的只读索引，进程内只构建一次。
// 同时收录 .lnk 与 .url（Steam 游戏、网页快捷方式都是 .url），同名时 .lnk 优先。
func startMenuShortcutIndex() map[string]string {
	startMenuIndexOnce.Do(func() {
		startMenuIndexValue = buildStartMenuIndex(expandStartMenuRoots())
	})
	return startMenuIndexValue
}

// buildStartMenuIndex 遍历开始菜单目录建立索引。先收 .lnk 再补 .url，
// 两轮扫描保证同名时 .lnk 一定胜出，不依赖目录的遍历顺序。
// 键是文件名，外加 Shell 给的显示名：系统自带的快捷方式文件名多是英文
// （Event Viewer.lnk），开始菜单里显示的却是本地化名称（事件查看器），
// 两个名字都收，才能按条目显示名找回它们。
func buildStartMenuIndex(roots []string) map[string]string {
	index := map[string]string{}
	add := func(key, path string) {
		if key == "" {
			return
		}
		if _, exists := index[key]; !exists {
			index[key] = path
		}
	}
	// 只有带 desktop.ini 的目录才可能给文件起了本地化名字；其余目录的显示名就是文件名，
	// 不必逐个去问 Shell（一次几毫秒，几百个快捷方式就要一秒）。
	localizedDirs := map[string]bool{}
	for _, ext := range []string{".lnk", ".url"} {
		for _, root := range roots {
			_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					if _, iniErr := os.Stat(filepath.Join(path, "desktop.ini")); iniErr == nil {
						localizedDirs[path] = true
					}
					return nil
				}
				if strings.EqualFold(filepath.Ext(path), ext) {
					add(strings.ToLower(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))), path)
					if localizedDirs[filepath.Dir(path)] {
						add(strings.ToLower(strings.TrimSpace(shellDisplayName(path))), path)
					}
				}
				return nil
			})
		}
	}
	return index
}

// shellDisplayName 问 Shell 一个文件的显示名（含快捷方式的本地化名称）；拿不到时返回空。
func shellDisplayName(path string) string {
	fi, ok := shellFileInfo(path, shgfiDisplayName)
	if !ok {
		return ""
	}
	return windows.UTF16ToString(fi.szDispName[:])
}

var (
	startMenuIndexOnce  sync.Once
	startMenuIndexValue = map[string]string{}
)

// warmIconSources 在后台预热开始菜单索引：几百个快捷方式要几百毫秒，
// 启动时就建好，首个图标请求不必等它。
func warmIconSources() {
	go startMenuShortcutIndex()
}

// startMenuShortcutImage 按显示名找开始菜单里的同名快捷方式，取它的图标原图。
// .lnk 走快捷方式的图标位置 / 目标程序；.url 读 [InternetShortcut] 的 IconFile。
func startMenuShortcutImage(name string) *image.RGBA {
	shortcut, ok := startMenuShortcutIndex()[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil
	}
	if strings.EqualFold(filepath.Ext(shortcut), ".url") {
		return internetShortcutImage(shortcut)
	}
	location, index := shortcutIconSource(shortcut)
	if img := iconResourceImage(location, index); img != nil {
		return img
	}
	// Windows Installer 的"通告快捷方式"没有普通的目标路径，让 Shell 直接报出它的图标位置。
	return systemAssignedIcon(shortcut)
}

// shortcutTargetIcon 取 .lnk 指向程序的图标原图：优先用快捷方式自带的图标位置，
// 没有单独设置时用它的目标文件。
func shortcutTargetIcon(lnk string) *image.RGBA {
	location, index, target := shortcutIconPaths(lnk)
	if img := localLinkResource(lnk, location, index); img != nil {
		return img
	}
	if index != 0 || !strings.EqualFold(location, target) {
		return localLinkResource(lnk, target, 0)
	}
	return nil
}

func isDesktopLink(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".lnk", ".url", ".appref-ms":
		return filepath.IsAbs(path)
	}
	return false
}

// Honor an explicit icon (including a negative resource ID) before trying the
// executable. An Internet shortcut must not fetch a remote IconFile.
func localLinkResource(link, location string, index int) *image.RGBA {
	location = strings.Trim(strings.TrimSpace(location), `"`)
	if location == "" || strings.Contains(location, "://") {
		return nil
	}
	if expanded, err := expandEnvStrings(location); err == nil {
		location = expanded
	}
	if filepath.IsLocal(location) {
		location = filepath.Join(filepath.Dir(link), location)
	}
	if !localDesktopPath(location) || isDesktopLink(location) {
		return nil
	}
	return iconResourceImage(location, index)
}

// Request the system image index without SHGFI_ICON's shortcut arrow.
func desktopListImage(path string) (img *image.RGBA) {
	if fi, ok := shellFileInfo(path, shgfiSysIconIndex); ok {
		withComShell(func() {
			for _, size := range []int{shilExtraLarge, shilLarge} {
				if img = imageListIcon(size, int(fi.iIcon)); img != nil {
					break
				}
			}
		})
	}
	return img
}

func desktopFileIcon(path string) string {
	if data := fileIconToBase64(path); data != "" {
		return data
	}
	img := desktopListImage(path)
	if img == nil && localDesktopPath(path) {
		// A busy file handler can leave an existing item without an image.
		if info, err := os.Stat(path); err == nil {
			index := 0
			if info.IsDir() {
				index = 3
			}
			img = iconResourceImage(filepath.Join(os.Getenv("SystemRoot"), "System32", "shell32.dll"), index)
		}
	}
	if img == nil {
		return ""
	}
	data, _ := pngDataURL(scaleIconTo(img, launcherIconSize))
	return data
}

func desktopLinkIcon(path string) string {
	if !localDesktopPath(path) {
		return ""
	}
	var img *image.RGBA
	switch strings.ToLower(filepath.Ext(path)) {
	case ".lnk":
		img = shortcutTargetIcon(path)
	case ".url":
		location, index := internetShortcutIconSource(path)
		img = localLinkResource(path, location, index)
	}
	if img == nil {
		img = desktopListImage(path)
	}
	if img == nil {
		return ""
	}
	data, _ := pngDataURL(scaleIconTo(img, launcherIconSize))
	return data
}

// internetShortcutImage 取 .url 快捷方式的图标原图：
// 没写图标文件、或图标文件已丢失时，退回 .url 文件自身的图标（浏览器 / 网页图标）。
func internetShortcutImage(urlFile string) *image.RGBA {
	if location, index := internetShortcutIconSource(urlFile); location != "" {
		if img := iconResourceImage(location, index); img != nil {
			return img
		}
	}
	return fileIconImage(urlFile)
}

// iconResourceImage 从「资源文件, 序号」取图标原图；资源文件不存在时返回 nil。
func iconResourceImage(location string, index int) *image.RGBA {
	if location == "" {
		return nil
	}
	if expanded, err := expandEnvStrings(location); err == nil && expanded != "" {
		location = expanded
	}
	if _, err := os.Stat(location); err != nil {
		return nil
	}
	return bestIconResource(location, index)
}

// shellFactoryIconToBase64 通过 IShellItemImageFactory::GetImage 取命名空间项的图标。
// 先要 256 原图再缩到启动页尺寸；没有大图时退回 48。
func shellFactoryIconToBase64(parseName string) string {
	pName, err := windows.UTF16PtrFromString(parseName)
	if err != nil {
		return ""
	}
	var hbm uintptr
	withComShell(func() {
		// IID_IShellItem
		shellItemIID := syscall.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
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
			return
		}
		defer iunknownRelease(shellItem)

		// go-ole 的 QueryInterface 只返回 IDispatch，非自动化接口要走 IUnknown vtable[0]。
		var factory unsafe.Pointer
		hr, _, _ = syscall.Syscall6(iunknownVtable(shellItem, 0), 4,
			uintptr(shellItem),
			uintptr(unsafe.Pointer(&factoryIID)),
			uintptr(unsafe.Pointer(&factory)),
			0, 0, 0,
		)
		if hr != 0 || factory == nil {
			return
		}
		defer iunknownRelease(factory)

		// GetImage(size, flags, *hbitmap) —— vtable 索引 3。
		// 先按「只要图标、允许更大」要 256；拿不到再按 48 要（默认等比缩放到请求尺寸）。
		for _, request := range []struct {
			size  int32
			flags uintptr
		}{{256, siigbfIconOnly | siigbfBiggerSizeOK}, {48, siigbfIconOnly}} {
			// SIZE is two LONGs passed by value in the 64-bit Windows ABI.
			sz := uint64(request.size) | uint64(request.size)<<32
			hr, _, _ = syscall.Syscall6(iunknownVtable(factory, 3), 4,
				uintptr(factory),
				uintptr(sz),
				request.flags,
				uintptr(unsafe.Pointer(&hbm)),
				0, 0,
			)
			if hr == 0 && hbm != 0 {
				return
			}
			hbm = 0
		}
	})
	if hbm == 0 {
		return ""
	}
	defer procDeleteObject.Call(hbm)
	img, err := hbitmapToRGBA(hbm)
	if err != nil {
		return ""
	}
	dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize))
	if err != nil {
		return ""
	}
	return dataURL
}

// imageListIcon 从 Shell 的系统图像列表里取出第 index 号图标；列表拿不到或那一格是空白时返回 nil。
// SHIL_JUMBO 是 256px 的列表，图标资源里有 256 原图的条目在这里才有大图。
func imageListIcon(listID, index int) *image.RGBA {
	// IID_IImageList: 46EB5926-582E-4017-9FDF-E8998DAA0950
	imageListIID := syscall.GUID{Data1: 0x46eb5926, Data2: 0x582e, Data3: 0x4017, Data4: [8]byte{0x9f, 0xdf, 0xe8, 0x99, 0x8d, 0xaa, 0x09, 0x50}}
	var list unsafe.Pointer
	hr, _, _ := procSHGetImageList.Call(uintptr(listID), uintptr(unsafe.Pointer(&imageListIID)), uintptr(unsafe.Pointer(&list)))
	if hr != 0 || list == nil {
		return nil
	}
	defer iunknownRelease(list)
	var hicon uintptr
	// IImageList::GetIcon(i, flags, *hicon) —— vtable 索引 10。
	hr, _, _ = syscall.Syscall6(iunknownVtable(list, 10), 4,
		uintptr(list),
		uintptr(index),
		ildTransparent,
		uintptr(unsafe.Pointer(&hicon)),
		0, 0,
	)
	if hr != 0 || hicon == 0 {
		return nil
	}
	defer procDestroyIcon.Call(hicon)
	img, err := hiconToRGBA(hicon)
	if err != nil || img == nil || !imageHasInk(img) {
		return nil
	}
	return img
}

// imageHasInk 判断图标里是否有可见内容（不透明像素超过 1%）。
func imageHasInk(img *image.RGBA) bool {
	visible := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] >= 32 {
			visible++
		}
	}
	return visible > len(img.Pix)/4/100
}

const (
	shgfiSysIconIndex = 0x000004000 // SHGFI_SYSICONINDEX：只要系统图像列表里的序号
	shilLarge         = 1           // 32px
	shilExtraLarge    = 2           // 48px
	shilJumbo         = 4           // 256px
	ildTransparent    = 0x1         // ILD_TRANSPARENT：按掩码 / alpha 保持透明
)

const (
	siigbfBiggerSizeOK = 0x1 // SIIGBF_BIGGERSIZEOK：有更大的原图就返回原图
	siigbfIconOnly     = 0x4 // SIIGBF_ICONONLY：只要图标，不要缩略图
)

// shellNamespaceIconToBase64 用 Shell PIDL 提取 AppsFolder 项的图标。
// UWP/AUMID 项通常不支持直接通过 SHCreateItemFromParsingName 请求
// IShellItem，因此先解析为 PIDL，再交给 SHGetFileInfoW。
// 取图分三步，越靠前越清晰：图标所在的资源文件 + 原生尺寸（系统组件都在 imageres / shell32 里，
// 自带 256px 原图）→ 系统图像列表的 256px 档 → SHGFI_ICON 直接给的 32px 小图。
// 调用方必须已完成 COM 初始化（见 withComShell）。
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

	var img *image.RGBA
	var fi shfileinfo
	if ret, _, _ := procSHGetFileInfo.Call(
		pidl,
		0,
		uintptr(unsafe.Pointer(&fi)),
		unsafe.Sizeof(fi),
		shgfiIconLocation|shgfiPIDL,
	); ret != 0 {
		if location := strings.Trim(windows.UTF16ToString(fi.szDispName[:]), `"`); location != "" {
			if expanded, err := expandEnvStrings(location); err == nil && expanded != "" {
				location = expanded
			}
			img = iconResourceImage(location, int(fi.iIcon))
		}
	}
	if img == nil {
		if ret, _, _ := procSHGetFileInfo.Call(
			pidl,
			0,
			uintptr(unsafe.Pointer(&fi)),
			unsafe.Sizeof(fi),
			shgfiSysIconIndex|shgfiPIDL,
		); ret != 0 {
			for _, list := range []int{shilJumbo, shilExtraLarge, shilLarge} {
				if img = imageListIcon(list, int(fi.iIcon)); img != nil {
					break
				}
			}
		}
	}
	if img == nil {
		var err error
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
		img, err = hiconToRGBA(fi.hIcon)
		procDestroyIcon.Call(fi.hIcon)
		if err != nil {
			return ""
		}
		img = visibleIcon(img)
	}
	if img == nil {
		return ""
	}
	dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize))
	if err != nil {
		return ""
	}
	return dataURL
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
	img := bestPackageLogo(root, manifestLogos(manifest, wantedApp))
	if img == nil {
		return ""
	}
	dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize))
	if err != nil {
		return ""
	}
	return dataURL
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
func manifestLogos(manifest io.Reader, wantedApp string) []string {
	decoder := xml.NewDecoder(manifest)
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
			if element.Name.Local != "VisualElements" || (wantedApp != "" && !strings.EqualFold(currentApp, wantedApp)) {
				continue
			}
			// 应用列表图标排最前；它只有小图时（44px 的单档资源）还可以退到磁贴用的那张。
			for _, attribute := range []string{"Square44x44Logo", "Square150x150Logo", "Logo"} {
				if path := xmlAttribute(element.Attr, attribute); path != "" {
					logos = append(logos, path)
				}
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

// logoVariant 是清单里某个 Logo 在磁盘上的一个具体文件。
// 同一个 Logo 名在包里是一串带限定词的文件（Square44x44Logo.scale-200.png、
// ….targetsize-48_altform-unplated.png …），像素边长以 PNG 文件头为准。
type logoVariant struct {
	path string
	size int
	kind int
}

const (
	logoKindScale     = 0 // scale-N 或不带限定词：应用列表 / 磁贴用的原图
	logoKindTarget    = 1 // targetsize-N：按目标像素逐张绘制的版本
	logoKindUnplated  = 2 // 去掉底板的版本（altform-unplated / lightunplated）
	logoKindAlternate = 3 // 高对比度 / 主题变体：只在特定系统外观下才该出现
)

// logoVariantKind 按文件名里的限定词给变体归类。
func logoVariantKind(name, base string) int {
	lower := strings.ToLower(name)
	if !strings.HasPrefix(lower, strings.ToLower(base)) {
		return logoKindAlternate
	}
	qualifier := strings.TrimSuffix(lower[len(base):], strings.ToLower(filepath.Ext(name)))
	if strings.Contains(qualifier, "contrast") || strings.Contains(qualifier, "theme-") || strings.Contains(qualifier, "theme_") || strings.Contains(qualifier, "colorful") {
		return logoKindAlternate
	}
	if strings.Contains(qualifier, "targetsize") {
		if strings.Contains(qualifier, "unplated") {
			return logoKindUnplated
		}
		return logoKindTarget
	}
	return logoKindScale
}

// pngSize 从 PNG 文件头读出像素边长；不是 PNG 或头不完整时返回 0。
func pngSize(header []byte) int {
	if len(header) < 24 || !bytes.HasPrefix(header, []byte("\x89PNG\r\n\x1a\n")) || string(header[12:16]) != "IHDR" {
		return 0
	}
	width, height := int(binary.BigEndian.Uint32(header[16:20])), int(binary.BigEndian.Uint32(header[20:24]))
	if width <= 0 || height <= 0 || width > 4096 || height > 4096 {
		return 0
	}
	return min(width, height)
}

// logoVariants 列出一个 Logo 在包里的全部 PNG 变体。
// 清单写的路径（Assets\\Foo.png）通常不带限定词，实际文件是同目录下的 Foo.*.png；
// 该目录不存在时，再按文件名到包里常见的 images / Assets 目录和包根补找一遍。
func logoVariants(root, logo string) []logoVariant {
	logo = filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(logo), `\`, "/"))
	if logo == "" {
		return nil
	}
	logo = filepath.Clean(logo)
	if filepath.IsAbs(logo) || logo == ".." || strings.HasPrefix(logo, ".."+string(filepath.Separator)) {
		return nil
	}
	base := filepath.Base(logo)
	if base == "." || base == ".." {
		return nil
	}
	name := strings.TrimSuffix(base, filepath.Ext(base))
	seen := map[string]bool{}
	var variants []logoVariant
	var dirs []string
	for _, dir := range []string{filepath.Join(root, filepath.Dir(logo)), filepath.Join(root, "images"), filepath.Join(root, "Assets"), root} {
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			file := entry.Name()
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(file), ".png") || seen[strings.ToLower(file)] {
				continue
			}
			if !strings.HasPrefix(strings.ToLower(file), strings.ToLower(name)+".") {
				continue
			}
			path := filepath.Join(dir, file)
			header := make([]byte, 24)
			if fileHandle, err := os.Open(path); err == nil {
				_, _ = io.ReadFull(fileHandle, header)
				fileHandle.Close()
			}
			size := pngSize(header)
			if size == 0 {
				continue
			}
			seen[strings.ToLower(file)] = true
			variants = append(variants, logoVariant{path: path, size: size, kind: logoVariantKind(file, name)})
		}
	}
	return variants
}

// pickLogoVariant 挑像素最合适的一张。同一套图的几个变体（scale / targetsize / 去底板）内容一样，
// 所以像素优先：正好等于目标尺寸的 > 不小于目标尺寸的最小一张 > 都不够大时最大的一张；
// 同尺寸时按 scale > targetsize > 去底板，高对比度 / 主题变体只在没得选时才用。
// 以前按文件名顺序取第一张，拿到的往往是 scale-100 的 44px 小图，放大后一片糊，
// 哪怕旁边就躺着一张 256px 的 targetsize 原图。
func pickLogoVariant(variants []logoVariant, target int) (logoVariant, bool) {
	best := logoVariant{}
	found := false
	for _, candidate := range variants {
		if !found || rankBefore(logoVariantRank(candidate, target), logoVariantRank(best, target)) {
			best, found = candidate, true
		}
	}
	return best, found
}

// rankBefore 报告排序键 a 是否排在 b 前面：逐位比较，先分出大小的那一位说了算。
func rankBefore(a, b [4]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// logoVariantRank 给变体算排序键：依次比较「是不是主题变体」「够不够大」「离目标多远」「类别」。
// 等尺寸的 targetsize 是为这个像素数专门画的，排在同样大小的 scale 前面。
func logoVariantRank(v logoVariant, target int) [4]int {
	if v.size == target {
		return [4]int{0, 0, 0, v.kind}
	}
	if v.size > target {
		return [4]int{0, 1, v.size, v.kind}
	}
	return [4]int{0, 2, -v.size, v.kind}
}

// bestPackageLogo 解码清单里最合适的一张 Logo。
// 几个候选 Logo 按清单优先级排（应用列表图标 > 中磁贴 > 通用 Logo）：取第一张够大的，
// 全都不够大时退回像素最多的一张。
func bestPackageLogo(root string, logos []string) *image.RGBA {
	var largest *image.RGBA
	largestSize := 0
	for _, logo := range logos {
		variant, ok := pickLogoVariant(logoVariants(root, logo), launcherIconSize)
		if !ok {
			continue
		}
		img := decodePNGFile(variant.path)
		if img == nil {
			continue
		}
		if variant.size >= launcherIconSize {
			return img
		}
		if variant.size > largestSize {
			largest, largestSize = img, variant.size
		}
	}
	return largest
}

// decodePNGFile 读 PNG 并转成直通 alpha 的 RGBA；读不了或解不了时返回 nil。
func decodePNGFile(path string) *image.RGBA {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	src, err := png.Decode(file)
	if err != nil {
		return nil
	}
	return imageToRGBA(src)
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
			// App Paths 的默认值可能带引号（"C:\...\x.exe"）或用
			// REG_EXPAND_SZ 存 %变量% 未展开形态，直接喂给 SHGetFileInfo 都会失败。
			executable = strings.Trim(executable, `"`)
			if expanded, err := expandEnvStrings(executable); err == nil && expanded != "" {
				executable = expanded
			}
			if icon := fileIconToBase64(executable); icon != "" {
				root.Close()
				return icon
			}
		}
		root.Close()
	}
	return ""
}

// expandEnvStrings 展开 %变量% 形态的环境变量（App Paths 的 REG_EXPAND_SZ 值）。
func expandEnvStrings(value string) (string, error) {
	src, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return "", err
	}
	// 先取所需长度（字符数），再取展开结果。
	size, err := windows.ExpandEnvironmentStrings(src, nil, 0)
	if err != nil || size == 0 {
		return "", err
	}
	dst := make([]uint16, size)
	if _, err = windows.ExpandEnvironmentStrings(src, &dst[0], size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(dst), nil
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
