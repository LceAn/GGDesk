package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// geometryPattern 匹配 "1120x760+100+50" 这类窗口几何写法，偏移可为负。
var geometryPattern = regexp.MustCompile(`^(\d+)x(\d+)([+-]\d+)([+-]\d+)$`)

const (
	minWindowWidth  = 760
	minWindowHeight = 560
)

func parseGeometry(value string) (width, height, x, y int, ok bool) {
	match := geometryPattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0, 0, 0, 0, false
	}
	numbers := make([]int, 4)
	for i := 0; i < 4; i++ {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return 0, 0, 0, 0, false
		}
		numbers[i] = n
	}
	return numbers[0], numbers[1], numbers[2], numbers[3], true
}

func formatGeometry(width, height, x, y int) string {
	return fmt.Sprintf("%dx%d%+d%+d", width, height, x, y)
}

// restoreWindowGeometry 恢复上次退出时的窗口大小与位置。
// 几何数据可能来自已拔掉的外接屏，因此位置必须和某块屏幕有交集才采用。
func (a *App) restoreWindowGeometry() {
	if a.ctx == nil {
		return
	}
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return
	}
	width, height, x, y, ok := parseGeometry(bundle.Settings["window_geometry"])
	if !ok || width < minWindowWidth || height < minWindowHeight || width > 10000 || height > 10000 {
		return
	}
	if screens, err := wailsruntime.ScreenGetAll(a.ctx); err == nil && len(screens) > 0 {
		visible := false
		for _, screen := range screens {
			if x < screen.Width && y < screen.Height && x+width > 0 && y+height > 0 {
				visible = true
				break
			}
		}
		if !visible {
			return
		}
	}
	wailsruntime.WindowSetSize(a.ctx, width, height)
	wailsruntime.WindowSetPosition(a.ctx, x, y)
}

// shutdown 在窗口关闭时把当前几何写回配置，只改这一项，不动规则和列表文件。
func (a *App) shutdown(ctx context.Context) {
	if ctx == nil {
		return
	}
	width, height := wailsruntime.WindowGetSize(ctx)
	x, y := wailsruntime.WindowGetPosition(ctx)
	if width < minWindowWidth || height < minWindowHeight {
		return
	}
	a.saveSettingValue("window_geometry", formatGeometry(width, height, x, y))
}

func (a *App) saveSettingValue(key, value string) {
	ini, err := loadINI(configFilePath())
	if err != nil || ini == nil {
		ini = map[string]map[string]string{}
	}
	if ini["Settings"] == nil {
		ini["Settings"] = map[string]string{}
	}
	ini["Settings"][key] = value
	if err := os.MkdirAll(configDir(), 0755); err != nil {
		return
	}
	_ = saveINI(configFilePath(), ini)
}
