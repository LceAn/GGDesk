//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func init() {
	runCommandTarget = runCommandInConsole
}

// runCommandInConsole 开一个命令提示符窗口运行 command，见 runCommandSpec。
func runCommandInConsole(command string) error {
	path, dir, cmdline, err := runCommandSpec(command)
	if err != nil {
		return err
	}
	cmd := exec.Command(path)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline}
	return cmd.Start()
}

// runCommandSpec 算出「在命令提示符里运行一条命令」要启动什么：
//   - 程序：%SystemRoot%\System32\cmd.exe（/k：执行完留着窗口——ipconfig、ping、dir 这类命令要看输出）；
//   - 工作目录：用户目录，和「运行」框打开 cmd 时一致；
//   - 命令行：「cmd.exe /k 命令」原样拼出来，走 SysProcAttr.CmdLine 交给系统。经过 exec.Command 的参数转义，
//     命令里的引号会被按 Go 的规则加反斜杠，cmd 不认。
//
// GGDesk 自己没有控制台，cmd 会得到一个属于自己的新窗口。
func runCommandSpec(command string) (path, dir, cmdline string, err error) {
	dir, err = os.UserHomeDir()
	if err != nil || dir == "" {
		if dir, err = expandTargetPath(`%USERPROFILE%`); err != nil || dir == "" {
			dir = `C:\`
		}
	}
	path, err = expandTargetPath(system32Dir + `\cmd.exe`)
	if err != nil || path == "" || path[0] == '%' {
		path = "cmd.exe"
	}
	return path, dir, path + ` /k ` + command, nil
}
