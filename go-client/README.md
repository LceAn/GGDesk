# GGDesk Go / Wails 客户端

这是 GGDesk 的现行实现：后端在本目录，前端在 `frontend/`。功能说明、发布约定见[仓库根目录的 README](../README.md)，逐文件的职责见[项目结构](../README/ProjectStructure.md)。

## 本地命令

```bash
npm ci --prefix frontend                 # 装前端依赖
wails build                              # 生成绑定 → 编译前端 → build/bin/go-client.exe
go test ./...                            # 单元测试（CI 跑的就是它，在 Linux 上）
npm --prefix frontend test               # 前端测试；可设置 GGDESK_TEST_PLAYWRIGHT 跑浏览器用例
go run ./cmd/plugincatalog -check        # 校验发行目录和离线包
pwsh -File ./package-windows.ps1         # Windows 构建后生成独立 EXE、便携 ZIP 和校验文件
pwsh -File ./package-windows.ps1 -Installer  # 在新输出目录同时生成安装程序，需 Inno Setup 6
```

- 改了 Go 的绑定方法或者 `frontend/src/main.js` 之后，`frontend/wailsjs/` 要重新生成（`wails build` 或 `wails generate module`）并一起提交。
- `frontend/dist/` 被 `main.go` 嵌进二进制，而且不入库。在新检出的源码下，先运行 `npm ci --prefix frontend` 和 `npm run build --prefix frontend` 或完成一次 Wails 构建，再运行 Go 测试。
- 会动真实桌面、任务栏的实验默认跳过，用环境变量点名才跑（详见对应的 `*_test.go` 文件）。端到端联调台是 `harness_test.go`，只认沙箱目录。

## 插件与版本

- 官方插件声明在 `plugins/packages/`，功能入口和权限由宿主校验。社区插件指南、JSON Schema 和示例见[接口文档](plugins/README.md)。
- 改包后运行 `go run ./cmd/plugincatalog`，再运行上面的目录校验和测试。发版时同步更新 `app.go` 的 `appVersion` 与 `wails.json` 的 `info.productVersion`。
- 打包脚本默认读取 `build/bin/go-client.exe`，输出到新的 `build/bin/release-版本号` 目录。可用 `-Binary` 和 `-OutDir` 指定输入与新目录。脚本校验版本、插件目录和压缩包，仅读取明确列出的文件，不上传发布物。便携版说明见 [START-HERE.md](START-HERE.md)。
- `-Installer` 优先使用 PATH 中的 ISCC.exe，也可以指定 `-IsccPath`。安装向导支持中英文，默认按当前用户安装到 `%LOCALAPPDATA%\Programs\GGDesk`，不写入便携配置，不在卸载时清理个人数据。

GitHub Release 使用 `vX.Y.Z` 标签。发布 `GGDesk-X.Y.Z-windows-amd64-setup.exe`、`GGDesk-X.Y.Z-windows-amd64.zip`、`GGDeskGo.exe`，以及三份同名的 `.sha256` 文件。自动更新器只读取最新正式版的独立 EXE 和校验值。

## 数据路径

程序从 cwd 和 exe 目录向上找 `data/user_data.db` 或 `config/config.ini`，找到的那个目录就是项目根；都找不到时用 `%LOCALAPPDATA%\GGDesk`。便携包提供空配置，方便在解压目录保存数据。

`data/` 和 `config/config.ini` 是本地状态，不要提交：里面有本机的程序路径、快捷方式目标和扫描规则。测试同样不碰它们——单测通过包级变量的接缝把配置、GitHub、系统命令都换成假的实现。

## 平台边界

真正的系统调用只在 `*_windows.go` 里；`*_other.go` 是空实现，只为让包在别的平台上能编译、能跑单元测试。桌面图标、任务栏、托盘、热键这些能力在 Windows 之外都回答「这个系统上没有」，界面照常能打开。

## 迁移边界

当前只维护 Go / Wails 客户端。`legacy/` 中的 Python / Qt 代码保留用于功能对照，不再开发。
