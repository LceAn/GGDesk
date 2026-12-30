# 项目结构

GGDesk 的现行实现是 `go-client/`（Go + Wails v2 + 原生 JS 前端）；`legacy/` 是 Python / Qt 旧版，仅作迁移参考。

```text
GGDesk/
├── GGDeskGo.exe                    # 发布产物（*.exe 不入库）
├── go-client/                      # 现行实现：Go + Wails v2
│   ├── main.go                     # 入口：单实例、窗口选项、//go:embed 前端产物、启动 / 退出
│   ├── app.go                      # App 绑定面：数据库连接、建表迁移、分类、扫描编排、启动
│   ├── …_windows.go                # Windows 专项实现（图标、COM、热键、托盘、桌面、任务栏……）
│   ├── …_other.go                  # 其它平台的占位实现，只为能编译、能跑测试
│   ├── …_test.go                   # 单元测试、默认跳过的真机实验、端到端联调台
│   └── frontend/                   # Vite 前端（原生 JS，无框架）
│       ├── src/main.js             # 视图：启动页 + 桌面格子页（顶层）+ 设置中心 9 个页面
│       ├── src/style.css           # 液态玻璃主题
│       ├── src/calc.js             # 搜索框里的算式
│       ├── src/widgets.js          # 桌面页的小组件面板（预览、开关、城市）
│       ├── test/calc.test.mjs      # 算式模块的 node 测试
│       ├── wailsjs/                # Wails 自动生成的绑定，勿手改
│       └── dist/                   # Vite 产物，被 main.go 嵌进二进制
├── legacy/                         # Python / PySide6 旧版（Beta 1–10.0），仅作迁移参考
├── config/                         # 运行时配置：config.ini + 规则列表（本地状态，不提交）
├── data/                           # 本地状态：user_data.db、日志、备份（不入库）
└── README/                         # UpdateLog.md、ProjectStructure.md、Roadmap.md
```

## 后端（`go-client/*.go`）

后端不包含任何 UI 代码。`App` 结构体的公开方法就是对前端的绑定面，Wails 按 `Bind` 自动生成 `frontend/wailsjs/`。下表按功能分组，同一行的几个文件是一件事的几半（通用逻辑 / Windows 实现 / 其它平台占位）。

| 分组 | 文件 | 职责 |
| :--- | :--- | :--- |
| **入口与骨架** | `main.go`、`main_bindings.go` | 单实例、窗口选项、嵌入前端产物、启动 / 退出链路；`main_bindings.go` 只在 `wails build` 生成绑定时用 |
| | `app.go` | 中枢：SQLite 连接（单连接 + WAL + busy_timeout）、建表与列迁移、分类增删改、扫描编排、软删除、自定义排序、启动 |
| | `config.go`、`paths.go` | `config.ini` 和规则列表的读写、缺省值合并；从 cwd / exe 目录向上找项目根，找不到回落到 `%LOCALAPPDATA%\GGDesk` |
| | `logger.go`、`exit_*.go` | 日志双写到 `data/logs`；退出 |
| **启动页** | `launch_extras.go`、`launch_admin_*.go`、`shortcut_url_*.go` | 普通启动、管理员启动、网页快捷方式（`.url`）的解析与图标 |
| | `aliases.go`、`search_match.go` | 别名及其在搜索里的名次；名称的拼音 / 首字母 / 连写索引与匹配 |
| | `category.go`、`ai.go` | 本地关键词分类；任何「OpenAI 兼容」接口的 AI 分类（流式、进度） |
| | `app_hotkeys.go`、`hotkey_combo.go`、`hotkey_*.go` | 全局热键开关与录制、每条快捷方式自己的热键（一条线程统一注册） |
| | `icon_windows.go`、`icon_render_windows.go`、`glyph_icons.go`、`icon_other.go` | 图标提取：exe 资源、`.lnk`、应用列表、系统命令逐级回退，按原尺寸取、多级缓存；系统位图 → PNG；找不到贴切图标的几条命令自己画 |
| | `instance_*.go`、`autostart_*.go`、`tray_*.go` | 单实例互斥量与唤起、开机自启（HKCU Run）、托盘图标与菜单 |
| | `window_state.go`、`window_bounds_*.go`、`window_theme*.go`、`windows_theme_windows.go`、`focus_*.go` | 窗口几何记忆与多显示器边界、外观与系统深浅色、把键盘焦点交给 WebView2 |
| | `focus_running_windows.go`、`window_switch*.go` | 「已运行则切窗口」；`@` 列出 / 切换打开着的窗口 |
| **搜索框直达** | `web_search.go`、`file_search.go`、`everything_windows.go`、`run_command*.go` | 关键字搜索的模板与校验；文件搜索的排序 + Everything 的 IPC 客户端（只读）；`>` 命令的长度限制与启动。算式在前端的 `calc.js` |
| **系统命令** | `system_commands.go`、`system_commands_*.go` | 81 条命令的库、要确认的那几条、在 Windows 上的执行 |
| **桌面与鼠标** | `desktop_fences.go` | 桌面格子的通用部分：图标分类、格子排版、挪动顺序（不成环、不挤别的图标）、位置备份的格式 |
| | `desktop_icons_windows.go` | 读写资源管理器的桌面图标（跨进程的列表视图消息：读名称和位置、挪位置并核对） |
| | `desktop_fence_windows.go`、`desktop_fence_bindings.go` | 格子的服务（看现状、开关、整理、恢复、进度）和它的绑定 |
| | `desktop_fence_layer_windows.go` | 格子的图层：挂进桌面壁纸层的一扇色键透明窗口 |
| | `widgets.go`、`widgets_store.go` | 桌面小组件的通用部分：设置项、农历 / 万年历、天气（Open-Meteo）解析与城市搜索、缓存、版面（在空着的图标格子里找位置） |
| | `widgets_windows.go`、`desktop_widget_layer_windows.go` | 小组件的服务接线（开关、城市、后台取天气）和在图层画布上的画法（时钟 / 万年历 / 天气三套排版，深浅两套颜色） |
| | `hot_corners.go`、`hot_corners_windows.go`、`hot_corners_other.go` | 鼠标边角：设置、动作清单、「在角里停了多久」的判定；看鼠标、执行动作 |
| **任务栏** | `taskbar_pin.go`、`taskbar_pin_windows.go`、`taskbar_pin_other.go` | 固定到任务栏 / 取消固定：目标判定、现状查询、走资源管理器自己的固定列表接口并核对 |
| **更新** | `update.go`、`update_windows.go`、`update_other.go` | 检查 GitHub Releases、下载并校验 SHA-256、换掉自己并重启 |
| **扫描与整理** | `discovery.go`、`dedup.go`、`maintenance.go`、`com_windows.go` | `smart_root` 评分与垃圾路径判定；精确 + 模糊查重；失效检测、备份管理、VACUUM、手动添加、重排序；COM 解析 `.lnk`、枚举应用列表 |
| | `output.go` | 生成 `.lnk` 与输出目录预览 |
| **数据** | `data_admin.go`、`data_transfer.go` | 备份 / 重置；导出 / 导入 JSON |

## 前端（`go-client/frontend/`）

单个 `main.js` 承载全部视图，用事件委托 + 局部重绘，没有框架和虚拟 DOM。

| 模块 | 职责 |
| :--- | :--- |
| 标题栏 | 品牌（回主页）+ 两个顶层入口「桌面格子」「设置」（在哪一页哪一枚亮着）；主页上居中放搜索框；深浅色、返回、最小化 / 最大化 / 关闭 |
| 启动页（`quickView`） | 分类芯片 + 排序 + 图标网格；桌面格子的引导 / 提醒卡片；右键菜单；拖拽入库与排序；方向键 / `Ctrl+1..9` / `Esc` 的键盘流；搜索框直达结果（算式、网址、关键字、文件、窗口、命令、整理桌面） |
| 桌面格子页（`desktopView`） | 顶层的独立页面，不套设置左栏：桌面缩略图（整理前画方案、整理后画现状，小组件画成虚线块）、统计、整理 / 归位 / 恢复、查看桌面、列数、开关、按格子列出的图标、桌面小组件面板（`widgets.js`：预览、开关、位置、天气城市） |
| 设置中心 | 左侧子导航 + 右侧内容，9 个页面：常规（启动与窗口、热键、外观、搜索）、快捷方式（全量管理表）、鼠标边角、扫描程序（输出目录折在页尾）、清理去重、扫描规则、AI 模型、数据管理、关于 |
| 对话框与提示 | 统一的玻璃拟态对话框（Esc / 回车），区分成功与错误的提示条 |
| 图标 | 懒加载 + 批量请求，取不到的记空串不重试 |
| 事件 | `EventsOn` 订阅后端事件：扫描进度 / 结果、窗口显示、AI 分类进度、整理桌面的进度、小组件天气（`widgets:weather`）、更新、边角触发、导航 |

## 跨平台约定

- 只有 `*_windows.go` 里有真正的系统调用；对应的 `*_other.go` 是空实现，回答「这个系统上没有」。它们存在的意义是让 `go test ./...` 能在 Linux 的 CI 上编译、运行。
- 通用逻辑（桌面格子的排版、边角的判定、更新的检查与校验、搜索匹配……）放在不带后缀的文件里，不碰系统。
- 平台代码里留了包级变量作为接缝（`var fetchLatestRelease = …`、`loadSettingsSection`、`launchTarget`……），测试把它换成假的实现，绝不碰真实系统：单测不读写真实的 `config.ini`、不访问真的 GitHub、不执行真的系统命令。

## 构建链路

```text
src/main.js + style.css
        │  vite build
        ▼
frontend/dist/            ← 必须重新构建
        │  //go:embed all:frontend/dist
        ▼
go-client/build/bin/go-client.exe
        │  复制到仓库根目录和 go-client/（改名 GGDeskGo.exe）
        ▼
GGDeskGo.exe
```

改前端后只跑 `vite build` 不会影响已编译的 exe——必须再跑一次 `wails build`，否则运行的还是旧 bundle。发布约定见根目录 README 的「发布」一节。
