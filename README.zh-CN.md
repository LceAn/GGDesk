<p align="center">
  <img src="go-client/build/appicon.png" width="128" height="128" alt="GGDesk">
</p>
<h1 align="center">GGDesk</h1>
<p align="center">
  <strong>按下快捷键，打开应用、切换窗口，或在桌面上查看待办。</strong><br>
  Windows 10 / 11 x64 · 免安装 · 简体中文 / English
</p>
<p align="center">
  <a href="https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64-setup.exe"><strong>下载 v2.0.1 安装包</strong></a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64.zip">便携版 ZIP</a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/latest/download/GGDeskGo.exe">单文件 EXE</a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/tag/v2.0.1">发行说明与校验值</a> ·
  <a href="README.md">English</a>
</p>

![GGDesk 启动页，使用潮汐主题、顶部分类和 Windows 原生图标](go-client/launcher-preview.png)

GGDesk 把开始菜单、桌面和自选文件夹里的程序收进一个启动页。按 `Ctrl+Alt+K` 就能搜索，应用名、别名、拼音和首字母都能用。比如搜索「记事本」可以输入 `jsb`，按回车启动。

## 第一次使用

1. **安装并启动**。运行 [Windows x64 安装包](https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64-setup.exe)，从开始菜单打开 GGDesk。无需安装时，将 [便携版 ZIP](https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64.zip) 解压到空目录，双击 `GGDeskGo.exe`。两种方式都需要 [Microsoft Edge WebView2 运行时](https://developer.microsoft.com/microsoft-edge/webview2/)。
2. **添加程序**。点左上角齿轮，进入 **扫描程序**。选择来源，扫描后勾选要保留的项目，点 **加入启动页**。也可以把 `.exe` 或 `.lnk` 直接拖到窗口。
3. **试用热键**。按 `Ctrl+Alt+G` 唤出面板，`Ctrl+Alt+H` 隐藏。窗口内按 `Ctrl+K` 或 `/` 搜索，用方向键选择，按 `Enter` 打开。按 `F1` 查看帮助。

**便携版与单文件版升级**　从托盘退出，备份 `data` 和 `config`，只替换 [GGDeskGo.exe](https://github.com/LceAn/GGDesk/releases/latest/download/GGDeskGo.exe)。便携包内的空配置会覆盖同名文件，请把它解压到新目录。

## 在搜索框里试试

| 输入 | 会发生什么 |
| --- | --- |
| `@ explorer` | 列出匹配的窗口，回车切换 |
| `? 项目计划` | 通过本机正在运行的 Everything 查找文件 |
| `12*34` 或 `10km to mi` | 计算或换算，回车复制结果 |
| `! 音量` 或 `vol +5` | 打开音量页面，或确认后把音量调高 5 个百分点 |
| `# 设计` 或 `: 项目` | 查找导入的书签或标记过的快捷方式，需启用相应插件 |

## 把常用的工具放到手边

- **启动页**可选顶部菜单、左侧菜单或极简面板。右键快捷方式能设置别名、热键和工作目录。智能排序根据本机启动次数和最近使用时间排列，同一搜索中先看名称与别名的匹配程度。
- **首页主题**可直接选择清透玻璃、饱满毛玻璃和流光玻璃。搭配「原生玻璃」可透出桌面，无需壁纸。**常规 → 外观 → 显示 GGDesk Logo** 控制三种布局的标志。
- **桌面格子与小组件**能显示最近使用、置顶应用、文档、时钟、日历、天气和蓝牙电量。选择图块后可以拖动位置、调整缩放和配色，再锁定布局。
- **设置 → 插件**默认列出已安装的插件。点击「打开」或对应操作直接使用；有独立页面的插件常驻侧栏，图钉只改变顺序。25 个官方包中，15 个首次启用，10 个可从「发现插件」离线安装。首页搜索 `!` 列出已启用的插件。

![已安装插件、直接打开按钮与常驻侧栏入口](README/plugins.zh-CN.png)

## 桌面和本地数据

**普通扫描**保留 Windows 桌面图标的显示状态。**迁移桌面**可以预览项目并保存快照，原文件留在原处。在 **扫描程序 → 一键恢复** 可撤销本次新增的入口并还原图标显示状态。快照无法找回已删除的源文件。

便携版通过 `config/config.ini` 把数据保存在解压目录。安装版和单文件版找不到已有配置或数据库时，使用 `%LOCALAPPDATA%\GGDesk`。换机时请先退出并复制整个 `data` 和 `config`。剪贴板收藏由当前 Windows 账户加密，单独保存在本机。

程序启动和快捷方式搜索在本机完成。天气按城市查询 Open-Meteo，更新检查和手动刷新插件目录会访问 GitHub。AI 分类和扫描复核使用你配置的模型服务。[使用指南](README/Guide.zh-CN.md)列出了数据位置、联网功能、快捷键及已知限制。

## 从源码构建

现行客户端位于 [go-client](go-client/README.md)，使用 Go 1.25.13、Wails v2.12 和 Node.js 22+。在 Windows 上运行以下命令。

```powershell
cd go-client
npm ci --prefix frontend
wails build
npm --prefix frontend test
go run ./cmd/plugincatalog -check
go test ./...
pwsh -File ./package-windows.ps1
```

构建产物是 `go-client/build/bin/go-client.exe`。打包脚本在同级的 `release-2.0.1` 目录生成独立 EXE、便携 ZIP 和两份 SHA-256 文件。安装 Inno Setup 6 后，给打包命令加上 `-Installer` 即可同时生成安装版和对应的校验文件。旧版 Python / Qt 代码保留在 [legacy](legacy/) 供参考。

[使用指南](README/Guide.zh-CN.md) · [插件开发](go-client/plugins/README.md) · [项目结构](README/ProjectStructure.md) · [更新日志](CHANGELOG.md) · [路线图](ROADMAP.md) · [构建状态](https://github.com/LceAn/GGDesk/actions/workflows/test.yml) · [MIT 许可](LICENSE)
