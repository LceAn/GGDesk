//go:build windows

package main

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"golang.org/x/sys/windows"
)

var (
	powrprof                  = windows.NewLazySystemDLL("powrprof.dll")
	procLockWorkStation       = user32.NewProc("LockWorkStation")
	procSetSuspendState       = powrprof.NewProc("SetSuspendState")
	procIsPwrSuspendAllowed   = powrprof.NewProc("IsPwrSuspendAllowed")
	procIsPwrHibernateAllowed = powrprof.NewProc("IsPwrHibernateAllowed")
	procSHEmptyRecycleBinW    = shell32.NewProc("SHEmptyRecycleBinW")
)

const (
	sherbNoConfirmation = 0x00000001 // SHERB_NOCONFIRMATION
	sherbNoProgressUI   = 0x00000002 // SHERB_NOPROGRESSUI
	sherbNoSound        = 0x00000004 // SHERB_NOSOUND

	// hresultUnexpected 是回收站本来就空着的时候 SHEmptyRecycleBinW 的返回值：没什么可清，不算失败。
	hresultUnexpected = 0x8000FFFF
)

// runSystemCommand 执行一条系统命令。包级变量是为了测试能换成记录器——这些动作里有关机，测试里不能真执行。
var runSystemCommand = func(cmd SystemCommand) error {
	switch cmd.Action {
	case "":
		target, err := expandTargetPath(cmd.Target)
		if err != nil {
			return err
		}
		show := swShowNormal
		if cmd.Hidden {
			show = swHide
		}
		return shellExecuteShow("open", target, cmd.Args, show)
	case "lock":
		// 返回时工作站还没锁上（系统随后切换到安全桌面），返回值非零表示请求已被接受。
		if ret, _, callErr := procLockWorkStation.Call(); ret == 0 {
			return fmt.Errorf("锁定失败：%v", callErr)
		}
		return nil
	case "sleep":
		return suspendSystem(false)
	case "hibernate":
		return suspendSystem(true)
	case "empty-recycle-bin":
		return emptyRecycleBin()
	case "theme-toggle", "theme-dark", "theme-light":
		return switchWindowsTheme(cmd.Action)
	}
	return fmt.Errorf("未知的系统动作：%s", cmd.Action)
}

// suspendSystem 让电脑睡眠（hibernate=false）或休眠（hibernate=true）。
// 两者都要 SeShutdownPrivilege：进程令牌里默认带着但没启用，先打开再用。
func suspendSystem(hibernate bool) error {
	verb := "睡眠"
	allowed, action := procIsPwrSuspendAllowed, procSetSuspendState
	if hibernate {
		verb, allowed = "休眠", procIsPwrHibernateAllowed
	}
	if ret, _, _ := allowed.Call(); ret == 0 {
		if hibernate {
			return errors.New("这台电脑没有启用休眠：用管理员身份运行 powercfg /hibernate on 可以开启")
		}
		return errors.New("这台电脑当前不支持睡眠")
	}
	if err := enableShutdownPrivilege(); err != nil {
		return fmt.Errorf("没有%s所需的权限：%w", verb, err)
	}
	// SetSuspendState(Hibernate, ForceCritical=false, DisableWakeEvent=false)：唤醒之后才返回。
	ret, _, _ := action.Call(boolFlag(hibernate), 0, 0)
	if ret == 0 {
		return fmt.Errorf("系统没有执行%s，可能有程序拒绝了请求", verb)
	}
	return nil
}

func boolFlag(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

// enableShutdownPrivilege 给自己打开 SeShutdownPrivilege；只影响本进程的这份令牌。
func enableShutdownPrivilege() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeShutdownPrivilege"), &luid); err != nil {
		return err
	}
	privileges := windows.Tokenprivileges{PrivilegeCount: 1}
	privileges.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil)
}

// emptyRecycleBin 清空所有磁盘上的回收站：不弹确认、不显示进度、不播放声音（界面上已经先问过用户）。
func emptyRecycleBin() error {
	var failure error
	withComShell(func() {
		ret, _, _ := procSHEmptyRecycleBinW.Call(0, 0, sherbNoConfirmation|sherbNoProgressUI|sherbNoSound)
		// HRESULT：最高位置位才是失败。
		if int32(ret) < 0 && uint32(ret) != hresultUnexpected {
			failure = fmt.Errorf("清空回收站失败（系统错误 0x%08X）", uint32(ret))
		}
	})
	return failure
}

// systemCommandIconToBase64 取一条系统命令的图标：多数命令指定了系统资源里的图标（和开始菜单用的是同一张），
// 没指定的用目标文件自己的图标；都取不到时由界面显示首字母。
func systemCommandIconToBase64(cmd SystemCommand) string {
	// 命名空间项（此电脑、回收站）这一路直接给出缩放好的 PNG。
	if cmd.Icon.kind == "shell" {
		var dataURL string
		withComShell(func() { dataURL = shellNamespaceIconToBase64(cmd.Icon.location) })
		if dataURL != "" {
			return dataURL
		}
	}
	img := systemCommandIcon(cmd)
	if img == nil {
		return ""
	}
	dataURL, err := pngDataURL(scaleIconTo(img, launcherIconSize))
	if err != nil {
		return ""
	}
	return dataURL
}

// systemCommandIcon 取图标的原图：指定的资源、开始菜单里的同名快捷方式，最后是目标文件自己的图标。
func systemCommandIcon(cmd SystemCommand) *image.RGBA {
	switch cmd.Icon.kind {
	case "res":
		return iconResourceImage(cmd.Icon.location, cmd.Icon.index)
	case "glyph":
		return commandGlyphImage(cmd.Icon.location)
	case "shortcut":
		for _, name := range strings.Split(cmd.Icon.location, ";") {
			if img := startMenuShortcutImage(name); img != nil {
				return img
			}
		}
	}
	if cmd.Target == "" {
		return nil
	}
	target, err := expandTargetPath(cmd.Target)
	if err != nil || looksLikeURI(target) {
		return nil
	}
	return fileIconImage(target)
}
