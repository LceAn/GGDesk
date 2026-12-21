//go:build windows

package main

import (
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const codePageANSI = 0

var (
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
	procGetACP              = kernel32.NewProc("GetACP")
)

// internetShortcutIconSource 读 .url 快捷方式里 [InternetShortcut] 的图标来源：「图标文件, 序号」。
// Steam 游戏、网页快捷方式都是这种文件；没写 IconFile 时返回空，调用方自行退回 .url 自身的图标。
func internetShortcutIconSource(urlFile string) (location string, index int) {
	raw, err := os.ReadFile(urlFile)
	if err != nil {
		return "", 0
	}
	inSection := false
	for _, line := range strings.Split(decodeLocalText(raw), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "["):
			inSection = strings.EqualFold(line, "[InternetShortcut]")
		case !inSection:
		case strings.HasPrefix(strings.ToLower(line), "iconfile="):
			location = strings.TrimSpace(line[len("iconfile="):])
		case strings.HasPrefix(strings.ToLower(line), "iconindex="):
			index, _ = strconv.Atoi(strings.TrimSpace(line[len("iconindex="):]))
		}
	}
	return location, index
}

// decodeLocalText 把 .url 这类小文件的字节解码成字符串：带 BOM 的 UTF-16 按 UTF-16 解，
// 确实是 UTF-8 的按 UTF-8 解，其余交给系统 ANSI 代码页（中文系统即 GBK）——
// 这类文件通常由安装程序按系统代码页写出，不能假设它是 UTF-8。
func decodeLocalText(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		units := make([]uint16, 0, len(raw)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			units = append(units, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		return string(utf16.Decode(units))
	}
	if utf8.Valid(raw) {
		return strings.TrimPrefix(string(raw), "\ufeff")
	}
	return ansiText(raw)
}

// ansiText 按系统 ANSI 代码页把字节解码成字符串；解码失败时返回空串。
func ansiText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	needed, _, _ := procMultiByteToWideChar.Call(codePageANSI, 0, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), 0, 0)
	if needed == 0 {
		return ""
	}
	buffer := make([]uint16, needed)
	written, _, _ := procMultiByteToWideChar.Call(codePageANSI, 0, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if written == 0 {
		return ""
	}
	return windows.UTF16ToString(buffer[:written])
}

// systemANSICodePage 返回系统 ANSI 代码页（简体中文为 936），测试据此决定是否校验 GBK 解码。
func systemANSICodePage() uint32 {
	codePage, _, _ := procGetACP.Call()
	return uint32(codePage)
}
