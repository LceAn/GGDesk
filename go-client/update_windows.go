//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
)

// launchUpdateInstaller 让下载好的新版本（staged，GGDeskGo.exe.new）去换掉正在运行的程序。
// 正在运行的 exe 改不了内容但可以改名：把新版本先改成 GGDeskGo.update.exe 跑起来当「安装器」，
// 带上旧程序的路径和 pid（见 runUpdateInstaller）；旧进程随后自己退出。
func launchUpdateInstaller(staged string, pid int) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("找不到自己的程序文件：%w", err)
	}
	helper := filepath.Join(filepath.Dir(self), updateInstallerName)
	_ = os.Remove(helper)
	if err := os.Rename(staged, helper); err != nil {
		return fmt.Errorf("准备安装失败：%w", err)
	}
	command := exec.Command(helper, updateInstallFlag, self, strconv.Itoa(pid))
	command.Dir = filepath.Dir(self)
	// 安装器自己就是一个没窗口的 GUI 程序，单独一组、不挂控制台。
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess}
	if err := command.Start(); err != nil {
		_ = os.Rename(helper, staged)
		return fmt.Errorf("启动安装程序失败：%w", err)
	}
	go func() { _ = command.Wait() }()
	return nil
}

// waitForProcessExit 等 pid 那个进程退出，最多等 timeout。
func waitForProcessExit(pid int, timeout time.Duration) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// 打不开它的句柄：多半是它已经退出了。
		return true
	}
	defer windows.CloseHandle(handle)
	state, err := windows.WaitForSingleObject(handle, uint32(timeout.Milliseconds()))
	return err == nil && state == windows.WAIT_OBJECT_0
}
