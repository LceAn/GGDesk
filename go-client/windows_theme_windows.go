//go:build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// 深色 / 浅色模式记在注册表里（HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize）：
// AppsUseLightTheme 管应用，SystemUsesLightTheme 管任务栏、开始菜单这些系统界面，1 是浅色、0 是深色。
// 「设置 → 个性化 → 颜色」改的就是这两个值；改完要广播 WM_SETTINGCHANGE("ImmersiveColorSet")，各程序才会跟着换。
// 注册表里没有这两个值时按浅色算（系统的默认值）。

const (
	themeAppsValue    = "AppsUseLightTheme"
	themeSystemValue  = "SystemUsesLightTheme"
	immersiveColorSet = "ImmersiveColorSet"
	wmSettingChange   = 0x001A
	hwndBroadcast     = 0xFFFF
)

// personalizeKeyPath 做成变量：测试把它指到自己建的一个临时键上，不碰用户真实的深浅色设置。
var personalizeKeyPath = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// 读、写、广播分开成包级变量：测试里换成假的注册表。
var (
	readThemeValue  = readPersonalizeValue
	writeThemeValue = writePersonalizeValue
	broadcastTheme  = broadcastImmersiveColorSet
)

// switchWindowsTheme 执行深浅色命令。theme-dark / theme-light 换到指定的那一边（已经是对的就什么也不做）；
// theme-toggle 在两边都是深色时换成浅色，其余情况换到深色（应用和系统一深一浅的中间状态，一律收进深色）。
func switchWindowsTheme(action string) error {
	apps, err := readThemeValue(themeAppsValue)
	if err != nil {
		return fmt.Errorf("读取当前的深浅色设置失败：%w", err)
	}
	system, err := readThemeValue(themeSystemValue)
	if err != nil {
		return fmt.Errorf("读取当前的深浅色设置失败：%w", err)
	}
	const dark, light = uint32(0), uint32(1)
	target := dark
	switch action {
	case "theme-light":
		target = light
	case "theme-toggle":
		if apps == dark && system == dark {
			target = light
		}
	}
	changed := false
	for _, item := range []struct {
		name  string
		value uint32
	}{{themeAppsValue, apps}, {themeSystemValue, system}} {
		if item.value == target {
			continue
		}
		if err := writeThemeValue(item.name, target); err != nil {
			return fmt.Errorf("写入深浅色设置失败：%w", err)
		}
		changed = true
	}
	if changed {
		broadcastTheme()
	}
	return nil
}

// readPersonalizeValue 读一个深浅色值：1 浅色、0 深色。键或值还不存在时按浅色算。
func readPersonalizeValue(name string) (uint32, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, personalizeKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 1, nil
		}
		return 0, err
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return 1, nil
		}
		return 0, err
	}
	if value != 0 {
		return 1, nil
	}
	return 0, nil
}

// writePersonalizeValue 写一个深浅色值；键还不存在时建出来。
func writePersonalizeValue(name string, value uint32) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, personalizeKeyPath, registry.SET_VALUE)
	if err != nil {
		if !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		if key, _, err = registry.CreateKey(registry.CURRENT_USER, personalizeKeyPath, registry.SET_VALUE); err != nil {
			return err
		}
	}
	defer key.Close()
	return key.SetDWordValue(name, value)
}

// broadcastImmersiveColorSet 通知所有顶层窗口「颜色设置变了」。卡住的窗口跳过不等。
func broadcastImmersiveColorSet() {
	text, err := syscall.UTF16PtrFromString(immersiveColorSet)
	if err != nil {
		return
	}
	procSendMessageTimeoutW.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(text)),
		smtoAbortIfHung, uintptr((2*time.Second)/time.Millisecond), 0)
}
