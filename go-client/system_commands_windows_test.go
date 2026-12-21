//go:build windows

package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// 命令库里的路径都是手写的：拼错一个字母，点下去就是「找不到目标」。逐条确认文件真的在。
func TestSystemCommandTargetsExist(t *testing.T) {
	for _, cmd := range systemCommandLibrary {
		if cmd.Action != "" || cmd.Target == "" || looksLikeURI(cmd.Target) {
			continue
		}
		path, err := expandTargetPath(cmd.Target)
		if err != nil {
			t.Fatalf("%s：%v", cmd.ID, err)
		}
		if !fileExists(path) {
			if cmd.Optional != "" {
				continue // 标了 Optional 的（本地安全策略只在专业版有）由 availableSystemCommands 过滤。
			}
			t.Errorf("%s 的目标不存在：%s", cmd.ID, path)
		}
	}
}

// 每条命令都要有图标，而且图标里得真的有东西：资源图标要真的取得到，Shell 命名空间项和目标文件的图标也一样。
// 「取到了但几乎全是透明像素」不算有——第一版里「游戏」「激活」两条挂的就是 imageres.dll 的空图标组。
func TestEverySystemCommandHasAnIcon(t *testing.T) {
	for _, cmd := range availableSystemCommands() {
		dataURL := systemCommandIconToBase64(cmd)
		if !strings.HasPrefix(dataURL, "data:image/png;base64,") {
			t.Errorf("%s（%s，图标 %s %s %d）取不到图标", cmd.ID, cmd.Name, cmd.Icon.kind, cmd.Icon.location, cmd.Icon.index)
			continue
		}
		if share := opaqueShare(decodeIconDataURL(t, dataURL)); share < 0.01 {
			t.Errorf("%s（%s，图标 %s %s %d）的图标只有 %.2f%% 不透明像素", cmd.ID, cmd.Name, cmd.Icon.kind, cmd.Icon.location, cmd.Icon.index, share*100)
		}
	}
}

// 图标取不到时界面显示首字母，不能崩；没有目标也没有图标的命令返回空。
func TestSystemCommandIconToleratesMissingSources(t *testing.T) {
	if got := systemCommandIconToBase64(SystemCommand{ID: "x", Icon: resIcon(`C:\nowhere\nope.dll`, 3), Target: `C:\nowhere\nope.exe`}); got != "" {
		t.Fatalf("got %.40q, want empty", got)
	}
	if got := systemCommandIconToBase64(SystemCommand{ID: "x", Action: "lock"}); got != "" {
		t.Fatalf("got %.40q, want empty", got)
	}
}

// 真正动手的几条（关机、睡眠、清空回收站）在测试里永远不执行；这里只确认「打开目标」这条最普通的路走得通：
// 隐藏窗口启动 cmd，写出一个标记文件。
func TestRunSystemCommandOpensTargetHidden(t *testing.T) {
	marker := t.TempDir() + "\\marker.txt"
	cmd := SystemCommand{ID: "helper", Target: system32Dir + `\cmd.exe`, Args: `/c echo ok> "` + marker + `"`, Hidden: true}
	if err := runSystemCommand(cmd); err != nil {
		t.Fatal(err)
	}
	// cmd 先建出空文件再写内容：等到内容齐了才算数。
	for deadline := time.Now().Add(10 * time.Second); ; {
		if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) == "ok" {
			break
		}
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(marker)
			t.Fatalf("隐藏启动的命令没有写出标记文件（内容 %q）", data)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := runSystemCommand(SystemCommand{ID: "x", Target: `c:\no\such\dir\missing.exe`}); err == nil {
		t.Fatal("不存在的目标应当报错")
	}
	if err := runSystemCommand(SystemCommand{ID: "x", Action: "explode"}); err == nil {
		t.Fatal("未知的原生动作应当报错")
	}
}

// enableShutdownPrivilege 只动自己进程的令牌：能成功，重复调用也无害。
func TestEnableShutdownPrivilege(t *testing.T) {
	for i := 0; i < 2; i++ {
		if err := enableShutdownPrivilege(); err != nil {
			t.Fatalf("第 %d 次：%v", i+1, err)
		}
	}
}
