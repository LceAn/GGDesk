# GGDesk

[![CI](https://github.com/LceAn/GGDesk/actions/workflows/test.yml/badge.svg)](https://github.com/LceAn/GGDesk/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.25+](https://img.shields.io/badge/go-1.25%2B-00ADD8.svg)](#开发)
[![Platform: Windows 10/11 x64](https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-0078D6.svg)](#环境要求)

[English](README.md) · 简体中文

GGDesk 是一个面向 Windows 的桌面快捷方式启动器：把散落在开始菜单、应用列表和自定义目录里的程序扫出来、分好类、配上原生图标，用全局热键随叫随到。搜索框还能直接算式子、找文件、切窗口、跑命令。它用 Go + Wails v2（WebView2）和无框架的原生 JavaScript 写成，单个 exe，免安装。

旧版 Python / Qt 实现保留在 `legacy/`，仅作迁移参考；所有新功能都进 `go-client/`。

![GGDesk 启动页](go-client/launcher-preview.png)

## 功能特性

- **启动页**：应用网格与原生图标（exe、`.lnk`、应用列表三种来源逐级回退，多级缓存），单击启动；右键菜单支持以管理员身份运行、打开文件位置、复制目标路径或名称、固定到最前、固定到任务栏、移动到分类、重命名、设置别名、编辑目标路径、设置单条热键、查看属性和可撤销的移除。搜索认拼音、首字母和连写；支持别名、带数量的分类筛选、五种排序（名称、常用优先、热度、添加时间、手动排序）、只显示图标、一键启动整个分类、切到已运行的窗口，以及把 exe / lnk 拖进窗口直接入库。
- **搜索框直达**：结果区第一格直接出结果，回车执行——算式、单位换算、打开网址、关键字搜索、文件搜索、窗口切换、运行命令（见下方[使用](#使用)一节）。
- **系统命令库**：内置 81 条命令，覆盖电源、常用工具、管理工具、控制面板项和 Windows 设置页；关机、重启这类破坏性操作会先确认。
- **桌面格子**：把桌面图标按快捷方式、文件夹、文件、系统归进四个带标题的格子，画在壁纸上面、图标下面。整理前的位置会保存，可一键恢复；桌面页提供整宽缩略图、按格子列出的图标清单、每个格子的列数上限和显示开关。
- **鼠标边角、任务栏与更新**：鼠标停在屏幕角落满一会儿即触发动作（唤出 GGDesk、显示桌面、锁屏等），四个角各自配置；可在任务栏固定或取消固定快捷方式；更新器在启动后检查 GitHub Releases，下载后核对 SHA-256 再安装并重启。
- **窗口、托盘与热键**：无边框窗口配亚克力背景，深浅色跟随系统或手动切换；全局热键可改（默认 `Ctrl+Alt+G`），每条快捷方式可有自己的热键，托盘菜单可一键暂停全部热键；支持关闭到托盘、失焦隐藏、Esc 收起、开机自启、启动时后台待命，以及多种唤出位置。
- **扫描与清理**：流式扫描开始菜单、应用列表和自定义目录，实时进度、可停止；规则引擎（黑名单、忽略目录、大小、编程运行时、低质量路径）逐项开关；智能挑选主程序；按本地关键词或任意 OpenAI 兼容模型智能分类；查重只把同一程序的多余入口算作重复；失效条目检测与清理。
- **本地数据管理**：SQLite（WAL 模式）、软删除与撤销、自动和手动备份、VACUUM 与完整性检查、用于换机迁移的 JSON 导出 / 导入、分类排序，以及生成 `.lnk`。

## 环境要求

- Windows 10 或 Windows 11（x64），以及 WebView2 运行时（Windows 11 自带）。
- 桌面格子、鼠标边角、固定到任务栏和自动更新只在 Windows 11 上开发和验证过，详见[已知限制](#已知限制)。

## 快速开始

1. 有 Release 时从 [Releases](https://github.com/LceAn/GGDesk/releases) 下载 `GGDeskGo.exe`，或者自己构建（见[开发](#开发)）。
2. 运行后进入 **设置 -> 扫描程序**，扫描开始菜单和应用列表，勾选要加入启动页的条目。
3. 按 `Ctrl+Alt+G`（默认，可改）随时唤出窗口；右键托盘图标可以彻底退出。
4. 想整理桌面图标：点标题栏的 **桌面格子**（或主页上的引导卡片），预览整理后的样子，再点 **整理桌面图标**。图标会归进带标题的格子，随时可以恢复到整理前的位置。

数据和配置跟着程序走：GGDesk 从 exe 所在目录和工作目录逐级向上查找 `data/user_data.db` 或 `config/config.ini`，都找不到时落到 `%LOCALAPPDATA%\GGDesk`。换机时用 **设置 -> 数据管理** 里的导出 / 导入。

## 使用

### 搜索框直达

| 输入 | 作用 |
|---|---|
| `12*34`、`sqrt(16)`、`2^10` | 算式，回车复制结果 |
| `10km to mi`、`100f to c`、`1公斤 转 磅` | 单位换算 |
| `example.com` | 打开网址 |
| `gh wails` | 关键字搜索（「在 GitHub 搜索 wails」），常用网站可自行添加 |
| `? 年度总结` | 按文件名找文件，走 Everything 的索引（需要 Everything 在后台运行） |
| `@ explorer` | 列出打开着的窗口并切换过去 |
| `> ipconfig /all` | 在命令提示符里运行命令 |
| 其它 | 回退到网页搜索（搜索引擎可配置） |

### 快捷键

| 场景 | 按键 |
|---|---|
| 唤出 / 收起 | `Ctrl+Alt+G`（默认，可改） |
| 聚焦搜索框 | `Ctrl+K` 或 `/` |
| 直接启动前九项 | `Ctrl+1` … `Ctrl+9` |
| 在搜索框和网格之间往返 | `Tab` |
| 在结果间移动 / 启动 | 方向键 / `Enter` |
| 逐层退出，最后收起窗口 | `Esc` |
| 帮助 | `F1`（搜索框为空时 `?` 也可以） |

### 让常用应用排在前面

在启动页右上角或「常规 → 默认排序」选择「常用优先」。固定项保留在首页最上方。
其余项目按本机已有的启动次数和上次启动时间排序。启动次数按对数计分，时间权重每 14 天减半。
悬停可查看次数和上次启动日期。启动后等窗口再次获得焦点才刷新顺序，方便连续点击同一项。

搜索时完整名称和完整别名优先，接着看名称、别名、拼音和首字母，最后才看路径和分类。
例如把 `code` 设为编辑器的别名，输入 `code` 时，它会排在路径里带 Code 的工具前面。
切回「热度」可按累计次数查看，原有手动顺序会保留。此功能沿用现有计数，无需上传搜索记录。

## 配置

运行时状态放在 exe 旁边（找不到项目目录时放在 `%LOCALAPPDATA%\GGDesk`）：

| 路径 | 内容 |
|---|---|
| `config/config.ini` | 设置与规则取值（热键、主题、排序、扫描规则等） |
| `config/blocklist.txt`、`config/ignored_dirs.txt`、`config/prog_runtimes.txt`、`config/bad_path_keywords.txt` | 扫描规则列表 |
| `data/user_data.db` | 快捷方式、分类、设置（SQLite，WAL 模式） |
| `data/cache.db` | 图标缓存 |
| `data/logs/` | 日志文件 |

设置中心共九页：常规（启动与窗口、热键、外观、搜索）、快捷方式（全量管理表）、鼠标边角、扫描程序、清理去重、扫描规则、AI 模型、数据管理、关于。

## 项目结构

```text
GGDesk/
├── go-client/            # 现行实现：Go + Wails v2
│   ├── main.go           # 入口：单实例、窗口选项、内嵌前端
│   ├── app.go            # App 绑定面、建表迁移、扫描编排、启动
│   ├── *_windows.go      # Windows 专项：图标、COM、热键、托盘、桌面、任务栏
│   ├── *_other.go        # 其它平台占位实现（只为编译与测试）
│   ├── *_test.go         # 单元测试与需显式开启的真机实验
│   ├── frontend/         # Vite 前端（原生 JS，无框架）
│   │   ├── src/          # main.js（视图）、style.css、calc.js（算式）
│   │   └── wailsjs/      # Wails 自动生成的绑定，勿手改
│   └── launcher-preview.png
├── legacy/               # Python / Qt 旧版，仅作迁移参考
├── config/               # 运行时配置：config.ini + 规则列表（本地状态）
├── data/                 # 本地数据库、日志、备份（本地状态）
├── README/               # UpdateLog.md、ProjectStructure.md、Roadmap.md
├── CHANGELOG.md
├── ROADMAP.md
└── LICENSE
```

逐文件的职责见 [README/ProjectStructure.md](README/ProjectStructure.md)。

## 开发

需要 Go 1.25+（`go.mod` 锁定 1.25.13）、Node.js 22+ 和 Wails CLI v2；桌面相关能力需在 Windows 上验证。

```bash
cd go-client
npm ci --prefix frontend   # 安装前端依赖
wails build                # 生成绑定 -> 编译前端 -> build/bin/go-client.exe
go test ./...              # 单元测试（CI 跑的就是它，在 Linux 上）
cd frontend && node --test test/calc.test.mjs   # 前端算式模块测试
```

- 前端绑定（`frontend/wailsjs/`）由 `wails build` 或 `wails generate module` 生成；改了 Go 绑定方法或 `frontend/src/main.js` 之后要重新生成并一起提交。
- 二进制内嵌 `frontend/dist`，所以改了前端只跑 `npm run build` 不够，还要再跑一次 `wails build`。
- 非 Windows 代码只保证能编译、能过单元测试；Shell、COM、桌面这些能力必须在 Windows 真机上验证。

## 测试

`go test ./...` 覆盖不碰真实系统的部分：桌面格子用假的桌面视图，GitHub 用本机测试服务器代替，配置和数据库用临时目录。会挪动真实桌面图标或真实任务栏的实验默认跳过，只有通过环境变量点名才跑，并且都会先确认电脑空闲。

| 环境变量 | 作用 |
|---|---|
| `GGDESK_DESKTOP_LIVE=1` | 只读地列出真实桌面的图标位置 |
| `GGDESK_DESKTOP_VISIBLE=1` | 把格子图层挂到真实桌面上，确认可见 |
| `GGDESK_FENCE_LIVE=1` | 真的整理一遍桌面再恢复（先保存每个图标的位置，结束时全量核对） |
| `GGDESK_CORNER_LIVE=1` | 在真实桌面上执行一次「显示桌面」并还原 |
| `GGDESK_PIN_LIVE_READ=1` | 只读地查询真实的任务栏固定列表 |
| `GGDESK_PIN_LAB=1` | 在真实任务栏上固定一次再取消（四种快捷方式类型） |

完整清单见各个 `*_test.go` 文件开头的注释。

端到端联调台 `harness_test.go` 按 Wails 绑定的约定把真实的 App 方法挂在本机 HTTP 上，让构建好的前端在浏览器里跑起来，不用打开 WebView2 窗口。它只认沙箱目录：

```bash
# 沙箱 = 一个同时有 data\user_data.db 和 config\config.ini 的目录（从真实环境拷一份）
GGDESK_HARNESS=<沙箱目录> GGDESK_HARNESS_PORT=9444 go test -count=1 -run TestHarnessServe -timeout 20m .
# 页面在 http://127.0.0.1:9444/ ；POST /quit 叫停
```

CI（[.github/workflows/test.yml](.github/workflows/test.yml)）在 Ubuntu 上用 Node 22 和 `go.mod` 指定的 Go 版本执行 `npm ci`、前端构建和 `go test ./...`。

## 发布

1. 版本号写在 `go-client/app.go` 的 `appVersion`，「关于」页和更新检查都读它。
2. `wails build` 产出 `go-client/build/bin/go-client.exe`，改名为 `GGDeskGo.exe`。
3. 计算 `sha256sum GGDeskGo.exe`，把输出保存为 `GGDeskGo.exe.sha256`。
4. 发布标签为 `vX.Y.Z` 的 Release，附件为 `GGDeskGo.exe` 和 `GGDeskGo.exe.sha256`。
5. 在 `README/UpdateLog.md` 最上面补上这一版的记录。

自动更新按这个约定查找：标签即版本号，附件就是这两个文件；没有校验值文件的版本不会被自动安装。安装时新版本先以 `GGDeskGo.update.exe` 的名字作为安装器启动，等旧进程退出后把旧程序改名为 `GGDeskGo.exe.old`、把自己改名为 `GGDeskGo.exe` 再正常启动，最后清掉旧文件；任何一步失败都会退回原样。

## 隐私

GGDesk 不收集任何数据。会访问本机以外的地方只有两处：打开网址 / 网页搜索（走你自己的浏览器），以及更新检查（访问 GitHub 公开接口，不发送任何本地信息，可在设置里关闭）。文件搜索走本机 Everything 接口，不出网。AI 模型页只连接你自己填写的接口地址，密钥保存在本机配置里。

`config/` 和 `data/` 是本地状态（SQLite 数据库、WAL / SHM 文件、日志、备份和 `config.ini`），里面可能有本机的程序路径、快捷方式目标和扫描规则，提交这些文件的改动前请先检查。

## 已知限制

- 桌面格子、鼠标边角、固定到任务栏和自动更新是在 Windows 11（26200）上开发和验证的，Windows 10 和多显示器环境没有测试过。
- 「固定到任务栏」用的是资源管理器自己也在用的未公开 COM 接口（Edge 和 Chrome 同样使用）。Windows 更新后它可能失效；届时 GGDesk 会核对结果、清理没固定成功的项，并提示到开始菜单里手动固定。
- 桌面格子只挪图标的位置，不建文件夹、不改图标本身；桌面开启「自动排列图标」时不能整理；格子暂时不能拖动、调大小或手动分组（在路线图里）。
- 鼠标边角的「锁定电脑」执行的是真实锁屏，请想清楚再配置。
- 自动更新只读取本仓库的 Release，并遵循上面的发布约定。

## 文档

- [CHANGELOG.md](CHANGELOG.md) — 各版本要点
- [README/UpdateLog.md](README/UpdateLog.md) — 逐版详细记录：改了什么、怎么验的、哪些没验
- [README/ProjectStructure.md](README/ProjectStructure.md) — 逐文件职责
- [README/Roadmap.md](README/Roadmap.md) — 现状与接下来的打算
- [ROADMAP.md](ROADMAP.md) — 短期、中期与长期计划
- [go-client/README.md](go-client/README.md) — Go / Wails 客户端说明

## 许可证

MIT — 见 [LICENSE](LICENSE)。
