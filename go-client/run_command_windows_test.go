//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 真的用 runCommandSpec 拼出来的命令行启动一次 cmd（隐藏窗口、把 /k 换成 /c，免得留着窗口和真的等着看输出）：
// 引号、&、空格都原样到达 cmd——走的是和「> 命令」同一条 SysProcAttr.CmdLine 的路。
func TestRunCommandCommandLineReachesCmdVerbatim(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker with spaces.txt")
	_, _, cmdline, err := runCommandSpec(`echo "a & b"> "` + marker + `" & echo second>> "` + marker + `"`)
	if err != nil {
		t.Fatal(err)
	}
	cmdline = strings.Replace(cmdline, ` /k `, ` /c `, 1)
	path, _, _, _ := runCommandSpec("x")
	cmd := exec.Command(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline, HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cmd 退出时出错：%v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("cmd 没有退出")
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("标记文件没有写出来：%v", err)
	}
	if got := strings.Join(strings.Fields(string(data)), " "); got != `"a & b" second` {
		t.Fatalf("标记文件内容 = %q，引号或 & 没有原样交给 cmd", got)
	}
}
