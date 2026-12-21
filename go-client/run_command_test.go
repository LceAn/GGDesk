package main

import (
	"errors"
	"strings"
	"testing"
)

// 「> 命令」：命令原样交给负责开窗口的那一层，首尾空白去掉；空的、太长的、那一层报的错都带回去。
func TestRunCommandHandsCommandToTheConsole(t *testing.T) {
	var commands []string
	original := runCommandTarget
	runCommandTarget = func(command string) error {
		commands = append(commands, command)
		return nil
	}
	t.Cleanup(func() { runCommandTarget = original })
	app := &App{}

	for _, blank := range []string{"", "   ", "\t\n"} {
		if err := app.RunCommand(blank); err == nil || err.Error() != "命令不能为空" {
			t.Fatalf("RunCommand(%q) = %v, want 「命令不能为空」", blank, err)
		}
	}
	if err := app.RunCommand(`  echo "hi there" & dir  `); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	// 引号和 & 原样保留，不做任何转义或过滤——这是用户自己敲的命令。
	if len(commands) != 1 || commands[0] != `echo "hi there" & dir` {
		t.Fatalf("commands = %q", commands)
	}
	if err := app.RunCommand(strings.Repeat("a", maxRunCommandLength+1)); err == nil || err.Error() != "命令太长" {
		t.Fatalf("too long: %v", err)
	}
	if len(commands) != 1 {
		t.Fatalf("超长的命令不该交给命令行：%q", commands)
	}

	runCommandTarget = func(string) error { return errors.New("系统找不到 cmd.exe") }
	if err := app.RunCommand("dir"); err == nil || err.Error() != "系统找不到 cmd.exe" {
		t.Fatalf("失败原因应当原样带回：%v", err)
	}
}
