
```text
GGDesk/
├── GGDeskGo.exe                    # 🚀 发布产物（桌面快捷方式指向这里）
├── go-client/                      # 现行实现：Go + Wails v2
│   ├── main.go                     # 入口：无边框窗口 + Acrylic 玻璃 + //go:embed 前端产物
│   ├── app.go                      # 绑定层：建表迁移、分类、扫描编排、启动
│   ├── discovery.go                # smart rank 评分算法 + 垃圾路径判定
│   ├── com_windows.go              # WScript.Shell 解析 .lnk、shell:AppsFolder 枚举 UWP
│   ├── icon_windows.go             # SHGetFileInfo → HICON → PNG base64（含 UWP 图标回退链）
│   ├── category.go                 # 关键词累计打分，给出分类建议
│   ├── dedup.go                    # 精确分组 + Levenshtein 模糊相似
│   ├── output.go                   # PowerShell 生成 .lnk、输出目录预览
│   ├── data_admin.go               # 备份 / 重置数据库
│   ├── config.go                   # config.ini + 四个规则列表的读写
│   ├── paths.go                    # 项目根定位（cwd 与 exe 目录向上查找）
│   ├── launch_admin_*.go           # ShellExecuteW runas 提权启动
│   └── frontend/                   # 原生 JS 单页应用（无框架）
│       ├── src/main.js             # 视图层：启动页 + 设置中心 7 个标签页
│       ├── src/style.css           # 玻璃拟态主题变量与布局
│       ├── src/app.css             # 基础重置
│       ├── wailsjs/                # 自动生成的绑定，勿手改
│       └── dist/                   # Vite 产物，被 main.go 嵌入二进制
├── legacy/                         # 🗄️ PySide6 旧版（Beta 1–10.0），仅作迁移参考
├── config/                         # 运行时配置：config.ini + 四个规则列表
└── data/                           # 本地状态：user_data.db（不入库）
```

-----

### 🧩 模块职责说明

#### **后端 (`go-client/`)**

后端不包含任何 UI 代码。`App` 结构体是唯一对前端暴露的入口，Wails 会为它的公开方法自动生成 `frontend/wailsjs/` 绑定。

| 文件 | 职责描述 |
| :--- | :--- |
| **`app.go`** | **中枢**。SQLite 连接（单连接 + WAL + busy_timeout）、建表与列迁移、分类增删改、扫描编排（开始菜单 / UWP / 自定义目录三源）、启动与提权。 |
| **`discovery.go`** | **大脑**。`smartRankExecutables` 对同目录多个 exe 打分（分词 +150/+80、清洁名 +100/+50、launcher +20、64 位 +10、深度 −15/层、负面词 −100），`isJunkPath` 识别组件目录与哈希乱码目录。 |
| **`com_windows.go`** | **手脚**。通过 COM 调 `WScript.Shell` 批量解析 `.lnk` 的真实目标，通过 `Shell.Application` 枚举 `shell:AppsFolder` 拿到 UWP 应用。 |
| **`icon_windows.go`** | **眼睛**。`SHGetFileInfoW` 取 HICON → `GetDIBits` 读像素 → PNG base64；UWP 走 `IShellItemImageFactory` / `AppxManifest` 多条回退链。进程内缓存，命中即 O(1)。 |
| **`category.go`** | **分类器**。按关键词累计打分（含空格的多词关键词 ×2），取最高分作为建议分类。 |
| **`dedup.go`** | **清洁工**。先按目标路径 / 名称做精确分组，再对剩余项做 Levenshtein 相似度聚类，每组按来源与热度标记保留项。 |
| **`output.go`** | **出口**。用 PowerShell 的 `WScript.Shell` 写 `.lnk`（UWP 项写成 `explorer.exe shell:AppsFolder\...`），并预览输出目录已有快捷方式。 |
| **`config.go`** | **记忆**。INI 与四个 `.txt` 列表的读写，缺省值合并，列表做大小写无关去重与稳定排序。 |
| **`paths.go`** | **定位**。从 cwd / exe 目录向上 12 层寻找 `data/user_data.db` 或 `config/config.ini`，找不到才回落到 `%LOCALAPPDATA%\GGDesk`。 |

#### **前端 (`go-client/frontend/`)**

单个 `main.js` 承载全部视图，用事件委托 + 局部重绘，没有框架和虚拟 DOM。

| 模块 | 职责描述 |
| :--- | :--- |
| **启动页 (`quickView`)** | 分类胶囊 + 排序 + 搜索框 + 图标网格；右键菜单（启动 / 提权 / 定位 / 复制路径 / 移动分类 / 重命名 / 移除）；键盘导航（`/` 或 `Ctrl+K` 搜索、方向键、回车启动）。 |
| **设置中心 (`settingsHub`)** | 左侧子导航 + 右侧内容，7 个标签页：快捷页、扫描程序、生成路径、清理去重、扫描规则、数据管理、关于。 |
| **图标懒加载** | `IntersectionObserver` 观察可视区，按 4 个一批调用 `GetIconBase64`，失败项写空串避免重复请求。 |
| **对话框 / Toast** | 统一的玻璃拟态确认框（支持 Esc / 回车），Toast 区分成功与错误配色。 |

-----

### 🔁 构建链路

```text
src/main.js + style.css
        │  vite build
        ▼
frontend/dist/            ← 必须重新构建
        │  //go:embed all:frontend/dist
        ▼
go-client/build/bin/go-client.exe
        │  复制到三处
        ▼
GGDeskGo.exe / go-client/GGDeskGo.exe / build/bin/go-client.exe
```

改前端后只跑 `vite build` 不会影响已编译的 exe——必须再跑一次 `wails build`，否则运行的还是旧 bundle。
