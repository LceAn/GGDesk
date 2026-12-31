# 📅 GGDesk Roadmap

> 当前版本 v1.9.0（2026-12-30）。下面先是 Go / Wails 版的现状和接下来的打算，再往下是 Python / PySide6 时期（Beta 5+）的原始规划，作为历史对照。

#### ⚙️ Go / Wails 版现状（2026-12）

| 规划项 | 状态 | 说明 |
| :--- | :--- | :--- |
| Framework | ✅ 已完成 | Go + Wails v2.12，无边框窗口 + 液态玻璃（Acrylic），前端为无框架原生 JS |
| Smart Scan | ✅ 已完成 | 开始菜单 / 应用列表 / 自定义目录三源，流式进度可停止，`smart_root` 每目录评分选主程序 |
| Rule Engine | ✅ 已完成 | 黑名单、忽略目录、大小、去重、低质量路径、编程运行时，规则页逐项开关 |
| Quick Launch | ✅ 已完成 | 网格、拼音 / 连写搜索、别名、分类、五种排序、只显示图标、右键菜单、键盘导航、拖拽入库与排序 |
| Launch Mgmt | ✅ 已完成 | 固定到最前、分类管理、一键启动整个分类、已运行则切窗口、每条快捷方式自己的热键 |
| Tiered DB | ✅ 已完成 | `user_data.db` 存数据，`cache.db` 存图标缓存 |
| Data Care | ✅ 已完成 | 自动 / 手动备份、失效检测与清理、VACUUM、完整性检查、导出 / 导入 |
| Hotkeys | ✅ 已完成 | 全局热键开关 + 按键录制（默认 Ctrl+Alt+G），每条快捷方式自己的热键，托盘一键暂停 |
| Long-task Progress | ✅ 已完成 | 流式扫描、AI 分类、整理桌面图标都有进度 |
| AI Core / Auto-Category | ✅ 已完成 | 本地关键词分类 + 任何「OpenAI 兼容」的模型（本机或云端） |
| Update Check | ✅ 已完成 | v1.7.0：检查 GitHub Releases、校验 SHA-256、安装、重启 |
| Desktop Mode | ✅ 已完成 | v1.8.0 桌面格子搬到顶层：桌面缩略图、主页卡片、托盘入口、搜索动作；再整理不覆盖最初的备份 |
| Desktop Interaction | ✅ 已完成 | v1.7.0 鼠标边角触发、固定到任务栏 |
| Desktop Widgets | ✅ 已完成 | v1.9.0 时钟、万年历、天气三样小组件画在桌面图层上，摆在空着的图标格子里；桌面页有预览、开关、位置和城市 |
| Usage Analytics | 🟡 部分 | 可按热度或常用优先排序，悬停查看次数和日期。尚无单独的统计视图 |
| Visual Badges | ⬜ 未开始 | 来源角标（Steam / 应用列表 / 本地） |
| Shadow Archive | ⬜ 未开始 | 生成快捷方式时同步归档副本 |

#### 🔜 接下来想做的

- 在 Windows 10 和多显示器上验证桌面格子、鼠标边角、固定到任务栏、自动更新（目前只在 Windows 11 26200、单显示器上验过）。
- 桌面格子：格子可以拖动、调大小、自定义分组；鼠标真的甩到角上的触发在真进程里验一遍。
- 桌面小组件：能拖动摆放、更多小组件（系统监视、待办）、自定义颜色。
- 发第一个 GitHub Release（`GGDeskGo.exe` + `GGDeskGo.exe.sha256`），让自动更新在真实发布上跑通一次。
- 自定义图标、来源角标。
- [x] 启动页和设置支持「常用优先」，结合本机启动次数和最近使用时间，优先匹配名称与别名（2026-12-31）
- 安装包与代码签名。
- 评估过、暂不做：插件系统、剪贴板历史、多语言、以其他用户身份运行、浏览器书签搜索、瀑布流（屏幕边缘触发的侧边启动栏）。

#### 🟢 Phase 1: Foundation (基础架构与扫描) - [Released]
*已完成的核心功能模块。*

| Feature | Status | Version | Description |
| :--- | :--- | :--- | :--- |
| **Framework** | ✅ Done | Beta 1 | 迁移至 PySide6 (Qt)，确立模块化工程结构。 |
| **Smart Scan** | ✅ Done | Beta 5.1 | 多源扫描 (StartMenu/UWP/Custom) + 智能去重 + 评分算法。 |
| **Rule Engine** | ✅ Done | Beta 5.3 | 完善的过滤规则（黑名单/黑洞目录/大小/扩展名）与策略配置。 |
| **UX/UI** | ✅ Done | Beta 4.7 | Fluent 风格界面、侧边栏布局、交互式详情页、暗黑模式。 |
| **Conflict Check** | ✅ Done | Beta 4.4 | 生成前的路径冲突检测与覆盖保护。 |

#### 🟡 Phase 2: Data & Launcher (数据中心与启动器) - [Next Step: v1.0]
*构建核心数据库与主界面，实现“启动器”的本质功能。*

| Feature | Priority | Plan | Description |
| :--- | :--- | :--- | :--- |
| **Tiered DB** | 🔥 High | v0.9 | **数据库分级架构**：分离 `user_data.db` (核心) 与 `cache.db` (缓存)。实现 SQLite 基础增删改查封装。 |
| **Shadow Archive** | 🔥 High | v1.0 | **影子归档机制**：在生成快捷方式时，同步在程序目录下创建归档副本，确保数据安全。 |
| **Quick Launch** | 🔥 High | v1.0 | **首页重构**：新增“快捷启动”网格视图 (Grid View)，支持双击启动、右键菜单 (属性/定位)。 |
| **Launch Mgmt** | ⭐ Med | v1.0 | **启动管理页**：设置视图模式 (物理文件夹 vs 虚拟分类)、图标角标开关、排序方式 (按热度/名称)。 |
| **Data Care** | ⭐ Med | v1.0 | **数据维护中心**：提供核心数据备份/恢复功能；提供缓存文件大小查看与一键清理功能 (带二次确认)。 |
| **Update Check** | 🧊 Low | v1.0 | **版本检测**：启动时比对 GitHub Release 版本，在欢迎页展示更新公告与 Changelog。 |

#### 🔵 Phase 3: Advanced Interaction (高级交互与分类) - [v1.x]
*增强用户与程序的交互方式。*

| Feature | Priority | Plan | Description |
| :--- | :--- | :--- | :--- |
| **Hotkeys** | 🔥 High | v1.1 | 全局快捷键 (如 Alt+Space) 呼出/隐藏主窗口。 |
| **Smart Grouping** | ⭐ Med | v1.2 | **混合分类逻辑**：默认读取物理文件夹结构，同时支持用户创建虚拟标签进行多维度管理。 |
| **Visual Badges** | 🧊 Low | v1.2 | 动态绘制图标角标，直观展示程序来源 (Steam/UWP/Local)。 |
| **Usage Analytics** | 🧊 Low | v1.3 | 本地启动热度统计，生成“最常使用”排行榜。 |

#### 🟣 Phase 4: AI Intelligence (AI 赋能) - [v2.0]
*利用大模型能力提升自动化水平。*

| Feature | Priority | Plan | Description |
| :--- | :--- | :--- | :--- |
| **AI Core** | 🔥 High | v2.0 | **AI 模块集成**：接入 LLM API，建立提示词模板库 (`prompts.yaml`)。 |
| **Auto-Category** | ⭐ Med | v2.1 | **智能分类**：AI 分析程序名，自动归类 (开发/设计/游戏)，结果存入 `cache.db` 避免重复消耗 Token。 |
| **Smart Clean** | 🧊 Low | v2.2 | **智能清洗**：AI 辅助判断扫描结果中的“伪装”垃圾文件 (如卸载程序残留)。 |

#### 🔴 Phase 5: Desktop Revolution (桌面形态进化) - [Future]
*探索更激进的桌面交互形态。*

| Feature | Priority | Plan | Description |
| :--- | :--- | :--- | :--- |
| **Desktop Mode** | ✅ Done（v1.7.0 起，v1.8.0 搬上顶层） | v1.8.0 | **桌面格子 (Fences)**：嵌入桌面的分区收纳格；日历/天气小组件仍只是想法。 |
| **Waterfall** | ❓ TBD | Future | **瀑布流 (Edge Bar)**：鼠标触碰屏幕边缘触发的侧边启动栏。 |

---
