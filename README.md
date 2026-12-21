# GGDesk

GGDesk 是一个面向 Windows 的桌面快捷方式扫描、分类和启动工具（Go + Wails v2 + 原生 JS 前端）。仓库同时保留旧版 Python 代码（`legacy/`，仅作迁移参考）；所有新功能都进入 `go-client/`。

## 功能总览

**启动页**

- 应用网格 + 原生图标（exe / `.lnk` / UWP 三级回退提取，进程内 + SQLite 两级缓存）
- 单击启动；右键菜单：启动、管理员启动、打开文件位置、复制路径、固定、移动分类、重命名、编辑目标、属性、移除（可撤销）
- 搜索（`Ctrl+K` / `/`，高亮匹配 + 最近搜索历史）、分类筛选（数量徽标 + 识别色）、排序（名称 / 热度 / 添加时间 / 自定义拖拽）
- 键盘：`Ctrl+1..9` 直启前九项；方向键 + Enter 导航搜索结果；Esc 逐层退出直至收起窗口
- 拖拽：exe/lnk 拖入窗口直接入库；网格内拖拽排序（自定义排序下）；拖到分类芯片即移动分类

**窗口行为**（无边框 + Acrylic 玻璃）

- 全局热键切换显示/隐藏（默认 `Ctrl+Alt+G`，设置页支持按键录制）
- 可选：失焦自动隐藏、Esc 收起、关闭按钮隐藏到后台、启动时后台待命、开机自启
- 记住窗口大小与位置；双击标题栏最大化；数据页可重置窗口位置
- 单实例：重复启动唤起已有窗口

**扫描与整理**

- 流式扫描开始菜单 / UWP / 自定义目录（实时进度、可停止）
- 规则引擎：黑名单、忽略目录、大小过滤、编程运行时、低质量路径、智能根目录识别（规则页可开关）
- 智能候选主程序选择（评分排序 + 手动切换）
- 一键智能分类（本地关键词加权）；精确与模糊（Levenshtein）两段式查重

**数据管理**

- SQLite（WAL）；软删除 + 撤销；失效条目检测与一键清理（可撤销）
- 备份（列表 / 打开目录 / 清理旧备份）、VACUUM 整理与完整性检查
- 导出 / 导入 JSON（换机迁移，按目标去重合并）
- 分类排序（上移 / 下移）、生成 `.lnk` 与输出目录预览

## 架构

```text
go-client/
├── main.go               入口：单实例、StartHidden、DragAndDrop 选项
├── app.go                App 绑定面、schema、软删除、自定义排序
├── maintenance.go        失效检测、备份管理、VACUUM、手动添加、重排序
├── data_transfer.go      导出 / 导入 JSON
├── instance_windows.go   单实例互斥量 + 唤起
├── hotkey_windows.go     全局热键（注册 / 切换显隐）
├── autostart_windows.go  开机自启（HKCU Run）
├── window_state.go       窗口几何记忆
├── icon_windows.go       图标提取 + 两级缓存
├── frontend/src/         Vite 前端（无框架原生 JS）
└── build/bin/            wails build 输出
legacy/                   Python/Qt 旧实现，仅作迁移参考
config/                   扫描规则和默认配置
data/                     本地运行时数据库（不应提交）
```

## 开发与构建

需要 Go 1.25+、Node.js 22+、Wails CLI v2、Windows 环境。

```bash
cd go-client
wails build -platform windows    # 生成绑定 → 编译前端 → 产出 build/bin/go-client.exe
go test ./...                    # 单元测试
```

注意：前端绑定由 wails 自动生成到 `frontend/wailsjs/`；改动 `src/main.js` 后必须走 `wails build`（单独 `npm run build` 会因绑定未更新而失败）。产物内嵌 `frontend/dist`，发布前记得同步到实际运行的 exe 路径。`go test` 验证配置解析、目标规范化和扫描辅助逻辑；Linux/macOS 不能替代 Windows 真机的 Wails、Shell/COM 验收。

## 数据与隐私

`data/` 下的 SQLite 数据库、WAL/SHM 文件和运行日志属于本地状态，已加入 `.gitignore`。不要提交包含个人程序路径、快捷方式目标或其他本地环境信息的数据库；发布前请检查 `git diff --cached`。

## 文档

- [项目结构](README/ProjectStructure.md)
- [路线图](README/Roadmap.md)
- [更新记录](README/UpdateLog.md)
- [Go 客户端说明](go-client/README.md)

## 许可证

仓库当前没有根目录 `LICENSE` 文件。除非另行补充许可，不应把本项目作为已授权的开源组件再分发。

<!-- repo-readme-standard:v1 -->
## 仓库维护信息

- 项目类型：Windows 桌面工具
- 当前状态：Go/Wails 已迁移，进入维护与功能补齐
- 可见性：public
- 维护节奏：按月验证 Go 客户端、前端构建和 Windows 专项能力
- 相关仓库：未发现功能相同、可直接合并的仓库
- 维护边界：归档、删除、历史重写或强制推送需单独确认

---

## 文档

- [CHANGELOG.md](CHANGELOG.md) — 更新日志
- [ROADMAP.md](ROADMAP.md) — 未来更新计划
