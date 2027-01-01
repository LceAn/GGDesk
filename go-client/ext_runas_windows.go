package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	runAsBinaryType = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetBinaryTypeW")
	errRunAsTarget  = errors.New("仅支持本机磁盘上的独立 .exe 程序")
	errRunAsCancel  = errors.New("已取消以其他用户身份运行")
)

// 只使用已解析的程序路径，不跟随 .lnk，也不让 Shell 解析协议、文件关联或命令行。
func runAsUserSpec(s Shortcut) (shellExecuteInfo, error) {
	switch s.SourceType {
	case "", "custom", "start_menu", "desktop", "desktop_link", "desktop_file", "manual", "file", "exe":
	default:
		return shellExecuteInfo{}, errRunAsTarget
	}
	path := filepath.FromSlash(s.ExePath)
	if !utf8.ValidString(path) || len(path) < 4 || path[1:3] != ":\\" ||
		!(path[0] >= 'A' && path[0] <= 'Z' || path[0] >= 'a' && path[0] <= 'z') ||
		!filepath.IsLocal(path[3:]) || filepath.Clean(path) != path ||
		strings.ContainsAny(path[3:], `":*?<>|`) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return shellExecuteInfo{}, errRunAsTarget
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") ||
			strings.IndexFunc(part, unicode.IsControl) >= 0 || strings.ContainsAny(part, "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069") {
			return shellExecuteInfo{}, errRunAsTarget
		}
	}
	switch strings.ToLower(filepath.Base(path)) {
	case ".exe", "cmd.exe", "powershell.exe", "powershell_ise.exe", "pwsh.exe", "wt.exe", "conhost.exe",
		"wscript.exe", "cscript.exe", "mshta.exe", "rundll32.exe", "regsvr32.exe", "msiexec.exe",
		"explorer.exe", "control.exe", "mmc.exe", "runas.exe", "wsl.exe", "bash.exe", "sh.exe",
		"shutdown.exe", "reg.exe", "schtasks.exe", "sc.exe", "diskpart.exe", "format.exe":
		return shellExecuteInfo{}, errors.New("该系统工具或命令宿主不支持以其他用户身份运行")
	}
	args := strings.TrimSpace(s.Args)
	first := strings.TrimLeft(args, `"`)
	if !utf8.ValidString(s.Args) || strings.ContainsAny(s.Args, "\x00\r\n") ||
		isShellVirtualPath(first) || strings.HasPrefix(first, "::") {
		return shellExecuteInfo{}, errors.New("程序参数无效")
	}
	file, err := windows.UTF16FromString(path)
	if err != nil {
		return shellExecuteInfo{}, errRunAsTarget
	}
	params, err := windows.UTF16FromString(args)
	// 两个 UTF-16 数组均已含结尾 0；另计程序名引号和间隔，整个命令行只需一个 0。
	if err != nil || len(file)+len(params)+2 > 32767 {
		return shellExecuteInfo{}, errors.New("程序路径或参数过长")
	}
	// 不拆分或重新拼接参数，保留引号、空参数和反斜杠；不设置环境变量展开标记。
	var info shellExecuteInfo
	info.Size = uint32(unsafe.Sizeof(info))
	info.Mask = seeMaskNoAsync | seeMaskNoUI
	info.Show = swShowNormal
	info.Verb, _ = windows.UTF16PtrFromString("runasuser")
	info.File = &file[0]
	info.Directory, _ = windows.UTF16PtrFromString(filepath.Dir(path))
	if args != "" {
		info.Parameters = &params[0]
	}
	return info, nil
}

func launchLocalAsUser(s Shortcut) error {
	info, err := runAsUserSpec(s)
	if err != nil {
		return err
	}
	return withRunAsProgram(info.File, func() error {
		err := errors.New("初始化 Windows Shell 失败")
		withComShell(func() {
			if hwnd := findGGDeskWindow(); hwnd != 0 && windowProcessID(hwnd) == windows.GetCurrentProcessId() {
				info.Hwnd = hwnd
			}
			ok, _, lastErr := shellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
			err = runAsUserResult(ok, info.InstApp, lastErr)
		})
		return err
	})
}

// 先检查盘符，再逐级以 OPEN_REPARSE_POINT 打开，不沿目录联接访问网络目标。
// 句柄持有至 Shell 返回，校验期间禁止删除/替换程序及其上级目录。
func withRunAsProgram(file *uint16, launch func() error) error {
	path := windows.UTF16PtrToString(file)
	root, _ := windows.UTF16PtrFromString(path[:3])
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE:
	default:
		return errRunAsTarget
	}
	prefix := path[:3]
	for _, part := range strings.Split(path[3:], `\`) {
		prefix = filepath.Join(prefix, part)
		last := prefix == path
		share := uint32(windows.FILE_SHARE_READ)
		if !last {
			share |= windows.FILE_SHARE_WRITE
		}
		name, _ := windows.UTF16PtrFromString(prefix)
		h, err := windows.CreateFile(name, windows.GENERIC_READ,
			share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			return fmt.Errorf("无法访问本机程序路径：%w", err)
		}
		defer windows.CloseHandle(h)
		var data windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(h, &data); err != nil {
			return fmt.Errorf("检查程序路径失败：%w", err)
		}
		if data.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) != 0 ||
			(data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) == last {
			return errRunAsTarget
		}
		if last {
			// 拒绝 DOS 短名等别名，不能通过别名绕过对程序名的检查。
			buf := make([]uint16, len(path)+5)
			n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
			if err != nil || n >= uint32(len(buf)) || !strings.EqualFold(windows.UTF16ToString(buf[:n]), `\\?\`+path) {
				return errRunAsTarget
			}
		}
	}
	var kind uint32
	ok, _, _ := runAsBinaryType.Call(uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(&kind)))
	if ok == 0 || (kind != 0 && kind != 6) { // SCS_32BIT_BINARY / SCS_64BIT_BINARY
		return errors.New("目标不是有效的 Windows 可执行程序")
	}
	return launch()
}

func runAsUserResult(ok, inst uintptr, lastErr error) error {
	if ok != 0 {
		return nil
	}
	code, _ := lastErr.(syscall.Errno)
	if code == 0 && inst > 0 && inst <= 32 {
		code = syscall.Errno(inst)
	}
	switch code {
	case windows.ERROR_CANCELLED, windows.ERROR_OPERATION_ABORTED, windows.ERROR_REQUEST_ABORTED:
		return errRunAsCancel
	case windows.ERROR_LOGON_FAILURE:
		return errors.New("Windows 登录验证失败")
	case windows.ERROR_NO_ASSOCIATION, 31: // SE_ERR_NOASSOC
		return errors.New("当前系统不支持以其他用户身份运行此程序")
	case 0:
		return errors.New("Windows 未能以其他用户身份运行此程序")
	}
	return fmt.Errorf("以其他用户身份运行失败：%w", code)
}
