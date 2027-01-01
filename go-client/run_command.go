package main

import (
	"errors"
	"strings"
)

// maxRunCommandLength 限制「> 命令」的长度：命令提示符一行最多 8191 个字符，太长的多半是误粘贴。
const maxRunCommandLength = 2000

// runCommandTarget 真正打开命令提示符去运行一条命令（分平台）。包级变量是为了测试能换成记录器：
// 启动类测试不该真的弹出命令行窗口，更不该真的执行命令。
var runCommandTarget = func(command string) error {
	return errors.New("这个平台不支持运行命令")
}

// RunCommand 在命令提示符里运行一条命令：搜索框里以 > 开头的内容（PowerToys Run、Listary 的写法）。
// 窗口运行完不关：ipconfig、ping、dir 这类命令要看输出，关掉窗口就什么都没有了。
// 这是用户自己在搜索框里敲的命令，原样交给 cmd，不做任何过滤。
func (a *App) RunCommand(command string) error {
	if !a.pluginActive("ggdesk.command") {
		return errPluginInactive
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return errors.New("命令不能为空")
	}
	if len(command) > maxRunCommandLength {
		return errors.New("命令太长")
	}
	return runCommandTarget(command)
}
