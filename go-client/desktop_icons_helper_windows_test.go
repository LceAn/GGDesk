//go:build windows

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 跨进程读写列表视图：另起一个进程，里面有一扇列表视图（摆在屏幕外，看不见）和六个条目；这边用读真实桌面
// 同一套办法读出名称和位置、把条目挪到网格上，再读回来核对。资源管理器的桌面视图就是这样一扇别的进程里的列表视图。
func TestDesktopViewReadsAndMovesAcrossProcesses(t *testing.T) {
	helper := exec.Command(os.Args[0], "-test.run=^TestDesktopListHelper$")
	helper.Env = append(os.Environ(), "GGDESK_LIST_HELPER=1")
	var stderr bytes.Buffer
	helper.Stderr = &stderr
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = helper.Process.Kill()
		_ = helper.Wait()
	}()
	// 辅助进程报 READY 时带上它自己的格子大小，下面核对跨进程读出来的是不是这两个数。
	type helperReady struct{ spacingX, spacingY int }
	ready := make(chan helperReady, 1)
	failure := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		lines := []string{}
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "READY") {
				state := helperReady{}
				if _, err := fmt.Sscanf(line, "READY %d %d", &state.spacingX, &state.spacingY); err != nil {
					failure <- fmt.Errorf("辅助进程报的是 %q：%v", line, err)
					return
				}
				ready <- state
				return
			}
			lines = append(lines, line)
		}
		_ = helper.Wait()
		failure <- fmt.Errorf("辅助进程没有报 READY 就结束了：%s%s", strings.Join(lines, " / "), strings.TrimSpace(stderr.String()))
	}()
	var spacing helperReady
	select {
	case spacing = <-ready:
	case err := <-failure:
		t.Fatal(err)
	case <-time.After(30 * time.Second):
		t.Fatal("等不到辅助进程")
	}

	window := findWindowByClass(helperWindowClass)
	if window == 0 {
		t.Fatal("找不到辅助进程的窗口")
	}
	list, _, _ := procFindWindowExW.Call(window, 0, uintptr(unsafe.Pointer(desktopClassPtr("SysListView32"))), 0)
	if list == 0 {
		t.Fatal("找不到辅助进程里的列表视图")
	}
	view, err := openDesktopViewOn(list)
	if err != nil {
		t.Fatal(err)
	}
	if view.AutoArrange() || view.SnapToGrid() {
		t.Errorf("这扇视图既没开自动排列，也没开对齐网格")
	}
	icons, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	if len(icons) != 6 || view.Count() != 6 {
		t.Fatalf("读到 %d 个条目（条数 %d），应为 6", len(icons), view.Count())
	}
	for i, icon := range icons {
		if icon.Name != fmt.Sprintf("图标 %d", i+1) || icon.Index != i || icon.X != 37*(i+1) || icon.Y != 53*(i+1) {
			t.Errorf("第 %d 个条目读成 %q (%d,%d)，应为「图标 %d」(%d,%d)", i, icon.Name, icon.X, icon.Y, i+1, 37*(i+1), 53*(i+1))
		}
	}
	if spacing.spacingX <= 0 || spacing.spacingY <= 0 {
		t.Fatalf("辅助进程报的格子大小是 %d×%d", spacing.spacingX, spacing.spacingY)
	}
	if spacingX, spacingY := view.Spacing(); spacingX != spacing.spacingX || spacingY != spacing.spacingY {
		t.Errorf("格子大小跨进程读到 %d×%d，控件自己报的是 %d×%d", spacingX, spacingY, spacing.spacingX, spacing.spacingY)
	}
	if width, height := view.ClientSize(); width != 400 || height != helperViewHeight {
		t.Errorf("视图大小读到 %d×%d，应为 400×%d", width, height, helperViewHeight)
	}
	for i, icon := range icons {
		if err := view.Move(icon.Index, 22+(i%3)*76, 2+(i/3)*84); err != nil {
			t.Fatalf("挪第 %d 个：%v", i, err)
		}
	}
	if err := view.Move(99, 0, 0); err == nil {
		t.Errorf("挪一个不存在的序号应当报错")
	}
	after, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	for i, icon := range after {
		if wantX, wantY := 22+(i%3)*76, 2+(i/3)*84; icon.X != wantX || icon.Y != wantY {
			t.Errorf("第 %d 个条目挪到了 (%d,%d)，应为 (%d,%d)", i, icon.X, icon.Y, wantX, wantY)
		}
	}
	view.Close()
	view.Close() // 关两次不出事
	procPostMessageW.Call(window, wmClose, 0, 0)
	done := make(chan struct{})
	go func() {
		_ = helper.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Errorf("辅助进程没有退出")
	}
}

const (
	wmClose            = 0x0010
	lvmInsertItemW     = lvmFirst + 77
	lvmGetIconSpacing  = lvmFirst + 51
	iccListViewClasses = 0x00000001
	helperWindowClass  = "GGDeskListHelper"
	helperItems        = 6
	swShowNoActivate   = 4
	wsChild            = 0x40000000
	// 视图比条目摆的范围高，就不会出滚动条（滚动条会吃掉 17 像素宽）。
	helperViewHeight = 500
	helperLifetime   = 30 * time.Second
)

// helperScreenDistance 把窗口摆在屏幕外：看不见，也不会出现在谁眼前。
var helperScreenDistance = -20000

var (
	procInitCommonControlsEx  = windows.NewLazySystemDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	procHelperSendMessageW    = user32.NewProc("SendMessageW")
	procHelperGetMessageW     = user32.NewProc("GetMessageW")
	procHelperShowWindow      = user32.NewProc("ShowWindow")
	procHelperPostQuitMessage = user32.NewProc("PostQuitMessage")
)

// TestDesktopListHelper 是上面那个测试的另一半：建一扇摆在屏幕外的列表视图、放六个条目，等主测试来读和挪。
func TestDesktopListHelper(t *testing.T) {
	if os.Getenv("GGDESK_LIST_HELPER") != "1" {
		t.Skip("只在 TestDesktopViewReadsAndMovesAcrossProcesses 起的子进程里运行")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	controls := struct{ size, classes uint32 }{8, iccListViewClasses}
	if ret, _, _ := procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&controls))); ret == 0 {
		fmt.Println("InitCommonControlsEx failed")
		os.Exit(2)
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString(helperWindowClass)
	class := wndClassW{windowProc: helperWndProc, instance: instance, className: className}
	if atom, _, _ := procRegisterClassW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		fmt.Println("RegisterClass failed")
		os.Exit(2)
	}
	window, _, _ := procCreateWindowExW.Call(wsExToolWindow|wsExNoActivate, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)), 0,
		uintptr(helperScreenDistance), uintptr(helperScreenDistance), 400, helperViewHeight, 0, 0, instance, 0)
	if window == 0 {
		fmt.Println("CreateWindow failed")
		os.Exit(2)
	}
	list, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(desktopClassPtr("SysListView32"))), 0, wsChild|wsVisible,
		0, 0, 400, helperViewHeight, window, 0, instance, 0)
	if list == 0 {
		fmt.Println("CreateWindow(list) failed")
		os.Exit(2)
	}
	for i := 1; i <= helperItems; i++ {
		text, _ := syscall.UTF16PtrFromString(fmt.Sprintf("图标 %d", i))
		item := lvItemW{Mask: lvifText, IItem: int32(i - 1), PszText: uintptr(unsafe.Pointer(text))}
		if ret, _, _ := procHelperSendMessageW.Call(list, lvmInsertItemW, 0, uintptr(unsafe.Pointer(&item))); int32(ret) == -1 {
			fmt.Println("InsertItem failed")
			os.Exit(2)
		}
		runtime.KeepAlive(text)
		position := pointStruct{X: int32(37 * i), Y: int32(53 * i)}
		procHelperSendMessageW.Call(list, lvmSetItemPosition32, uintptr(i-1), uintptr(unsafe.Pointer(&position)))
	}
	procHelperShowWindow.Call(window, swShowNoActivate)
	spacing, _, _ := procHelperSendMessageW.Call(list, lvmGetIconSpacing, 0, 0)
	fmt.Printf("READY %d %d\n", int32(spacing)&0xFFFF, int32(uint32(spacing)>>16))
	// 最多等半分钟；主测试发 WM_CLOSE 来就退出。
	go func() {
		time.Sleep(helperLifetime)
		procPostMessageW.Call(window, wmClose, 0, 0)
	}()
	var message msgStruct
	for {
		ret, _, _ := procHelperGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}

// helperWndProc 是辅助窗口的窗口过程：收到 WM_CLOSE 就销毁窗口，销毁之后发退出消息，让消息循环结束。
var helperWndProc = syscall.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message == wmClose {
		procDestroyWindow.Call(hwnd)
		return 0
	}
	if message == wmDestroy {
		procHelperPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
})
