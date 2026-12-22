# GGDesk Go / Wails 客户端

这是 GGDesk 的现行实现：后端在本目录，前端在 `frontend/`。功能说明、发布约定见[仓库根目录的 README](../README.md)，逐文件的职责见[项目结构](../README/ProjectStructure.md)。

## 本地命令

```bash
npm ci --prefix frontend                 # 装前端依赖
wails build                              # 生成绑定 → 编译前端 → build/bin/go-client.exe
go test ./...                            # 单元测试（CI 跑的就是它，在 Linux 上）
cd frontend && node --test test/calc.test.mjs   # 前端算式模块的测试
```

- 改了 Go 的绑定方法或者 `frontend/src/main.js` 之后，`frontend/wailsjs/` 要重新生成（`wails build` 或 `wails generate module`）并一起提交。
- `frontend/dist/` 被 `main.go` 嵌进二进制，而且不入库；`frontend/dist/.gitkeep` 只保证没有构建产物时 Go 包仍能测试。
- 会动真实桌面、任务栏的实验默认跳过，用环境变量点名才跑（清单见根目录 README 的「测试」）。端到端联调台是 `harness_test.go`，只认沙箱目录。

## 数据路径

程序从 cwd 和 exe 目录向上找 `data/user_data.db` 或 `config/config.ini`，找到的那个目录就是项目根；都找不到时用 `%LOCALAPPDATA%\GGDesk`。所以把 exe 放在任何地方都能跑，数据和配置跟着 exe 走。

`data/` 和 `config/config.ini` 是本地状态，不要提交：里面有本机的程序路径、快捷方式目标和扫描规则。测试同样不碰它们——单测通过包级变量的接缝把配置、GitHub、系统命令都换成假的实现。

## 平台边界

真正的系统调用只在 `*_windows.go` 里；`*_other.go` 是空实现，只为让包在别的平台上能编译、能跑单元测试。桌面图标、任务栏、托盘、热键这些能力在 Windows 之外都回答「这个系统上没有」，界面照常能打开。

## 迁移边界

当前只维护 Go / Wails 客户端。`legacy/` 中的 Python / Qt 代码保留用于功能对照，不再开发。
