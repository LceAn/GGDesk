//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func writeShortcutFixture(t *testing.T, path string, content []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Steam 游戏等 .url 快捷方式的图标写在 [InternetShortcut] 里；
// 文件可能是 UTF-8、带 BOM 的 UTF-16，或安装程序按系统代码页写出的 ANSI。
func TestInternetShortcutIconSource(t *testing.T) {
	dir := t.TempDir()

	plain := writeShortcutFixture(t, filepath.Join(dir, "steam.url"), []byte(
		"[{000214A0-0000-0000-C000-000000000046}]\r\nProp3=19,0\r\n[InternetShortcut]\r\nIDList=\r\nIconIndex=0\r\nURL=steam://rungameid/3419430\r\nIconFile=D:\\Game\\steam\\steam\\games\\abc.ico\r\n"))
	if location, index := internetShortcutIconSource(plain); location != `D:\Game\steam\steam\games\abc.ico` || index != 0 {
		t.Fatalf("plain = %q #%d", location, index)
	}

	text := "[InternetShortcut]\r\nURL=https://example.com/\r\nIconFile=C:\\Icons\\web.dll\r\nIconIndex=5\r\n"
	raw := []byte{0xFF, 0xFE}
	for _, unit := range utf16.Encode([]rune(text)) {
		raw = append(raw, byte(unit), byte(unit>>8))
	}
	if location, index := internetShortcutIconSource(writeShortcutFixture(t, filepath.Join(dir, "utf16.url"), raw)); location != `C:\Icons\web.dll` || index != 5 {
		t.Fatalf("utf16 = %q #%d", location, index)
	}

	if location, index := internetShortcutIconSource(writeShortcutFixture(t, filepath.Join(dir, "bare.url"), []byte("[InternetShortcut]\r\nURL=https://example.com/\r\n"))); location != "" || index != 0 {
		t.Fatalf("没有图标文件时应返回空，得到 %q #%d", location, index)
	}

	if systemANSICodePage() == 936 {
		// "游戏" 的 GBK 编码是 D3 CE CF B7。
		gbk := writeShortcutFixture(t, filepath.Join(dir, "gbk.url"), []byte("[InternetShortcut]\r\nIconIndex=2\r\nIconFile=D:\\\xd3\xce\xcf\xb7\\a.ico\r\n"))
		if location, index := internetShortcutIconSource(gbk); location != `D:\游戏\a.ico` || index != 2 {
			t.Fatalf("gbk = %q #%d", location, index)
		}
	}

	if location, _ := internetShortcutIconSource(filepath.Join(dir, "missing.url")); location != "" {
		t.Fatalf("文件不存在时不应返回图标来源，得到 %q", location)
	}
}

// 索引要同时收录 .url（Steam 游戏、网页快捷方式），同名时 .lnk 优先，且不依赖遍历顺序。
func TestBuildStartMenuIndexPrefersLnkAndIncludesUrl(t *testing.T) {
	system, user := t.TempDir(), t.TempDir()
	writeShortcutFixture(t, filepath.Join(user, "Thing.url"), []byte("x"))
	lnk := writeShortcutFixture(t, filepath.Join(system, "Programs", "App", "Thing.lnk"), []byte("x"))
	writeShortcutFixture(t, filepath.Join(user, "Other.URL"), []byte("x"))

	index := buildStartMenuIndex([]string{filepath.Join(user), filepath.Join(system, "Programs")})
	if got := index["thing"]; got != lnk {
		t.Fatalf("同名时应取 .lnk，得到 %q", got)
	}
	if got := index["other"]; !strings.EqualFold(got, filepath.Join(user, "Other.URL")) {
		t.Fatalf(".url 也应被索引（扩展名大小写不敏感），得到 %q", got)
	}
	if _, ok := index["missing"]; ok {
		t.Fatal("不存在的名字不应出现在索引里")
	}
}
