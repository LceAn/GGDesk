//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Everything（voidtools）的 IPC 客户端，只实现搜索要用的那一小段（官方 SDK 的 ipc/Everything_IPC.h，
// 结构体 1 字节对齐）。Everything 运行时有一个 EVERYTHING_TASKBAR_NOTIFICATION 窗口：向它发 WM_COPYDATA
// （dwData = 18，EVERYTHING_IPC_COPYDATA_QUERY2W，需要 Everything 1.4.1 以上），它按自己的索引查完，
// 再用 WM_COPYDATA 把结果回给我们指定的窗口。只读：不往 Everything 的数据库里写任何东西。

const (
	everythingIPCClass = "EVERYTHING_TASKBAR_NOTIFICATION"
	everythingIPCMsg   = 0x400 // WM_USER：取版本号这类简单查询直接发这个消息，返回值就是结果

	everythingGetMajor    = 0
	everythingGetMinor    = 1
	everythingGetRevision = 2

	everythingQuery2W = 18 // EVERYTHING_IPC_COPYDATA_QUERY2W
	// everythingReplyID 是我们自己定的回复标记：Everything 回复时 WM_COPYDATA 的 dwData 原样带上它。
	everythingReplyID = 0x4744

	everythingRequestName     = 0x0001 // 名称：DWORD 字符数 + UTF-16 + NUL
	everythingRequestPath     = 0x0002 // 所在文件夹：同上
	everythingRequestModified = 0x0040 // 最后修改时间：FILETIME（8 字节）
	everythingRequestRunCount = 0x0400 // 运行次数：DWORD（4 字节）

	everythingSortNameAscending = 1 // 按名称升序永远不花时间（别的不一定）

	everythingFlagFolder = 0x1
	everythingFlagDrive  = 0x2

	wmCopyData           = 0x004A
	msgFilterAllow       = 0x0001 // MSGFLT_ALLOW
	pmRemove             = 0x0001
	everythingSendWait   = 3 * time.Second
	everythingReplyWait  = 2 * time.Second
	everythingMaxReply   = 64 << 20 // 回复的数据上限：500 个候选通常不到 100 KB，超过这个数说明数据不对
	everythingReplyClass = "GGDeskEverythingReply"
)

var (
	errEverythingNotRunning = errors.New("Everything 没有在运行（文件搜索需要它在后台运行）")
	errEverythingTooOld     = errors.New("Everything 的版本太旧，文件搜索需要 1.4.1 以上")
	errEverythingNoReply    = errors.New("Everything 没有响应")
	errEverythingWindow     = errors.New("无法建立和 Everything 的连接")
)

func init() {
	searchFilesBackend = everythingSearch
}

// 以下三个结构体的字段全是 4 字节整数，Go 的自然对齐和 SDK 的 pack(1) 一致（28 / 8 / 20 字节）。

// everythingQuery2 是 EVERYTHING_IPC_QUERY2，后面紧跟以 NUL 结尾的 UTF-16 搜索词。
type everythingQuery2 struct {
	ReplyHwnd            uint32
	ReplyCopyDataMessage uint32
	SearchFlags          uint32
	Offset               uint32
	MaxResults           uint32
	RequestFlags         uint32
	SortType             uint32
}

// everythingItem2 是 EVERYYTHING_IPC_ITEM2：标志和这一项数据在回复里的偏移。
type everythingItem2 struct {
	Flags      uint32
	DataOffset uint32
}

// everythingList2 是回复的头部 EVERYTHING_IPC_LIST2，后面是 numitems 个 everythingItem2，再后面是各项的数据。
type everythingList2 struct {
	TotalItems   uint32
	NumItems     uint32
	Offset       uint32
	RequestFlags uint32
	SortType     uint32
}

// copyDataStruct 是 COPYDATASTRUCT：ULONG_PTR dwData，DWORD cbData，PVOID lpData。
type copyDataStruct struct {
	DwData uintptr
	CbData uint32
	LpData uintptr
}

// procChangeWindowMessageFilterEx 是这里唯一要新加的系统函数；建窗口、取消息那些托盘和热键已经在用。
var procChangeWindowMessageFilterEx = user32.NewProc("ChangeWindowMessageFilterEx")

// everythingReply 是一次查询的回复。Everything 的回复在本线程的窗口过程里到达（跨线程发来的消息，
// 在 SendMessage 等待期间就会被处理），所以同一时间只跑一个查询，用一份状态就够了。
type everythingReply struct {
	data []byte
}

var (
	everythingQueryMu   sync.Mutex
	everythingActive    *everythingReply
	everythingClassOnce sync.Once
	everythingClassOK   bool
)

// everythingWndProc 是回复窗口的窗口过程。syscall.NewCallback 的回调总数有上限，只在包初始化时注册一次。
var everythingWndProc = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message == wmCopyData && everythingActive != nil {
		// lParam 带来的是 COPYDATASTRUCT 的地址：先取回指针再解释成结构体（vet 认这种写法）。
		if sent := (*copyDataStruct)(*(*unsafe.Pointer)(unsafe.Pointer(&lParam))); sent.DwData == everythingReplyID {
			// lpData 指向对方进程的内存，只在这次调用期间有效：先整块拷下来。
			if size := int(sent.CbData); size > 0 && size <= everythingMaxReply {
				copied := make([]byte, size)
				copy(copied, unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&sent.LpData))), size))
				everythingActive.data = copied
			}
			return 1
		}
	}
	processed, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return processed
})

// everythingSupportsQuery2 判断版本是否支持 QUERY2（1.4.1 起）。
func everythingSupportsQuery2(major, minor, revision int) bool {
	return major > 1 || major == 1 && (minor > 4 || minor == 4 && revision >= 1)
}

// everythingSearch 向 Everything 查 search，返回至多 limit 个候选和一共匹配到多少。
func everythingSearch(search string, limit int) ([]FileHit, int, error) {
	classPtr, err := syscall.UTF16PtrFromString(everythingIPCClass)
	if err != nil {
		return nil, 0, err
	}
	ipc, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	if ipc == 0 {
		return nil, 0, errEverythingNotRunning
	}
	// 回复送到本线程的窗口里：线程要固定住，同一时间只跑一个查询。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	everythingQueryMu.Lock()
	defer everythingQueryMu.Unlock()

	major, err := everythingSimpleQuery(ipc, everythingGetMajor)
	if err != nil {
		return nil, 0, err
	}
	minor, err := everythingSimpleQuery(ipc, everythingGetMinor)
	if err != nil {
		return nil, 0, err
	}
	revision, err := everythingSimpleQuery(ipc, everythingGetRevision)
	if err != nil {
		return nil, 0, err
	}
	if !everythingSupportsQuery2(major, minor, revision) {
		return nil, 0, errEverythingTooOld
	}

	replyWindow, err := createEverythingReplyWindow()
	if err != nil {
		return nil, 0, err
	}
	defer procDestroyWindow.Call(replyWindow)

	hits, total, err := sendEverythingQuery(ipc, replyWindow, search, limit)
	if err != nil {
		return nil, 0, err
	}
	// 候选被截断（匹配到的比要的多），而搜索词是一个普通的词：再按「名称完全等于它」精确查一遍，
	// 把完全同名的补到最前。Everything 按名称升序给，匹配很多的时候（cmd、readme）真正想找的那个
	// 未必排在字母序的前几百个里。
	if total > len(hits) && exactNamePhaseApplies(search) {
		if exact, _, err := sendEverythingQuery(ipc, replyWindow, "wholefilename:"+search, limit); err == nil && len(exact) > 0 {
			hits = prependUniqueHits(exact, hits)
		}
	}
	return hits, total, nil
}

// sendEverythingQuery 发一次查询并等回复，返回候选（至多 limit 个）和一共匹配到多少。
func sendEverythingQuery(ipc, replyWindow uintptr, search string, limit int) ([]FileHit, int, error) {
	query := everythingQuery2{
		ReplyHwnd:            uint32(replyWindow),
		ReplyCopyDataMessage: everythingReplyID,
		MaxResults:           uint32(limit),
		RequestFlags:         everythingRequestName | everythingRequestPath | everythingRequestModified | everythingRequestRunCount,
		SortType:             everythingSortNameAscending,
	}
	units := utf16.Encode([]rune(search))
	buf := make([]byte, int(unsafe.Sizeof(query))+(len(units)+1)*2)
	copy(buf, (*[unsafe.Sizeof(query)]byte)(unsafe.Pointer(&query))[:])
	for i, unit := range units {
		binary.LittleEndian.PutUint16(buf[int(unsafe.Sizeof(query))+2*i:], unit)
	}
	sent := copyDataStruct{DwData: everythingQuery2W, CbData: uint32(len(buf)), LpData: uintptr(unsafe.Pointer(&buf[0]))}
	reply := &everythingReply{}
	everythingActive = reply
	defer func() { everythingActive = nil }()
	var accepted uintptr
	ret, _, callErr := procSendMessageTimeoutW.Call(ipc, wmCopyData, replyWindow, uintptr(unsafe.Pointer(&sent)),
		smtoAbortIfHung, uintptr(everythingSendWait/time.Millisecond), uintptr(unsafe.Pointer(&accepted)))
	if ret == 0 {
		return nil, 0, describeEverythingSendFailure(callErr)
	}
	if accepted == 0 {
		return nil, 0, errEverythingTooOld
	}
	// 回复通常在 SendMessage 返回前就到了；万一没到（Everything 事后才回），在这里等一会儿。
	deadline := time.Now().Add(everythingReplyWait)
	for reply.data == nil {
		if time.Now().After(deadline) {
			return nil, 0, errEverythingNoReply
		}
		pumpEverythingMessages()
		if reply.data == nil {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return parseEverythingReply(reply.data)
}

// exactNamePhaseApplies 判断搜索词能不能直接拿去做「名称完全等于」的精确查询：
// 一个普通的词，没有空格，也没有 Everything 自己的语法（通配符、|、path: 这些）。
func exactNamePhaseApplies(search string) bool {
	if search == "" || len(search) > 260 || strings.ContainsAny(search, " \t\r\n*?\"|<>!(){}:\\") {
		return false
	}
	return true
}

// prependUniqueHits 把 exact 排在 hits 前面，hits 里已经出现过的不再重复。
func prependUniqueHits(exact, hits []FileHit) []FileHit {
	seen := make(map[string]bool, len(exact))
	for _, hit := range exact {
		seen[strings.ToLower(hit.Full)] = true
	}
	merged := make([]FileHit, 0, len(exact)+len(hits))
	merged = append(merged, exact...)
	for _, hit := range hits {
		if !seen[strings.ToLower(hit.Full)] {
			merged = append(merged, hit)
		}
	}
	return merged
}

// everythingSimpleQuery 发一个只要返回值的简单查询（取版本号）。
func everythingSimpleQuery(ipc uintptr, command uintptr) (int, error) {
	var value uintptr
	ret, _, callErr := procSendMessageTimeoutW.Call(ipc, everythingIPCMsg, command, 0,
		smtoAbortIfHung, uintptr(everythingSendWait/time.Millisecond), uintptr(unsafe.Pointer(&value)))
	if ret == 0 {
		return 0, describeEverythingSendFailure(callErr)
	}
	return int(int32(uint32(value))), nil
}

// describeEverythingSendFailure 把发不出去的原因说清楚：Everything 卡住了，或者两边的运行权限不同。
func describeEverythingSendFailure(callErr error) error {
	var errno syscall.Errno
	if errors.As(callErr, &errno) {
		switch errno {
		case windows.ERROR_TIMEOUT:
			return errEverythingNoReply
		case windows.ERROR_ACCESS_DENIED:
			return errors.New("GGDesk 和 Everything 的运行权限不同（一个以管理员身份运行），无法连接")
		}
	}
	return errEverythingNoReply
}

// createEverythingReplyWindow 建一扇看不见的窗口接 Everything 的回复；窗口属于当前线程。
func createEverythingReplyWindow() (uintptr, error) {
	if !registerEverythingClass() {
		return 0, errEverythingWindow
	}
	namePtr, _ := syscall.UTF16PtrFromString(everythingReplyClass)
	instance, _, _ := procGetModuleHandleW.Call(0)
	window, _, callErr := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(namePtr)), 0, 0,
		0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		return 0, errors.Join(errEverythingWindow, callErr)
	}
	// GGDesk 以管理员身份运行、Everything 没有时，系统默认不让低权限进程给自己发 WM_COPYDATA；这里放开。
	procChangeWindowMessageFilterEx.Call(window, wmCopyData, msgFilterAllow, 0)
	return window, nil
}

func registerEverythingClass() bool {
	everythingClassOnce.Do(func() {
		namePtr, err := syscall.UTF16PtrFromString(everythingReplyClass)
		if err != nil {
			return
		}
		instance, _, _ := procGetModuleHandleW.Call(0)
		// 和托盘、热键的服务一样用 WNDCLASSW。类已经注册过（同一个进程里查过一次）会返回 0，不影响建窗口。
		class := wndClassW{windowProc: everythingWndProc, instance: instance, className: namePtr}
		atom, _, _ := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class)))
		everythingClassOK = atom != 0
	})
	return everythingClassOK
}

// pumpEverythingMessages 处理当前线程队列里排着的消息；跨线程发来的消息（包括回复）也会在这时送进窗口过程。
func pumpEverythingMessages() {
	var message msgStruct
	for {
		found, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, pmRemove)
		if found == 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}

// parseEverythingReply 解析 EVERYTHING_IPC_LIST2。各项的数据按请求位的顺序排：名称、路径、修改时间、运行次数。
// 数据对不上（长度越界、没有结尾的 NUL）就到此为止，后面的不再信。
func parseEverythingReply(data []byte) ([]FileHit, int, error) {
	if len(data) < int(unsafe.Sizeof(everythingList2{})) {
		return nil, 0, errors.New("Everything 返回的数据不完整")
	}
	var list everythingList2
	header := int(unsafe.Sizeof(list))
	copy((*[unsafe.Sizeof(everythingList2{})]byte)(unsafe.Pointer(&list))[:], data[:header])
	count := int(list.NumItems)
	if header+count*int(unsafe.Sizeof(everythingItem2{})) > len(data) {
		count = max(0, (len(data)-header)/int(unsafe.Sizeof(everythingItem2{})))
	}
	hits := make([]FileHit, 0, count)
	for i := 0; i < count; i++ {
		var item everythingItem2
		at := header + i*int(unsafe.Sizeof(everythingItem2{}))
		copy((*[unsafe.Sizeof(everythingItem2{})]byte)(unsafe.Pointer(&item))[:], data[at:at+int(unsafe.Sizeof(item))])
		offset := int(item.DataOffset)
		name, next, ok := readEverythingString(data, offset)
		if !ok {
			break
		}
		offset = next
		path := ""
		if list.RequestFlags&everythingRequestPath != 0 {
			if path, offset, ok = readEverythingString(data, offset); !ok {
				break
			}
		}
		var modified uint64
		if list.RequestFlags&everythingRequestModified != 0 {
			if modified, offset, ok = readEverythingUint64(data, offset); !ok {
				break
			}
		}
		var runCount uint32
		if list.RequestFlags&everythingRequestRunCount != 0 {
			if runCount, offset, ok = readEverythingUint32(data, offset); !ok {
				break
			}
		}
		hits = append(hits, fileHitFromEverything(name, path, item.Flags, modified, runCount))
	}
	return hits, int(list.TotalItems), nil
}

// fileHitFromEverything 把一项拼成完整路径：磁盘根（C:）没有路径，其余是「路径\名称」。
func fileHitFromEverything(name, path string, flags uint32, modified uint64, runCount uint32) FileHit {
	hit := FileHit{Name: name, Path: path, RunCount: runCount, Modified: modified}
	hit.IsFolder = flags&everythingFlagFolder != 0
	hit.IsDrive = flags&everythingFlagDrive != 0
	switch {
	case hit.IsDrive || path == "":
		hit.Full = name
	case strings.HasSuffix(path, `\`) || strings.HasSuffix(path, "/"):
		hit.Full = path + name
	default:
		hit.Full = path + `\` + name
	}
	return hit
}

// readEverythingString 读「DWORD 字符数 + UTF-16 + NUL」的一段，返回内容和下一段的偏移。
func readEverythingString(data []byte, offset int) (string, int, bool) {
	if offset < 0 || offset+4 > len(data) {
		return "", offset, false
	}
	chars := int(binary.LittleEndian.Uint32(data[offset:]))
	start := offset + 4
	if chars < 0 || chars > (len(data)-start-2)/2 {
		return "", offset, false
	}
	end := start + chars*2
	if binary.LittleEndian.Uint16(data[end:end+2]) != 0 {
		return "", offset, false
	}
	units := make([]uint16, chars)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[start+2*i:])
	}
	return string(utf16.Decode(units)), end + 2, true
}

func readEverythingUint32(data []byte, offset int) (uint32, int, bool) {
	if offset < 0 || offset+4 > len(data) {
		return 0, offset, false
	}
	return binary.LittleEndian.Uint32(data[offset:]), offset + 4, true
}

func readEverythingUint64(data []byte, offset int) (uint64, int, bool) {
	if offset < 0 || offset+8 > len(data) {
		return 0, offset, false
	}
	return binary.LittleEndian.Uint64(data[offset:]), offset + 8, true
}
