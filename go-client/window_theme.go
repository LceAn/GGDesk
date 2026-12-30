package main

import (
	"context"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// applyWindowTheme 启动时让系统级的窗口材质（Acrylic 底色）跟上保存的外观设置。
func (a *App) applyWindowTheme() {
	bundle, err := a.GetSettingsBundle()
	if err != nil {
		return
	}
	setWindowTheme(a.ctx, bundle.Settings["theme"])
}

// SetWindowTheme 前端切换深浅色时同步窗口材质：light / dark / system。
// 系统是浅色而应用切到深色时，玻璃底否则会是一片发白的模糊。
func (a *App) SetWindowTheme(mode string) {
	setWindowTheme(a.ctx, mode)
	a.onWindowThemeApplied()
}

func setWindowTheme(ctx context.Context, mode string) {
	if ctx == nil {
		return
	}
	switch mode {
	case "dark":
		wailsruntime.WindowSetDarkTheme(ctx)
	case "light":
		wailsruntime.WindowSetLightTheme(ctx)
	default:
		wailsruntime.WindowSetSystemDefaultTheme(ctx)
	}
}
