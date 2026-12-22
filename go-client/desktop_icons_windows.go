//go:build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 桌面图标。资源管理器的桌面是一个列表视图：Progman → SHELLDLL_DefView → SysListView32（FolderView），
// 每个图标的名称和位置都在这个视图里。视图属于 explorer.exe，它的消息带的是它自己地址空间里的指针，
// 所以读写条目要先在它的进程里准备一块内存（VirtualAllocEx），把结构写进去，发消息，再把结果读回来。
// 这里只挪动图标的位置，不增删任何东西。

var (
	procFindWindowExW      = user32.NewProc("FindWindowExW")
	procGetClientRect      = user32.NewProc("GetClientRect")
	procSetWindowLongPtrW  = user32.NewProc("SetWindowLongPtrW")
	procVirtualAllocEx     = kernel32.NewProc("VirtualAllocEx")
	procVirtualFreeEx      = kernel32.NewProc("VirtualFreeEx")
	procWriteProcessMemory = kernel32.NewProc("WriteProcessMemory")
	procReadProcessMemory  = kernel32.NewProc("ReadProcessMemory")
)

const (
	lvmFirst             = 0x1000
	lvmGetItemCount      = lvmFirst + 4
	lvmGetItemPosition   = lvmFirst + 16
	lvmSetItemPosition32 = lvmFirst + 49
	lvmGetItemSpacing    = lvmFirst + 51
	lvmGetItemTextW      = lvmFirst + 115
	lvifText             = 0x0001
	lvsAutoArrange       = 0x0100
	lvsSnapToGrid        = 0x00080000
	gwlStyle             = ^uintptr(15) // GWL_STYLE (-16)
	remoteMemCommit      = 0x1000
	remoteMemReserve     = 0x2000
	remoteMemRelease     = 0x8000
	remotePageReadWrite  = 0x04
	desktopIconTextChars = 260
	// maxDesktopIcons 是一次最多处理的图标数，防止读到一个离谱的条数。
	maxDesktopIcons = 2000
	// desktopMessageTimeoutMs 是等资源管理器回答一次的时限；它卡住时这里不会跟着卡死。
	desktopMessageTimeoutMs = 2000
	// 暂存内存的布局：一个 POINT、一个 LVITEMW、一段放名称的缓冲。
	remotePointOffset = 0
	remoteItemOffset  = 8
	remoteTextOffset  = 8 + 88
	remoteBlockSize   = 1024
)

var (
	errDesktopViewMissing = errors.New("找不到桌面的图标视图，资源管理器可能正在重启")
	errDesktopNoAnswer    = errors.New("资源管理器没有回应，稍后再试")
	errDesktopAutoArrange = errors.New("桌面开着「自动排列图标」，位置由系统决定。请在桌面右键 → 查看 里取消勾选它，再来整理")
)

// lvItemW 是列表视图的 LVITEMW（x64 下 88 字节）。里面的指针字段填的是 explorer 进程里的地址，
// 只当数字写过去，不是 Go 的指针。
type lvItemW struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	State      uint32
	StateMask  uint32
	PszText    uintptr
	CchTextMax int32
	IImage     int32
	LParam     uintptr
	IIndent    int32
	IGroupID   int32
	CColumns   uint32
	PuColumns  uintptr
	PiColFmt   uintptr
	IGroup     int32
}

// remoteBlock 是在另一个进程的地址空间里准备好的一块内存。
type remoteBlock struct {
	handle windows.Handle
	addr   unsafe.Pointer // 远端地址；按 unsafe.Pointer 存，调用时才在参数里转成 uintptr
	size   uintptr
}

func allocRemoteBlock(handle windows.Handle, size uintptr) (*remoteBlock, error) {
	addr, _, err := procVirtualAllocEx.Call(uintptr(handle), 0, size, remoteMemCommit|remoteMemReserve, remotePageReadWrite)
	if addr == 0 {
		return nil, fmt.Errorf("在资源管理器的进程里申请内存失败：%w", err)
	}
	var address unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&address)) = addr
	return &remoteBlock{handle: handle, addr: address, size: size}, nil
}

func (b *remoteBlock) remote(offset uintptr) uintptr {
	return uintptr(b.addr) + offset
}

// write 把 data 写进远端内存的 offset 处。
func (b *remoteBlock) write(offset uintptr, data unsafe.Pointer, size uintptr) error {
	var done uintptr
	ret, _, _ := procWriteProcessMemory.Call(uintptr(b.handle), b.remote(offset), uintptr(data), size, uintptr(unsafe.Pointer(&done)))
	if ret == 0 || done != size {
		return errors.New("写不进资源管理器的进程内存")
	}
	return nil
}

// read 把远端内存 offset 处的 size 个字节读到 data。
func (b *remoteBlock) read(offset uintptr, data unsafe.Pointer, size uintptr) error {
	var done uintptr
	ret, _, _ := procReadProcessMemory.Call(uintptr(b.handle), b.remote(offset), uintptr(data), size, uintptr(unsafe.Pointer(&done)))
	if ret == 0 || done != size {
		return errors.New("读不到资源管理器的进程内存")
	}
	return nil
}

func (b *remoteBlock) free() {
	procVirtualFreeEx.Call(uintptr(b.handle), b.remote(0), 0, remoteMemRelease)
	b.addr = nil
}

// desktopView 是打开了的桌面图标视图：列表窗口、它所属的 explorer 进程句柄，和进程里的一块暂存内存。用完要 Close。
type desktopView struct {
	list   uintptr
	handle windows.Handle
	block  *remoteBlock
}

func openDesktopView() (*desktopView, error) {
	list := findDesktopListView()
	if list == 0 {
		return nil, errDesktopViewMissing
	}
	return openDesktopViewOn(list)
}

// openDesktopViewOn 打开一扇已经找到的列表视图（桌面的，或者测试里另起的）。
func openDesktopViewOn(list uintptr) (*desktopView, error) {
	pid := windowProcessID(list)
	if pid == 0 {
		return nil, errors.New("无法确定桌面图标视图所属的进程")
	}
	access := uint32(windows.PROCESS_VM_OPERATION | windows.PROCESS_VM_READ | windows.PROCESS_VM_WRITE | windows.PROCESS_QUERY_INFORMATION)
	handle, err := windows.OpenProcess(access, false, pid)
	if err != nil {
		return nil, fmt.Errorf("打不开资源管理器的进程：%w", err)
	}
	block, err := allocRemoteBlock(handle, remoteBlockSize)
	if err != nil {
		windows.CloseHandle(handle)
		return nil, err
	}
	return &desktopView{list: list, handle: handle, block: block}, nil
}

func (v *desktopView) Close() {
	if v == nil {
		return
	}
	if v.block != nil {
		v.block.free()
		v.block = nil
	}
	if v.handle != 0 {
		windows.CloseHandle(v.handle)
		v.handle = 0
	}
}

// send 给列表视图发一条消息并等它回答；ok 为假表示它没有在时限内回答。
func (v *desktopView) send(message uint32, wParam, lParam uintptr) (result uintptr, ok bool) {
	ret, _, _ := procSendMessageTimeoutW.Call(v.list, uintptr(message), wParam, lParam, smtoAbortIfHung, uintptr(desktopMessageTimeoutMs), uintptr(unsafe.Pointer(&result)))
	return result, ret != 0
}

// Count 是桌面上的图标数。
func (v *desktopView) Count() int {
	count, _ := v.send(lvmGetItemCount, 0, 0)
	if count > maxDesktopIcons {
		return maxDesktopIcons
	}
	return int(count)
}

// Spacing 是图标格子的宽和高（像素）。
func (v *desktopView) Spacing() (int, int) {
	value, _ := v.send(lvmGetItemSpacing, 0, 0)
	return int(int32(value) & 0xFFFF), int(int32(uint32(value)) >> 16)
}

// AutoArrange 报告桌面是否开着「自动排列图标」：开着时图标的位置由系统决定，挪不动。
func (v *desktopView) AutoArrange() bool {
	style, _, _ := procGetWindowLongPtrW.Call(v.list, gwlStyle)
	return style&lvsAutoArrange != 0
}

// SnapToGrid 报告桌面是否开着「将图标与网格对齐」：开着时系统会把挪过去的位置吸到它自己的网格上。
func (v *desktopView) SnapToGrid() bool {
	style, _, _ := procGetWindowLongPtrW.Call(v.list, gwlStyle)
	return style&lvsSnapToGrid != 0
}

// ClientSize 是列表视图的大小（像素），也就是图标可以摆放的范围。
func (v *desktopView) ClientSize() (int, int) {
	var rect rectValue
	if ret, _, _ := procGetClientRect.Call(v.list, uintptr(unsafe.Pointer(&rect))); ret == 0 {
		return 0, 0
	}
	return int(rect.right), int(rect.bottom)
}

// Icons 读出桌面上的全部图标：序号、名称、位置。位置是列表视图的坐标（像素）。
func (v *desktopView) Icons() ([]DesktopIcon, error) {
	count := v.Count()
	icons := make([]DesktopIcon, 0, count)
	text := make([]uint16, desktopIconTextChars)
	for index := 0; index < count; index++ {
		icon, err := v.icon(index, text)
		if err != nil {
			return nil, err
		}
		icons = append(icons, icon)
	}
	return icons, nil
}

func (v *desktopView) icon(index int, text []uint16) (DesktopIcon, error) {
	item := lvItemW{Mask: lvifText, IItem: int32(index), PszText: v.block.remote(remoteTextOffset), CchTextMax: desktopIconTextChars}
	if err := v.block.write(remoteItemOffset, unsafe.Pointer(&item), unsafe.Sizeof(item)); err != nil {
		return DesktopIcon{}, err
	}
	if _, ok := v.send(lvmGetItemTextW, uintptr(index), v.block.remote(remoteItemOffset)); !ok {
		return DesktopIcon{}, errDesktopNoAnswer
	}
	for i := range text {
		text[i] = 0
	}
	if err := v.block.read(remoteTextOffset, unsafe.Pointer(&text[0]), uintptr(len(text)*2)); err != nil {
		return DesktopIcon{}, err
	}
	position, err := v.position(index)
	if err != nil {
		return DesktopIcon{}, err
	}
	return DesktopIcon{Index: index, Name: windows.UTF16ToString(text), X: int(position.X), Y: int(position.Y)}, nil
}

// position 读出序号 index 的图标在视图里的位置（像素）。
func (v *desktopView) position(index int) (pointStruct, error) {
	var position pointStruct
	placed, ok := v.send(lvmGetItemPosition, uintptr(index), v.block.remote(remotePointOffset))
	if !ok {
		return position, errDesktopNoAnswer
	}
	if placed == 0 {
		// 视图没给位置：这时内存里留着上一次写进去的数，不能当成位置用。
		return position, fmt.Errorf("资源管理器没有给出第 %d 个图标的位置", index+1)
	}
	if err := v.block.read(remotePointOffset, unsafe.Pointer(&position), unsafe.Sizeof(position)); err != nil {
		return position, err
	}
	return position, nil
}

// Move 把序号 index 的图标挪到 (x, y)。位置原样生效，不由系统再对齐一次网格：整理时给出的位置本来就落在网格上。
func (v *desktopView) Move(index, x, y int) error {
	if index < 0 || index >= v.Count() {
		return fmt.Errorf("桌面上没有第 %d 个图标", index+1)
	}
	if x < -2147483648 || x > 2147483647 || y < -2147483648 || y > 2147483647 {
		return fmt.Errorf("图标位置越界：(%d, %d)", x, y)
	}
	position := pointStruct{X: int32(x), Y: int32(y)}
	if err := v.block.write(remotePointOffset, unsafe.Pointer(&position), unsafe.Sizeof(position)); err != nil {
		return err
	}
	// LVM_SETITEMPOSITION 收的是打包成两个 16 位数的坐标；这里给的坐标可能是负数（桌面铺到主屏左边或上边时），
	// 所以用收 POINT 的 LVM_SETITEMPOSITION32。它不报告成败，挪完读回来核对。
	if _, ok := v.send(lvmSetItemPosition32, uintptr(index), v.block.remote(remotePointOffset)); !ok {
		return errDesktopNoAnswer
	}
	actual, err := v.position(index)
	if err != nil {
		return err
	}
	// 桌面开着「将图标与网格对齐」时，系统会把位置吸到它自己的网格上，差一点不算没挪到；差出半格以上就是没挪到。
	spacingX, spacingY := v.Spacing()
	if spacingX <= 0 || spacingY <= 0 {
		spacingX, spacingY = 1, 1
	}
	if absDiff(int(actual.X), x) > spacingX/2 || absDiff(int(actual.Y), y) > spacingY/2 {
		return fmt.Errorf("第 %d 个图标被挪到了 (%d,%d)，没到 (%d,%d)", index+1, actual.X, actual.Y, x, y)
	}
	return nil
}

// findDesktopListView 找到桌面的图标列表视图。
func findDesktopListView() uintptr {
	if progman := findWindowByClass("Progman"); progman != 0 {
		if list := desktopListUnder(progman); list != 0 {
			return list
		}
	}
	// 开着壁纸轮换时，桌面视图挂在一个 WorkerW 下面，不是 Progman 直接的子窗口。
	state := desktopWorkerSearch{}
	procEnumWindows.Call(desktopWorkerCallback, uintptr(unsafe.Pointer(&state)))
	return state.found
}

type desktopWorkerSearch struct {
	found uintptr
}

// desktopWorkerCallback 在顶层的 WorkerW 窗口里找桌面视图。回调的形参必须正好两个。
var desktopWorkerCallback = syscall.NewCallback(func(hwnd, param uintptr) uintptr {
	state := (*desktopWorkerSearch)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	if windowClass(hwnd) != "WorkerW" {
		return 1
	}
	if list := desktopListUnder(hwnd); list != 0 {
		state.found = list
		return 0
	}
	return 1
})

// desktopListUnder 在 parent 下面找 SHELLDLL_DefView → SysListView32(FolderView)。
func desktopListUnder(parent uintptr) uintptr {
	defView, _, _ := procFindWindowExW.Call(parent, 0, uintptr(unsafe.Pointer(desktopClassPtr("SHELLDLL_DefView"))), 0)
	if defView == 0 {
		return 0
	}
	list, _, _ := procFindWindowExW.Call(defView, 0, uintptr(unsafe.Pointer(desktopClassPtr("SysListView32"))), uintptr(unsafe.Pointer(desktopClassPtr("FolderView"))))
	return list
}

// findWindowByClass 按窗口类名找一个顶层窗口。
func findWindowByClass(class string) uintptr {
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(desktopClassPtr(class))), 0)
	return hwnd
}

// desktopClassPtr 把类名转成 UTF-16 指针，放在包级变量里保证它一直有效（这些名字是固定的几个）。
var desktopClassPointers = map[string]*uint16{}

func desktopClassPtr(class string) *uint16 {
	if pointer, ok := desktopClassPointers[class]; ok {
		return pointer
	}
	pointer, err := syscall.UTF16PtrFromString(class)
	if err != nil {
		return nil
	}
	desktopClassPointers[class] = pointer
	return pointer
}
