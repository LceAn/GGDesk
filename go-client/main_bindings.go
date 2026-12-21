//go:build bindings

package main

import (
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
)

// `wails build` 生成前端绑定（frontend/wailsjs）时，会用 bindings 标签把本程序再编译一份并运行它：
// Wails 在这种构建里只导出绑定文件就退出。这里给它单独一个入口，不走真正的启动流程——
// 那里有单实例检查（已经开着 GGDesk 时它把窗口叫到前台然后直接退出，新加的绑定就没有生成，
// 前端构建随即因为缺少导出而失败），还有日志文件和配置读取。
// main.go 不参与这种构建，所以生成绑定也不依赖 frontend/dist 里有没有东西。
func main() {
	if err := wails.Run(&options.App{Bind: []interface{}{NewApp()}}); err != nil {
		println("Error:", err.Error())
	}
}
