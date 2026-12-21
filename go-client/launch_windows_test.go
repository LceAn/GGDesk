//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestShellExecuteInfoMatchesTheWin32Layout SHELLEXECUTEINFOW 的大小和字段位置。cbSize 传的就是
// 这个结构体的大小，少一个字段（比如结尾的 hProcess）系统就拒绝执行；fMask 是 4 字节，
// x64 上它与 hwnd 之间由对齐补出 4 字节。
func TestShellExecuteInfoMatchesTheWin32Layout(t *testing.T) {
	var info shellExecuteInfo
	ptr := unsafe.Sizeof(uintptr(0))
	if size := unsafe.Sizeof(info); size != 14*ptr {
		t.Fatalf("sizeof = %d, want %d (sizeof SHELLEXECUTEINFOW)", size, 14*ptr)
	}
	if offset := unsafe.Offsetof(info.Mask); offset != 4 {
		t.Fatalf("fMask sits at offset %d, want 4", offset)
	}
	fields := []struct {
		name   string
		offset uintptr
		slots  uintptr
	}{
		{"hwnd", unsafe.Offsetof(info.Hwnd), 1},
		{"lpVerb", unsafe.Offsetof(info.Verb), 2},
		{"lpFile", unsafe.Offsetof(info.File), 3},
		{"lpParameters", unsafe.Offsetof(info.Parameters), 4},
		{"lpDirectory", unsafe.Offsetof(info.Directory), 5},
		{"nShow", unsafe.Offsetof(info.Show), 6},
		{"hInstApp", unsafe.Offsetof(info.InstApp), 7},
		{"lpIDList", unsafe.Offsetof(info.IDList), 8},
		{"lpClass", unsafe.Offsetof(info.Class), 9},
		{"hkeyClass", unsafe.Offsetof(info.ClassKey), 10},
		{"dwHotKey", unsafe.Offsetof(info.HotKey), 11},
		{"hMonitor", unsafe.Offsetof(info.Monitor), 12},
		{"hProcess", unsafe.Offsetof(info.Process), 13},
	}
	for _, field := range fields {
		if field.offset != field.slots*ptr {
			t.Errorf("%s sits at offset %d, want %d", field.name, field.offset, field.slots*ptr)
		}
	}
}

// TestShellExecuteLaunchesARealTarget 真的启动一个进程：拿测试程序自己当日标（窗口隐藏，
// 测试机上不冒窗），子进程写出标记文件。启动链路上任何一环坏了这里都会失败。
func TestShellExecuteLaunchesARealTarget(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "launched.txt")
	before := consoleWindows()
	// 单独的「--」让测试程序停止解析选项，后面的参数原样留给 TestLaunchHelperProcess。
	args := "-test.run=^TestLaunchHelperProcess$ -- --launch-marker \"" + marker + "\""
	if err := shellExecuteShow("open", exe, args, swHide); err != nil {
		t.Fatalf("launch: %v", err)
	}
	pid := waitForLaunchMarker(t, marker)
	// 控制台在进程跑第一条指令之前就建好了：标记文件出现后稍等再看，没有新窗口才算真的隐藏。
	time.Sleep(300 * time.Millisecond)
	if opened := consoleWindows(); !sameWindows(before, opened) {
		t.Errorf("launching with SW_HIDE still opened a console window: before %v, after %v", before, opened)
	}
	if handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
		state, _ := windows.WaitForSingleObject(handle, 10000)
		windows.CloseHandle(handle)
		if state != windows.WAIT_OBJECT_0 {
			t.Errorf("the launched process did not exit: wait state %d", state)
		}
	}
}

// TestLaunchHelperProcess 不是测试：被 TestShellExecuteLaunchesARealTarget 启动后写下标记文件。
func TestLaunchHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg == "--launch-marker" && i+1 < len(os.Args) {
			if err := os.WriteFile(os.Args[i+1], []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "launch helper:", err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
}

// TestShellExecuteReportsWhyItFailed 失败码取自调用本身：目标不存在时报「找不到目标」，
// 而不是调用完再问系统得到的「系统错误 0」；系统错误框被 SEE_MASK_FLAG_NO_UI 压掉。
func TestShellExecuteReportsWhyItFailed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-app.exe")
	err := launchNormal(missing, "")
	if err == nil || !strings.Contains(err.Error(), "找不到目标") || !strings.Contains(err.Error(), missing) {
		t.Fatalf("launching a missing target must name it, got %v", err)
	}
}

// TestDescribeShellFailure 系统失败码到提示语的对应关系。
func TestDescribeShellFailure(t *testing.T) {
	cases := []struct {
		verb string
		code syscall.Errno
		want string
	}{
		{"runas", windows.ERROR_CANCELLED, "已取消管理员授权"},
		{"open", windows.ERROR_CANCELLED, "已取消启动"},
		{"open", windows.ERROR_FILE_NOT_FOUND, "找不到目标：calc.exe"},
		{"open", windows.ERROR_PATH_NOT_FOUND, "找不到目标：calc.exe"},
		{"runas", windows.ERROR_ACCESS_DENIED, "权限不足，无法启动该目标"},
		{"open", windows.ERROR_ELEVATION_REQUIRED, "权限不足，无法启动该目标"},
		{"runas", windows.ERROR_NOT_SUPPORTED, "管理员启动失败（系统错误 50）"},
		{"open", windows.ERROR_NOT_SUPPORTED, "启动失败（系统错误 50）"},
		{"open", 0, "启动失败（系统没有给出原因）"},
		{"runas", 0, "管理员启动失败（系统没有给出原因）"},
	}
	for _, c := range cases {
		if got := describeShellFailure(c.verb, "calc.exe", c.code); got == nil || got.Error() != c.want {
			t.Errorf("describeShellFailure(%q, %d) = %v, want %q", c.verb, c.code, got, c.want)
		}
	}
	if got := describeShellFailure("runas", "calc.exe", windows.ERROR_CANCELLED); got != ErrLaunchCancelled {
		t.Errorf("a declined UAC prompt must be ErrLaunchCancelled so the launch is not counted, got %v", got)
	}
}

func waitForLaunchMarker(t *testing.T, marker string) int {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(marker); err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatalf("the launched process wrote %q", data)
			}
			return pid
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the launched process never wrote %s", marker)
	return 0
}

// consoleWindows 记下此刻看得见的控制台 / 终端窗口（控制台窗口属于 conhost 或终端，不属于被启动的进程，
// 所以按窗口类名找，不按进程找）。
func consoleWindows() map[uintptr]bool {
	found := map[uintptr]bool{}
	classes := map[string]bool{
		"ConsoleWindowClass":            true,
		"CASCADIA_HOSTING_WINDOW_CLASS": true,
		"PseudoConsoleWindow":           true,
	}
	callback := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
			return 1
		}
		name := make([]uint16, 128)
		if n, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))); n != 0 {
			if classes[windows.UTF16ToString(name)] {
				found[hwnd] = true
			}
		}
		return 1
	})
	if ok, _, err := procEnumWindows.Call(callback, 0); ok == 0 && err != nil {
		fmt.Fprintln(os.Stderr, "EnumWindows:", err)
	}
	return found
}

func sameWindows(before, after map[uintptr]bool) bool {
	for hwnd := range after {
		if !before[hwnd] {
			return false
		}
	}
	return true
}
