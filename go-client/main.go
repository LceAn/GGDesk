package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 单实例：已经有一个窗口在跑时，把它叫到前台然后退出，
	// 避免出现两个窗口抢同一个全局热键。
	if !ensureSingleInstance() {
		return
	}

	// 生产环境没有控制台，日志双写到 data/logs 便于排障。
	setupFileLogging()

	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:     "GGDesk",
		Width:     1120,
		Height:    760,
		MinWidth:  760,
		MinHeight: 560,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// 无边框 + 透明背景：由前端绘制自定义标题栏，Acrylic 提供系统级玻璃采样。
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		// 配合「开机自启」使用：自启时只在后台待命，热键唤出。
		StartHidden: readStartMinimized(),
		OnStartup:   app.startup,
		OnShutdown:  app.shutdown,
		// 拖 exe/lnk 进窗口即可入库；禁用 webview 默认行为防止拖入的文件被打开。
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
			CSSDropProperty:    "--wails-drop-target",
		},
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.Acrylic,
			Theme:                windows.SystemDefault,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
