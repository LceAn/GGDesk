//go:build windows

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestUpdateInstallerChild 是下面几个测试起的子进程：它假装自己是「安装器」（一份改了名的新版本），
// 走一遍安装器的流程，把退出码交回去。重新启动新版本那一步换成写一个记号文件——不真的启动程序。
//
// 环境变量 GGDESK_INSTALLER_CHILD 的格式：<旧程序路径>|<旧进程 pid>|<记号文件>|<restart: ok / fail>|<等多久>
func TestUpdateInstallerChild(t *testing.T) {
	spec := os.Getenv("GGDESK_INSTALLER_CHILD")
	if spec == "" {
		t.Skip("只在 TestRunUpdateInstaller* 起的子进程里运行")
	}
	parts := strings.Split(spec, "|")
	if len(parts) != 5 {
		os.Exit(9)
	}
	wait, err := time.ParseDuration(parts[4])
	if err != nil {
		os.Exit(9)
	}
	relaunchAfterUpdate = func(target string) error {
		if parts[3] == "fail" {
			return errors.New("启动不了")
		}
		return os.WriteFile(parts[2], []byte(target), 0644)
	}
	os.Exit(runUpdateInstallerWithWait(parts[0], parts[1], wait))
}

// runInstallerChild 把测试程序自己拷一份到 sandbox 里当成新版本（GGDeskGo.update.exe），让它在子进程里走安装流程。
// 返回子进程的退出码（也就是安装器的退出码）。
func runInstallerChild(t *testing.T, dir, pidText, restart string, wait time.Duration) (int, string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, updateInstallerName)
	if err := copyUpdateFile(self, helper); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "GGDeskGo.exe")
	marker := filepath.Join(dir, "relaunch-marker.txt")
	command := exec.Command(helper, "-test.run=^TestUpdateInstallerChild$", "-test.count=1")
	command.Dir = dir
	command.Env = append(os.Environ(), "GGDESK_INSTALLER_CHILD="+strings.Join([]string{target, pidText, marker, restart, wait.String()}, "|"))
	output, err := command.CombinedOutput()
	if err != nil && command.ProcessState == nil {
		t.Fatalf("安装器没跑起来：%v\n%s", err, output)
	}
	markerText, _ := os.ReadFile(marker)
	return command.ProcessState.ExitCode(), string(markerText)
}

func copyUpdateFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

// deadProcessPID 起一个马上退出的进程，返回它的 pid：安装器等它退出时它已经不在了。
func deadProcessPID(t *testing.T) string {
	t.Helper()
	command := exec.Command("cmd", "/c", "exit")
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(command.Process.Pid)
}

// 安装器走通：旧进程已经退出 → 旧程序改成 GGDeskGo.exe.old，新版本把自己改成 GGDeskGo.exe，再「启动」它。
func TestRunUpdateInstallerSwapsExecutable(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "GGDeskGo.exe")
	old := strings.Repeat("OLD PROGRAM ", 100)
	if err := os.WriteFile(target, []byte(old), 0755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	selfInfo, _ := os.Stat(self)

	code, marker := runInstallerChild(t, dir, deadProcessPID(t), "ok", 5*time.Second)
	if code != 0 {
		t.Fatalf("安装器的退出码是 %d，应为 0", code)
	}
	if data, err := os.ReadFile(target); err != nil || int64(len(data)) != selfInfo.Size() {
		t.Errorf("换上去的程序不对：%v，大小 %d，应为 %d", err, len(data), selfInfo.Size())
	}
	if data, err := os.ReadFile(target + updateBackupSuffix); err != nil || string(data) != old {
		t.Errorf("旧程序没有改名留着：%v", err)
	}
	if marker != target {
		t.Errorf("没有去启动新程序：记号里是 %q", marker)
	}
	for _, leftover := range []string{updateInstallerName, "GGDeskGo.exe.install.log"} {
		if _, err := os.Stat(filepath.Join(dir, leftover)); !os.IsNotExist(err) {
			t.Errorf("装完之后 %s 不该留着", leftover)
		}
	}
}

// 新程序启动不了：把旧程序改回去，旧的那份原样留着。
func TestRunUpdateInstallerKeepsOldWhenRelaunchFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "GGDeskGo.exe")
	old := strings.Repeat("OLD PROGRAM ", 100)
	if err := os.WriteFile(target, []byte(old), 0755); err != nil {
		t.Fatal(err)
	}
	code, _ := runInstallerChild(t, dir, deadProcessPID(t), "fail", 5*time.Second)
	if code != 6 {
		t.Fatalf("安装器的退出码是 %d，应为 6", code)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != old {
		t.Errorf("换不上去时旧程序应当原样留着：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, updateInstallerName)); err != nil {
		t.Errorf("新版本应当还在（改回了安装器的名字）：%v", err)
	}
	log, err := os.ReadFile(target + ".install.log")
	if err != nil || !strings.Contains(string(log), "启动不了") {
		t.Errorf("出错的经过应当记在 install.log 里：%v %q", err, log)
	}
	if _, err := os.Stat(filepath.Join(dir, "relaunch-marker.txt")); !os.IsNotExist(err) {
		t.Errorf("不该有「启动了新程序」的记号")
	}
}

// 旧进程一直不退出：等多久都不换，什么文件都不动。
func TestRunUpdateInstallerGivesUpWhileOldProcessRuns(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "GGDeskGo.exe")
	old := strings.Repeat("OLD PROGRAM ", 100)
	if err := os.WriteFile(target, []byte(old), 0755); err != nil {
		t.Fatal(err)
	}
	// 旧进程就用这个测试进程自己：它当然不会退出。
	code, _ := runInstallerChild(t, dir, strconv.Itoa(os.Getpid()), "ok", 300*time.Millisecond)
	if code != 3 {
		t.Fatalf("安装器的退出码是 %d，应为 3", code)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != old {
		t.Errorf("旧进程没退出时不该动旧程序：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, updateBackupSuffix)); !os.IsNotExist(err) {
		t.Errorf("不该有 GGDeskGo.exe.old")
	}
	if _, err := os.Stat(filepath.Join(dir, updateInstallerName)); err != nil {
		t.Errorf("安装器自己应当还在：%v", err)
	}
}

func TestWaitForProcessExit(t *testing.T) {
	if waitForProcessExit(os.Getpid(), 100*time.Millisecond) {
		t.Errorf("进程还活着（就是这个测试进程），不该说它退出了")
	}
	if !waitForProcessExit(0, time.Second) {
		t.Errorf("pid 0 等于没有这个进程，应当直接算退出了")
	}
	if !waitForProcessExit(-1, time.Second) {
		t.Errorf("不合法的 pid 应当直接算退出了")
	}
}
