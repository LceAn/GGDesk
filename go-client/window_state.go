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
// 几何数据可能来自已拔掉的外接屏，因此位置必须和虚拟桌面（所有屏幕的并集）
// 有交集才采用；副屏常在主屏左侧（负坐标），不能用"坐标非负"来判断。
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
	if vx, vy, vw, vh, known := virtualScreenBounds(); known {
		intersects := x < vx+vw && y < vy+vh && x+width > vx && y+height > vy
		if !intersects {
			return
		}
		// 有交集还不够：分辨率变小或窗口被拖出边缘时，底部/右侧可能落到屏幕外，
		// 这里把窗口整体夹回虚拟桌面内。
		width, height, x, y = clampToVirtualScreen(width, height, x, y, vx, vy, vw, vh)
	}
	wailsruntime.WindowSetSize(a.ctx, width, height)
	wailsruntime.WindowSetPosition(a.ctx, x, y)
}

// clampToVirtualScreen 保证窗口完整落在虚拟桌面矩形内。
// 窗口比屏幕还大时先缩到屏幕尺寸，再对齐左上角。
func clampToVirtualScreen(width, height, x, y, vx, vy, vw, vh int) (int, int, int, int) {
	if vw <= 0 || vh <= 0 {
		return width, height, x, y
	}
	if width > vw {
		width = vw
	}
	if height > vh {
		height = vh
	}
	if x < vx {
		x = vx
	}
	if y < vy {
		y = vy
	}
	if x+width > vx+vw {
		x = vx + vw - width
	}
	if y+height > vy+vh {
		y = vy + vh - height
	}
	return width, height, x, y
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
