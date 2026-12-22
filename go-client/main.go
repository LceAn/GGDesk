//go:build !bindings

package main

import (
	"embed"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 自动更新带出来的两种特殊启动，要在单实例检查之前认出来。
	// 新版本当「安装器」时（--ggdesk-install）：换好文件、启动新版本，然后这个进程就结束。
	if len(os.Args) == 4 && os.Args[1] == updateInstallFlag {
		os.Exit(runUpdateInstaller(os.Args[2], os.Args[3]))
	}
	// 换好文件之后被启动的新版本（--ggdesk-cleanup）：照常运行，启动完成后清掉旧程序。
	justUpdated := len(os.Args) == 2 && os.Args[1] == updateCleanupFlag

	// 单实例：已经有一个窗口在跑时，把它叫到前台然后退出，
	// 避免出现两个窗口抢同一个全局热键。
	if !ensureSingleInstance() {
		return
	}

	// 生产环境没有控制台，日志双写到 data/logs 便于排障。
	setupFileLogging()
	// 上次没装完的半成品。
	removeStaleUpdateFiles()

	// Create an instance of the app structure
	app := NewApp()
	app.justUpdated = justUpdated

	// 开发辅助：设置 GGDESK_ASSETS_DIR（指向 frontend/dist）时直接从磁盘读前端产物，
	// 调样式只需重新打开程序，不必重新构建；不设置时与从前一样读内嵌资源。
	assetServer := &assetserver.Options{Assets: assets}
	if dir := strings.TrimSpace(os.Getenv("GGDESK_ASSETS_DIR")); dir != "" {
		assetServer = &assetserver.Options{Handler: http.FileServer(http.Dir(dir))}
	}

	// Create application with options
	err := wails.Run(&options.App{
		Title:       "GGDesk",
		Width:       1120,
		Height:      760,
		MinWidth:    760,
		MinHeight:   560,
		AssetServer: assetServer,
		// 无边框 + 透明背景：由前端绘制自定义标题栏，Acrylic 提供系统级玻璃采样。
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		// 配合「开机自启」使用：自启时只在后台待命，热键唤出。
		StartHidden: readStartMinimized(),
		OnStartup:   app.startup,
		// 页面导航完成后把键盘焦点交给 WebView2：Wails 自己的转发在首次启动时会落空。
		OnDomReady: app.domReady,
		// 窗口几何要趁窗口还在时保存，OnShutdown 在窗口销毁之后才调用。
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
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
	// 清理（几何、热键、数据库）到这里已全部完成，直接结束进程。
	terminateProcessNow()
}
