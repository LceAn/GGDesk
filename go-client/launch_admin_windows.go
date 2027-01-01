package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

const (
	seeMaskNoAsync = uint32(0x00000100) // SEE_MASK_NOASYNC：调用返回前完成解析，句柄可安全释放
	seeMaskNoUI    = uint32(0x00000400) // SEE_MASK_FLAG_NO_UI：失败时不弹系统错误框，由应用自己提示
	swHide         = int32(0)
	swShowNormal   = int32(1)
)

// ErrLaunchCancelled 表示用户在 UAC 提示里点了「否」；不是故障，不应计入启动次数。
var ErrLaunchCancelled = errors.New("已取消管理员授权")

// shellExecuteInfo 对应 SHELLEXECUTEINFOW，布局与大小必须与 Win32 完全一致。
// fMask 是 4 字节的 ULONG，紧贴 cbSize，x64 上它与 hwnd 之间靠自然对齐补出 4 字节；
// 结尾的 hProcess 不能省：少写这一个字段，cbSize 就从 112 变成 104，系统直接拒绝
// （ERROR_ACCESS_DENIED），每个普通目标都启动不了。x64 上共 112 字节。
type shellExecuteInfo struct {
	Size       uint32
	Mask       uint32 // fMask
	Hwnd       uintptr
	Verb       *uint16
	File       *uint16
	Parameters *uint16
	Directory  *uint16
	Show       int32
	InstApp    uintptr
	IDList     uintptr
	Class      *uint16
	ClassKey   uintptr
	HotKey     uint32
	Monitor    uintptr // union hMonitor / hIcon
	Process    uintptr // hProcess
}

// shellExecute 通过 Win32 ShellExecuteExW 启动目标：自动设置工作目录并透传参数。
// 系统级错误框被抑制，失败原因以 error 返回交给前端提示。
func shellExecute(verb, target, args string) error {
	return shellExecuteShow(verb, target, args, swShowNormal)
}

// shellExecuteShow 同 shellExecute，由调用方决定新进程窗口的显示方式（启动固定用 SW_SHOWNORMAL）。
func shellExecuteShow(verb, target, args string, show int32) error {
	return shellExecuteDirectory(verb, target, args, show, "")
}

func launchInDirectory(target, args, dir string, elevated bool) error {
	verb := "open"
	if elevated {
		verb = "runas"
	}
	return shellExecuteDirectory(verb, target, args, swShowNormal, dir)
}

func shellExecuteDirectory(verb, target, args string, show int32, directory string) error {
	verbPtr, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var argsPtr *uint16
	if args != "" {
		if argsPtr, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	var directoryPtr *uint16
	// 网址、ms-settings: 这类 URI 与 shell: 虚拟路径没有「所在目录」，传目录反而会让解析走错分支。
	if !looksLikeURL(target) && !isShellVirtualPath(target) && !looksLikeURI(target) {
		if directory == "" {
			directory = filepath.Dir(target)
		}
		if directory != "." && directory != "" {
			if directoryPtr, err = windows.UTF16PtrFromString(directory); err != nil {
				return err
			}
		}
	}

	info := shellExecuteInfo{
		Mask:       seeMaskNoAsync | seeMaskNoUI,
		Verb:       verbPtr,
		File:       targetPtr,
		Parameters: argsPtr,
		Directory:  directoryPtr,
		Show:       show,
	}
	info.Size = uint32(unsafe.Sizeof(info))
	// 失败码要从这次调用的返回值里取：调用返回后再问 GetLastError，拿到的已经是别的东西。
	ok, _, callErr := shellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok != 0 {
		return nil
	}
	code, _ := callErr.(syscall.Errno)
	if code == 0 && info.InstApp != 0 && info.InstApp <= 32 {
		// 系统没给失败码时，hInstApp 里还留着一个 SE_ERR_ 小整数（2 找不到文件、5 拒绝访问……）。
		code = syscall.Errno(info.InstApp)
	}
	return describeShellFailure(verb, target, code)
}

func describeShellFailure(verb, target string, code syscall.Errno) error {
	switch code {
	case windows.ERROR_CANCELLED:
		// UAC 点「否」时 runas 返回 ERROR_CANCELLED，而不是权限错误。
		if verb == "runas" {
			return ErrLaunchCancelled
		}
		return errors.New("已取消启动")
	case windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND:
		return fmt.Errorf("找不到目标：%s", target)
	case windows.ERROR_ACCESS_DENIED, windows.ERROR_ELEVATION_REQUIRED:
		return errors.New("权限不足，无法启动该目标")
	case 0:
		// 调用失败却没留下失败码：不再报一个没意义的「系统错误 0」。
		if verb == "runas" {
			return errors.New("管理员启动失败（系统没有给出原因）")
		}
		return errors.New("启动失败（系统没有给出原因）")
	}
	if verb == "runas" {
		return fmt.Errorf("管理员启动失败（系统错误 %d）", uint32(code))
	}
	return fmt.Errorf("启动失败（系统错误 %d）", uint32(code))
}

func launchNormal(target, args string) error {
	return shellExecute("open", target, args)
}

// launchAppListEntry 启动从「应用」列表（shell:AppsFolder）扫进来的条目。
// 条目 ID 是真实文件且文件还在时直接打开文件：开始菜单里的入口被卸载程序或版本升级挪走后，
// shell:AppsFolder\… 解析不到，资源管理器会若无其事地另开一个「此电脑」或「文档」窗口。
// 应用包、网页地址这类只能交给资源管理器解析的，仍走 shell:AppsFolder。
func launchAppListEntry(target, args string) error {
	if file, ok := appListFileTarget(target); ok {
		return launchNormal(file, "")
	}
	// 入口已经不在列表里的同样拦下：交给资源管理器只会白弹一个窗口，这次落空的点击还会被记成启动。
	if id := appsFolderID(Shortcut{ExePath: target, Args: args}); id != "" && appListEntryGone(id) {
		return errors.New("应用入口已不存在，应用可能已被卸载或移走")
	}
	return exec.Command("explorer.exe", args).Start()
}

func launchElevated(target, args string) error {
	return shellExecute("runas", target, args)
}

// hideCmdWindow 隐藏后台辅助命令（如 PowerShell）的控制台黑框。
func hideCmdWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	// CREATE_NO_WINDOW 对重定向了标准流的子进程同样生效，不会多开控制台。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
