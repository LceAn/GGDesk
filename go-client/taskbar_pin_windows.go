//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// 固定到任务栏（v1.7.0）。任务栏的固定列表没有公开的编程接口；资源管理器自己的「固定到任务栏」背后是
// shell32 里一个未公开的 COM 对象（CLSID_TaskbandPin / IPinnedList3），Edge 和 Chrome 也是走的它。
//
// 在 Windows 11（26200）上实测出来的用法：
//   - PinShellLink(名字, IShellLinkW*)：真的固定。第一个参数是固定之后在任务栏目录里生成的那个快捷方式的名字（不带 .lnk）。
//     应用列表里只存应用标识的条目（商店应用、Chrome 这种带着自己应用标识的桌面程序）也走它：快捷方式里带上
//     这个条目在 shell:AppsFolder 里的条目标识和 System.AppUserModel.ID，和开始菜单里它们的条目一样。
//   - Modify(要取消固定的那一项, NULL, 调用方)：真的取消固定。那一项按程序或任务栏目录里那条快捷方式的完整路径解析就行。
//   - Modify(NULL, 那一项, 调用方)：Windows 11 上返回成功，却什么都不固定——这条路只有 Windows 10 认。
//   - IsPinned(那一项)：按「是不是同一个程序」认。固定了指向记事本的快捷方式之后，问 notepad.exe、
//     问另一个也指向记事本的快捷方式，都说是。
//
// 所以固定一律走 PinShellLink；查和取消走 IsPinned / Modify。资源管理器是异步处理的：发完请求要等它做完再核对。

var (
	procCoCreateInstance           = ole32.NewProc("CoCreateInstance")
	procILCreateFromPathW          = shell32.NewProc("ILCreateFromPathW")
	procILFree                     = shell32.NewProc("ILFree")
	clsidTaskbandPin               = ole.GUID{Data1: 0x90AA3A4E, Data2: 0x1CBA, Data3: 0x4233, Data4: [8]byte{0xB8, 0xBB, 0x53, 0x57, 0x73, 0xD4, 0x84, 0x49}}
	iidIPinnedList3                = ole.GUID{Data1: 0x0DD79AE2, Data2: 0xD156, Data3: 0x45D4, Data4: [8]byte{0x9E, 0xEB, 0x3B, 0x54, 0x97, 0x69, 0xE9, 0x40}}
	clsidShellLink                 = ole.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW                 = ole.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFile                = ole.GUID{Data1: 0x0000010b, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	stgmRead               uintptr = 0x00000000
	iidIPersistFilePointer         = unsafe.Pointer(&iidIPersistFile)
)

// IPinnedList3 的虚函数表，顺序照 shell32 带符号信息时的方法名（前 3 项是 IUnknown）：
// 9 IsPinned、14 PinShellLink、16 Modify。
const (
	pinnedListSlotIsPinned     = 9
	pinnedListSlotPinShellLink = 14
	pinnedListSlotModify       = 16
	// pinnedListCaller 是调用 Modify 时报的身份（PINNEDLISTMODIFYCALLER）。资源管理器报 4，Edge 和 Chrome 报 0x22。
	pinnedListCaller = 0x22
)

// IShellLinkW / IPersistFile 的虚函数表位置（前 3 项是 IUnknown）。
const (
	shellLinkGetPath             = 3
	shellLinkSetIDList           = 5
	shellLinkSetWorkingDirectory = 9
	shellLinkSetArguments        = 11
	shellLinkSetPath             = 20
	persistFileLoad              = 5
	// SLGP_RAWPATH：GetPath 直接给原始路径，不先去解析目标。
	slgpRawPath                   uintptr = 0x00000004
	taskbarPinSettleTimeout               = 4 * time.Second
	taskbarPinSettleStep                  = 200 * time.Millisecond
	taskbarPinUndoWait                    = time.Second
	taskbarPinNameMax                     = 60
	taskbarPinTaskbarFolderSuffix         = `Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar`
)

var (
	errTaskbarPinRefused = errors.New("Windows 没有把这次固定 / 取消固定做完：过几秒再试一次，或者在程序上右键 → 固定到任务栏")
	errTaskbarPinNoEntry = errors.New("没有在任务栏上找到它")
)

// openPinnedList 取得 IPinnedList3。调用方所在线程必须已经初始化 COM（见 withComShell）。
func openPinnedList() (unsafe.Pointer, error) {
	var obj unsafe.Pointer
	ret, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTaskbandPin)), 0, ole.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidIPinnedList3)), uintptr(unsafe.Pointer(&obj)))
	if hr := int32(ret); hr < 0 || obj == nil {
		return nil, fmt.Errorf("创建 TaskbandPin 失败: 0x%08X", uint32(hr))
	}
	return obj, nil
}

// pidlFromPath 把文件的完整路径解析成 shell 的项目标识（PIDL），用完要 freePIDL。
func pidlFromPath(path string) (unsafe.Pointer, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var pidl unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&pidl)), _, _ = procILCreateFromPathW.Call(uintptr(unsafe.Pointer(ptr)))
	if pidl == nil {
		return nil, fmt.Errorf("找不到“%s”", path)
	}
	return pidl, nil
}

func freePIDL(pidl unsafe.Pointer) {
	if pidl != nil {
		procILFree.Call(uintptr(pidl))
	}
}

// appsFolderItem 是应用列表条目在 shell 里的名字。
func appsFolderItem(appID string) string {
	return `shell:AppsFolder\` + appID
}

// pidlFromDisplayName 把 shell:AppsFolder\… 这样的名字解析成 shell 条目的标识，用完要 windows.CoTaskMemFree。
func pidlFromDisplayName(name string) (unsafe.Pointer, error) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	var pidl unsafe.Pointer
	ret, _, _ := procSHParseDisplayName.Call(uintptr(unsafe.Pointer(ptr)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0)
	if hr := int32(ret); hr < 0 || pidl == nil {
		return nil, fmt.Errorf("解析“%s”失败: 0x%08X", name, uint32(hr))
	}
	return pidl, nil
}

// pinnedListIsPinned 问 IPinnedList3：pidl 这一项此刻在不在任务栏上。
func pinnedListIsPinned(list, pidl unsafe.Pointer) (bool, error) {
	ret, _, _ := syscall.Syscall(iunknownVtable(list, pinnedListSlotIsPinned), 2, uintptr(list), uintptr(pidl), 0)
	switch hr := int32(ret); hr {
	case 0: // S_OK
		return true, nil
	case 1: // S_FALSE
		return false, nil
	default:
		return false, fmt.Errorf("IPinnedList3::IsPinned: 0x%08X", uint32(hr))
	}
}

// pinnedListPinShellLink 是 IPinnedList3::PinShellLink(name, IShellLinkW*)：把这个快捷方式固定到任务栏上，
// name 是固定之后在任务栏目录里生成的那个快捷方式的名字（不带 .lnk）。
func pinnedListPinShellLink(list, link unsafe.Pointer, name string) error {
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	ret, _, _ := syscall.Syscall(iunknownVtable(list, pinnedListSlotPinShellLink), 3, uintptr(list), uintptr(unsafe.Pointer(namePtr)), uintptr(link))
	if hr := int32(ret); hr < 0 {
		return fmt.Errorf("IPinnedList3::PinShellLink: 0x%08X", uint32(hr))
	}
	return nil
}

// pinnedListModify 是 IPinnedList3::Modify(unpin, pin, caller)：unpin 是要取消固定的那一项，pin 是要固定的那一项，另一个传 nil。
func pinnedListModify(list, unpin, pin unsafe.Pointer) error {
	ret, _, _ := syscall.SyscallN(iunknownVtable(list, pinnedListSlotModify), uintptr(list), uintptr(unpin), uintptr(pin), pinnedListCaller)
	if hr := int32(ret); hr < 0 {
		return fmt.Errorf("IPinnedList3::Modify: 0x%08X", uint32(hr))
	}
	return nil
}

// taskbarPinTarget 是要把什么东西固定到任务栏上。
type taskbarPinTarget struct {
	name string // 固定之后任务栏目录里的那个快捷方式叫什么（不带 .lnk）
	// link 是现成的快捷方式文件（这条 GGDesk 快捷方式本来就是从某个 .lnk 来的）：固定时原样拿去固定，图标、参数都留着。
	// link 为空时照 target / args / workDir 现做一个快捷方式。
	link                  string
	target, args, workDir string
	// check 是查「固定了没有」时要问的几个路径：现成的快捷方式、它指向的程序。
	check []string
	// appID 是应用列表条目的应用标识（AppUserModelID）：固定列表认的就是它。
	appID string
}

// 应用标识放在快捷方式的属性里（IPropertyStore）。这些是 PROPERTYKEY / PROPVARIANT / IPropertyStore 在 x64 上的样子。
type propertyKey struct {
	FormatID ole.GUID
	ID       uint32
}

type propVariant struct {
	Type      uint16
	Reserved1 uint16
	Reserved2 uint16
	Reserved3 uint16
	Value     unsafe.Pointer
}

var (
	pkeyAppUserModelID = propertyKey{FormatID: ole.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}, ID: 5}
	iidIPropertyStore  = ole.GUID{Data1: 0x886d8eeb, Data2: 0x8cf2, Data3: 0x4446, Data4: [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}
)

const (
	vtLPWSTR              = 31
	propertyStoreGetValue = 5
	propertyStoreSetValue = 6
	propertyStoreCommit   = 7
)

// taskbarPinTargetFor 决定一条 GGDesk 快捷方式该怎么固定；固定不了的说明原因。
func taskbarPinTargetFor(shortcut Shortcut) (taskbarPinTarget, error) {
	switch shortcut.SourceType {
	case "system":
		return taskbarPinTarget{}, errors.New("系统命令不能固定到任务栏")
	case "url":
		return taskbarPinTarget{}, errors.New("网页不能固定到任务栏")
	}
	if shortcut.LnkPath != "" {
		if info, err := os.Stat(shortcut.LnkPath); err == nil && !info.IsDir() {
			check := []string{shortcut.LnkPath}
			if shortcut.ExePath != "" {
				check = append(check, shortcut.ExePath)
			}
			return taskbarPinTarget{name: taskbarPinName(shortcut.LnkPath, shortcut.Name), link: shortcut.LnkPath, check: check}, nil
		}
	}
	if shortcut.ExePath == "" {
		return taskbarPinTarget{}, errors.New("这条快捷方式没有可以固定到任务栏的东西")
	}
	// 应用列表（开始菜单里扫进来的）条目的「路径」有三种样子：真实的程序路径（可能带 {已知目录 GUID} 前缀、
	// 环境变量）、应用标识（AppUserModelID，商店应用和一部分桌面程序是它）、别的东西（比如 steam:// 协议）。
	expanded := expandKnownFolderPrefix(shortcut.ExePath)
	if withEnv, err := expandTargetPath(expanded); err == nil && withEnv != "" {
		expanded = withEnv
	}
	if pathWithDrive(expanded) || strings.HasPrefix(expanded, `\\`) {
		info, err := os.Stat(expanded)
		if err != nil || info.IsDir() {
			return taskbarPinTarget{}, errors.New("程序不在原来的位置了（可能已经卸载或者挪走了），先改一下它的路径")
		}
		return taskbarPinTarget{
			name:    taskbarPinName(expanded, shortcut.Name),
			target:  expanded,
			args:    shortcut.Args,
			workDir: filepath.Dir(expanded),
			check:   []string{expanded},
		}, nil
	}
	if appID := strings.TrimSpace(shortcut.ExePath); appID != "" && !strings.Contains(appID, "://") && !strings.ContainsAny(appID, `/\`) {
		// 应用标识：做一个带着它的快捷方式去固定，和资源管理器固定这些应用的方式一样。
		return taskbarPinTarget{name: sanitizeFileName(shortcut.Name), appID: appID}, nil
	}
	return taskbarPinTarget{}, errors.New("这一项不是程序，也不是应用列表里的应用，固定不了")
}

// pathWithDrive 报告 path 是不是盘符开头的路径（C:\…、D:/…）。steam://… 这类协议地址不算。
func pathWithDrive(path string) bool {
	return len(path) > 2 && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

// taskbarPinName 起固定后用的名字：现成的快捷方式用它自己的文件名，别的用 GGDesk 里的名称；去掉文件名里不能有的字符。
func taskbarPinName(path, fallback string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if fallback != "" && strings.EqualFold(filepath.Ext(path), ".exe") {
		name = fallback
	}
	return sanitizeFileName(name)
}

// sanitizeFileName 去掉文件名里不能有的字符和首尾的空格、点；太长的截短；空了用「程序」。
func sanitizeFileName(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	cleaned = strings.Trim(cleaned, " .")
	if cleaned == "" {
		cleaned = "程序"
	}
	runes := []rune(cleaned)
	if len(runes) > taskbarPinNameMax {
		cleaned = strings.Trim(string(runes[:taskbarPinNameMax]), " .")
	}
	return cleaned
}

// taskbarLinkFolder 是资源管理器放「固定到任务栏的快捷方式」的目录。
func taskbarLinkFolder() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, taskbarPinTaskbarFolderSuffix)
}

// taskbarPinnedNow 报告它此刻固定在任务栏上没有。
//
// 固定列表认的是「固定下来的那个东西」。GGDesk 自己固定的，按程序的路径问得出来；用户自己固定的程序
// （Chrome、Edge 这些带着自己应用标识的）按 exe 问是问不出来的——真机上实测四个全是「否」——
// 得在任务栏目录里找指向同一个程序的快捷方式，再按那条快捷方式问。
func taskbarPinnedNow(target taskbarPinTarget) (bool, error) {
	pinned, err := false, error(nil)
	withComShell(func() { pinned, err = taskbarPinnedInSTA(target) })
	return pinned, err
}

func taskbarPinnedInSTA(target taskbarPinTarget) (bool, error) {
	list, err := openPinnedList()
	if err != nil {
		return false, err
	}
	defer iunknownRelease(list)
	for _, path := range target.check {
		if pinned, err := taskbarPathPinned(list, path); err != nil {
			return false, err
		} else if pinned {
			return true, nil
		}
	}
	if target.appID != "" {
		return taskbarAppIDPinnedInSTA(list, target.appID)
	}
	program := target.target
	if program == "" {
		program = shellLinkTargetPathInSTA(target.link)
	}
	if program == "" {
		return false, nil
	}
	for _, link := range taskbarLinkPaths() {
		if strings.EqualFold(link, target.link) || !strings.EqualFold(shellLinkTargetPathInSTA(link), program) {
			continue
		}
		if pinned, err := taskbarPathPinned(list, link); err != nil {
			return false, err
		} else if pinned {
			return true, nil
		}
	}
	return false, nil
}

// taskbarAppIDPinnedInSTA 报告带这个应用标识的程序固定在任务栏上没有：在任务栏目录里找带同一个应用标识的快捷方式。
func taskbarAppIDPinnedInSTA(list unsafe.Pointer, appID string) (bool, error) {
	for _, link := range taskbarLinkPaths() {
		if strings.EqualFold(shellLinkAppIDPathInSTA(link), appID) {
			return taskbarPathPinned(list, link)
		}
	}
	return false, nil
}

// taskbarPinApply 把它固定到任务栏上（want 为真），或者从任务栏上取消固定。已经是想要的状态就什么都不做。
// 发完请求等资源管理器做完，再核对一遍；对不上就是系统没收下（errTaskbarPinRefused）。
//
// 请求虽然报了错，资源管理器也可能其实做了（见过：嘴上说失败，任务栏目录里却多了一个快捷方式），所以成没成只看核对结果；
// 没成就把这次多出来的快捷方式收掉，别在用户的任务栏目录里留东西。
// 取消固定没成就什么都不收拾——那一条还固定着，删了它任务栏上就留个坏的。
func taskbarPinApply(target taskbarPinTarget, want bool) error {
	pinned, err := taskbarPinnedNow(target)
	if err != nil {
		return err
	}
	if pinned == want {
		return nil
	}
	var opErr error
	before := taskbarLinkPaths()
	withComShell(func() { opErr = taskbarPinApplyInSTA(target, want) })
	if taskbarSettled(target, want) {
		return nil
	}
	if want {
		taskbarUndoPinAttempt(before, target)
		if opErr != nil {
			return fmt.Errorf("Windows 没有接受这次固定（%s）。可以在开始菜单里右键它，选「固定到任务栏」",
				strings.TrimPrefix(opErr.Error(), "IPinnedList3::PinShellLink: "))
		}
	}
	return errTaskbarPinRefused
}

// taskbarSettled 等资源管理器把请求做完（最多 taskbarPinSettleTimeout），中途变成想要的状态就是成了。
func taskbarSettled(target taskbarPinTarget, want bool) bool {
	deadline := time.Now().Add(taskbarPinSettleTimeout)
	for {
		now, err := taskbarPinnedNow(target)
		if err == nil && now == want {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(taskbarPinSettleStep)
	}
}

// taskbarUndoPinAttempt 收掉这次固定尝试在任务栏目录里留下的快捷方式：只收 before 之后才出现、又确实是它的那几条，
// 用户这会儿自己固定的别碰。资源管理器是异步做的，先给它一点时间把东西放完。
func taskbarUndoPinAttempt(before []string, target taskbarPinTarget) {
	time.Sleep(taskbarPinUndoWait)
	for _, link := range taskbarLinkPaths() {
		if taskbarLinkListHas(before, link) || !taskbarLinkBelongs(link, target) {
			continue
		}
		_ = os.Remove(link)
	}
}

// taskbarLinkListHas 报告 list 里有没有 link。
func taskbarLinkListHas(list []string, link string) bool {
	for _, item := range list {
		if item == link {
			return true
		}
	}
	return false
}

// taskbarLinkBelongs 报告任务栏目录里的这条快捷方式是不是 target 固定出来的那一条：指向同一个程序，或者带着同一个应用标识。
func taskbarLinkBelongs(link string, target taskbarPinTarget) bool {
	if target.link != "" && strings.EqualFold(link, target.link) {
		return true
	}
	if target.target != "" && taskbarLinkPointsTo(link, target.target) {
		return true
	}
	return target.appID != "" && strings.EqualFold(shellLinkAppIDPath(link), target.appID)
}

func taskbarPinApplyInSTA(target taskbarPinTarget, want bool) error {
	list, err := openPinnedList()
	if err != nil {
		return err
	}
	defer iunknownRelease(list)
	if !want {
		return taskbarUnpinInSTA(list, target)
	}
	link, err := taskbarPinShellLink(target)
	if err != nil {
		return err
	}
	defer iunknownRelease(link)
	return pinnedListPinShellLink(list, link, target.freeName())
}

// taskbarUnpinInSTA 取消固定。优先按任务栏目录里属于它的那条快捷方式取消——那就是固定列表里的原条目
// （用户自己固定的程序也在那儿）；找不到再按查得到「已固定」的那几项挨个试。
func taskbarUnpinInSTA(list unsafe.Pointer, target taskbarPinTarget) error {
	if target.appID != "" {
		for _, link := range taskbarLinkPaths() {
			if strings.EqualFold(shellLinkAppIDPathInSTA(link), target.appID) {
				return pinnedListModifyByPath(list, link)
			}
		}
		return errTaskbarPinNoEntry
	}
	program := target.target
	if program == "" {
		program = shellLinkTargetPathInSTA(target.link)
	}
	if program != "" {
		for _, path := range taskbarLinkPaths() {
			if strings.EqualFold(path, target.link) || strings.EqualFold(shellLinkTargetPathInSTA(path), program) {
				return pinnedListModifyByPath(list, path)
			}
		}
	}
	for _, path := range target.check {
		pinned, err := taskbarPathPinned(list, path)
		if err != nil {
			return err
		}
		if pinned {
			return pinnedListModifyByPath(list, path)
		}
	}
	return errTaskbarPinNoEntry
}

// pinnedListModifyByPath 取消固定 path 这一项。
func pinnedListModifyByPath(list unsafe.Pointer, path string) error {
	pidl, err := pidlFromPath(path)
	if err != nil {
		return err
	}
	defer freePIDL(pidl)
	return pinnedListModify(list, pidl, nil)
}

// taskbarPathPinned 是只开一次固定列表、问一项的 IsPinned；路径解析不了当作没固定。
func taskbarPathPinned(list unsafe.Pointer, path string) (bool, error) {
	pidl, err := pidlFromPath(path)
	if err != nil {
		return false, nil
	}
	defer freePIDL(pidl)
	return pinnedListIsPinned(list, pidl)
}

// taskbarLinkPaths 列出任务栏目录里所有的快捷方式。
func taskbarLinkPaths() []string {
	paths, err := filepath.Glob(filepath.Join(taskbarLinkFolder(), "*.lnk"))
	if err != nil {
		return nil
	}
	return paths
}

// shellLinkTargetPath 是一个快捷方式文件指向的程序路径；读不出来为空。会自己初始化 COM。
func shellLinkTargetPath(link string) string {
	path := ""
	withComShell(func() { path = shellLinkTargetPathInSTA(link) })
	return path
}

// shellLinkTargetPathInSTA 同上，但要求调用方已经初始化了 COM。
func shellLinkTargetPathInSTA(link string) string {
	if link == "" {
		return ""
	}
	obj, err := taskbarPinShellLink(taskbarPinTarget{link: link})
	if err != nil {
		return ""
	}
	defer iunknownRelease(obj)
	return shellLinkPath(obj)
}

// shellLinkPath 读 IShellLinkW 指向的程序。用 SLGP_RAWPATH 拿原始路径：刚做好还没存盘的快捷方式、
// 目标已经不在了的快捷方式都读得出来（不带这个标志时系统会先去找目标，找不到就给空的）。里面的 %环境变量% 顺手展开。
func shellLinkPath(obj unsafe.Pointer) string {
	buffer := make([]uint16, 1024)
	// GetPath(pszFile, cch, pfd, fFlags)：加上 this 一共 5 个参数，pfd（查找数据）传空。
	syscall.Syscall6(iunknownVtable(obj, shellLinkGetPath), 5, uintptr(obj), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0, slgpRawPath, 0)
	raw := syscall.UTF16ToString(buffer)
	path, err := expandTargetPath(raw)
	if err != nil {
		return raw
	}
	return path
}

// freeName 给固定后的快捷方式起一个任务栏目录里还没被占用的名字。
func (t taskbarPinTarget) freeName() string {
	folder := taskbarLinkFolder()
	name := t.name
	for suffix := 2; ; suffix++ {
		if _, err := os.Stat(filepath.Join(folder, name+".lnk")); err != nil {
			return name
		}
		// 这个名字已经有一条固定着的快捷方式了（多半是别的程序）：换一个，别把人家的盖掉。
		name = fmt.Sprintf("%s (%d)", t.name, suffix)
	}
}

// taskbarPinShellLink 准备好要固定的那个快捷方式：现成的 .lnk 就把它读进来（图标、参数都留着），
// 不然照 target / args / workDir 现做一个。调用方负责释放。
func taskbarPinShellLink(target taskbarPinTarget) (unsafe.Pointer, error) {
	obj, err := newShellLink()
	if err != nil {
		return nil, err
	}
	if target.link != "" {
		path, err := syscall.UTF16PtrFromString(target.link)
		if err != nil {
			iunknownRelease(obj)
			return nil, err
		}
		persist, err := shellLinkPersistFile(obj)
		if err != nil {
			iunknownRelease(obj)
			return nil, err
		}
		defer iunknownRelease(persist)
		ret, _, _ := syscall.Syscall(iunknownVtable(persist, persistFileLoad), 3, uintptr(persist), uintptr(unsafe.Pointer(path)), stgmRead)
		if hr := int32(ret); hr < 0 {
			iunknownRelease(obj)
			return nil, fmt.Errorf("读不了快捷方式“%s”：0x%08X", target.link, uint32(hr))
		}
		return obj, nil
	}
	if target.appID != "" {
		// 和开始菜单里这些应用的条目一个样子：先记下它在应用列表里的条目标识（不是文件路径），再写应用标识。
		if pidl, err := pidlFromDisplayName(appsFolderItem(target.appID)); err == nil {
			syscall.Syscall(iunknownVtable(obj, shellLinkSetIDList), 2, uintptr(obj), uintptr(pidl), 0)
			windows.CoTaskMemFree(pidl)
		}
		if err := shellLinkSetAppID(obj, target.appID); err != nil {
			iunknownRelease(obj)
			return nil, err
		}
		return obj, nil
	}
	path, err := syscall.UTF16PtrFromString(target.target)
	if err != nil {
		iunknownRelease(obj)
		return nil, err
	}
	syscall.Syscall(iunknownVtable(obj, shellLinkSetPath), 2, uintptr(obj), uintptr(unsafe.Pointer(path)), 0)
	if target.workDir != "" {
		if dir, err := syscall.UTF16PtrFromString(target.workDir); err == nil {
			syscall.Syscall(iunknownVtable(obj, shellLinkSetWorkingDirectory), 2, uintptr(obj), uintptr(unsafe.Pointer(dir)), 0)
		}
	}
	if target.args != "" {
		if args, err := syscall.UTF16PtrFromString(target.args); err == nil {
			syscall.Syscall(iunknownVtable(obj, shellLinkSetArguments), 2, uintptr(obj), uintptr(unsafe.Pointer(args)), 0)
		}
	}
	return obj, nil
}

// shellLinkPropertyStore 拿到快捷方式的属性（应用标识放在这里）。
func shellLinkPropertyStore(obj unsafe.Pointer) (unsafe.Pointer, error) {
	var store unsafe.Pointer
	ret, _, _ := syscall.Syscall(iunknownVtable(obj, 0), 3, uintptr(obj), uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if hr := int32(ret); hr < 0 || store == nil {
		return nil, fmt.Errorf("ShellLink 没有 IPropertyStore: 0x%08X", uint32(hr))
	}
	return store, nil
}

// shellLinkSetAppID 给快捷方式写上应用标识（System.AppUserModel.ID）并提交。
func shellLinkSetAppID(obj unsafe.Pointer, appID string) error {
	value, err := syscall.UTF16PtrFromString(appID)
	if err != nil {
		return err
	}
	store, err := shellLinkPropertyStore(obj)
	if err != nil {
		return err
	}
	defer iunknownRelease(store)
	variant := propVariant{Type: vtLPWSTR, Value: unsafe.Pointer(value)}
	ret, _, _ := syscall.Syscall(iunknownVtable(store, propertyStoreSetValue), 3, uintptr(store), uintptr(unsafe.Pointer(&pkeyAppUserModelID)), uintptr(unsafe.Pointer(&variant)))
	if hr := int32(ret); hr < 0 {
		return fmt.Errorf("写应用标识失败: 0x%08X", uint32(hr))
	}
	runtime.KeepAlive(value)
	ret, _, _ = syscall.Syscall(iunknownVtable(store, propertyStoreCommit), 1, uintptr(store), 0, 0)
	if hr := int32(ret); hr < 0 {
		return fmt.Errorf("应用标识没有提交上: 0x%08X", uint32(hr))
	}
	return nil
}

// shellLinkAppID 读快捷方式上的应用标识；没有就返回空。
func shellLinkAppID(obj unsafe.Pointer) string {
	store, err := shellLinkPropertyStore(obj)
	if err != nil {
		return ""
	}
	defer iunknownRelease(store)
	variant := propVariant{}
	ret, _, _ := syscall.Syscall(iunknownVtable(store, propertyStoreGetValue), 3, uintptr(store), uintptr(unsafe.Pointer(&pkeyAppUserModelID)), uintptr(unsafe.Pointer(&variant)))
	if int32(ret) < 0 || variant.Type != vtLPWSTR || variant.Value == nil {
		return ""
	}
	defer windows.CoTaskMemFree(variant.Value)
	return windows.UTF16PtrToString((*uint16)(variant.Value))
}

// shellLinkAppIDPath 是一个快捷方式文件上的应用标识；读不出来为空。会自己初始化 COM。
func shellLinkAppIDPath(link string) string {
	appID := ""
	withComShell(func() { appID = shellLinkAppIDPathInSTA(link) })
	return appID
}

// shellLinkAppIDPathInSTA 同上，但要求调用方已经初始化了 COM。
func shellLinkAppIDPathInSTA(link string) string {
	obj, err := taskbarPinShellLink(taskbarPinTarget{link: link})
	if err != nil {
		return ""
	}
	defer iunknownRelease(obj)
	return shellLinkAppID(obj)
}

func newShellLink() (unsafe.Pointer, error) {
	var obj unsafe.Pointer
	ret, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, ole.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&obj)))
	if hr := int32(ret); hr < 0 || obj == nil {
		return nil, fmt.Errorf("创建 ShellLink 失败: 0x%08X", uint32(hr))
	}
	return obj, nil
}

func shellLinkPersistFile(obj unsafe.Pointer) (unsafe.Pointer, error) {
	var persist unsafe.Pointer
	ret, _, _ := syscall.Syscall(iunknownVtable(obj, 0), 3, uintptr(obj), uintptr(iidIPersistFilePointer), uintptr(unsafe.Pointer(&persist)))
	if hr := int32(ret); hr < 0 || persist == nil {
		return nil, fmt.Errorf("ShellLink 没有 IPersistFile: 0x%08X", uint32(hr))
	}
	return persist, nil
}

// taskbarLinkPointsTo 报告快捷方式文件 link 是不是指向程序 target（不区分大小写）。
func taskbarLinkPointsTo(link, target string) bool {
	if link == "" || target == "" {
		return false
	}
	return strings.EqualFold(shellLinkTargetPath(link), target)
}

func taskbarPinSupported() bool { return true }

// taskbarPinStateFor 报告一条快捷方式现在固定到任务栏上没有、能不能固定。固定不了的只说明原因，不算出错。
func taskbarPinStateFor(shortcut Shortcut) (TaskbarPinState, error) {
	target, err := taskbarPinTargetFor(shortcut)
	if err != nil {
		return TaskbarPinState{Supported: true, Reason: err.Error()}, nil
	}
	pinned, err := taskbarPinnedNow(target)
	if err != nil {
		return TaskbarPinState{Supported: true, CanPin: true}, err
	}
	return TaskbarPinState{Supported: true, Pinned: pinned, CanPin: true}, nil
}
