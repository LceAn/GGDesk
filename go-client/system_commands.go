package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// 系统命令库：关机、锁屏、任务管理器、各种管理工具和 Windows 设置页。
// 启器类软件的标配——这些动作散落在开始菜单和二级对话框里，收进启动页之后可以搜索、设热键、拖到任意分类。
//
// 落库方式和普通条目一致：exe_path 存 "sys:<ID>"，source_type 存 "system"；图标、提示和执行方式都由这里的定义决定，
// 换了版本改这里就行，不用动数据库。

// systemCommandPrefix 是系统命令在 exe_path 里的前缀。
const systemCommandPrefix = "sys:"

// systemCommandCategory 是新加进来的系统命令默认落在的分类（和关键词规则里的「系统工具」是同一个）。
const systemCommandCategory = "系统工具"

// SystemCommand 是系统命令库里的一项。
type SystemCommand struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Hint    string `json:"hint"`
	Aliases string `json:"aliases"`
	// Confirm 为真表示这个动作会丢数据或打断工作（关机、清空回收站），界面执行前先问一句。
	Confirm bool `json:"confirm"`

	Target   string      `json:"-"` // ShellExecute 的目标：可含 %环境变量%，也可以是 ms-settings: 这类协议
	Args     string      `json:"-"`
	Action   string      `json:"-"` // 原生动作（lock / sleep / hibernate / empty-recycle-bin），有它时忽略 Target
	Icon     commandIcon `json:"-"` // 图标来源
	Hidden   bool        `json:"-"` // 后台执行、不显示窗口（shutdown.exe 这类控制台程序）
	Optional string      `json:"-"` // 非空时，只有这个文件（可含环境变量）存在才提供这条命令
}

// commandIcon 描述一条系统命令的图标从哪里取。
type commandIcon struct {
	kind     string // res：资源文件里的图标；shell：Shell 命名空间项（此电脑、回收站）；shortcut：开始菜单里的同名快捷方式；glyph：程序自己画的几何图形（深浅色）；空：目标文件自己的图标
	location string
	index    int
}

func imageresIcon(index int) commandIcon {
	return resIcon(`%SystemRoot%\System32\imageres.dll`, index)
}

func resIcon(location string, index int) commandIcon {
	return commandIcon{kind: "res", location: location, index: index}
}

func shellIcon(parseName string) commandIcon {
	return commandIcon{kind: "shell", location: "shell:" + parseName}
}

func shortcutIcon(names ...string) commandIcon {
	return commandIcon{kind: "shortcut", location: strings.Join(names, ";")}
}

// glyphIcon 用程序自己画的图形当图标（见 glyph_icons.go 里认得的名字）。
func glyphIcon(name string) commandIcon {
	return commandIcon{kind: "glyph", location: name}
}

// systemRoot / system32 是命令目标里反复用到的两个前缀。
const (
	systemRoot  = `%SystemRoot%`
	system32Dir = `%SystemRoot%\System32`
	explorerExe = `%SystemRoot%\explorer.exe`
)

// showDesktopCLSID / runDialogCLSID 是资源管理器「显示桌面」「运行」两个系统命令的 CLSID。
const (
	showDesktopCLSID = "shell:::{3080F90D-D7AD-11D9-BD98-0000947B0257}"
	runDialogCLSID   = "shell:::{2559a1f3-21d7-11d4-bdaf-00c04f60b9f0}"
)

// systemCommandLibrary 是全部系统命令，顺序即「添加系统命令」对话框里的排列。
var systemCommandLibrary = []SystemCommand{
	// ---- 电源 ----
	{ID: "shutdown", Name: "关机", Group: "电源", Hint: "关闭电脑。未保存的工作会丢失。", Confirm: true, Aliases: "shutdown guanji",
		Target: system32Dir + `\shutdown.exe`, Args: "/s /hybrid /t 0", Hidden: true, Icon: imageresIcon(270)},
	{ID: "restart", Name: "重启", Group: "电源", Hint: "重新启动电脑。未保存的工作会丢失。", Confirm: true, Aliases: "restart reboot chongqi",
		Target: system32Dir + `\shutdown.exe`, Args: "/r /t 0", Hidden: true, Icon: imageresIcon(229)},
	{ID: "restart-advanced", Name: "重启到高级启动", Group: "电源", Hint: "重启后进入恢复环境：安全模式、启动设置、UEFI 固件。", Confirm: true, Aliases: "安全模式 winre safe mode uefi",
		Target: system32Dir + `\shutdown.exe`, Args: "/r /o /t 0", Hidden: true, Icon: imageresIcon(284)},
	{ID: "logoff", Name: "注销", Group: "电源", Hint: "退出当前账户。未保存的工作会丢失。", Confirm: true, Aliases: "logoff signout zhuxiao",
		Target: system32Dir + `\shutdown.exe`, Args: "/l", Hidden: true, Icon: imageresIcon(238)},
	{ID: "lock", Name: "锁定", Group: "电源", Hint: "锁定电脑，回到登录界面。", Aliases: "lock 锁屏 suoding", Action: "lock", Icon: imageresIcon(54)},
	{ID: "sleep", Name: "睡眠", Group: "电源", Hint: "电脑进入睡眠，按键盘或电源键唤醒。", Aliases: "sleep shuimian", Action: "sleep", Icon: imageresIcon(96)},
	{ID: "hibernate", Name: "休眠", Group: "电源", Hint: "把内存写进硬盘后断电，开机回到原来的桌面。需要先启用休眠。", Aliases: "hibernate xiuxian", Action: "hibernate", Icon: imageresIcon(202)},
	{ID: "shutdown-30m", Name: "定时关机 30 分钟", Group: "电源", Hint: "30 分钟后关机。期间可以用「取消关机」撤销。", Aliases: "shutdown timer dingshi guanji 定时",
		Target: system32Dir + `\shutdown.exe`, Args: "/s /hybrid /t 1800", Hidden: true, Icon: imageresIcon(112)},
	{ID: "shutdown-1h", Name: "定时关机 1 小时", Group: "电源", Hint: "1 小时后关机。期间可以用「取消关机」撤销。", Aliases: "shutdown timer 1 hour",
		Target: system32Dir + `\shutdown.exe`, Args: "/s /hybrid /t 3600", Hidden: true, Icon: imageresIcon(112)},
	{ID: "shutdown-2h", Name: "定时关机 2 小时", Group: "电源", Hint: "2 小时后关机。期间可以用「取消关机」撤销。", Aliases: "shutdown timer 2 hours",
		Target: system32Dir + `\shutdown.exe`, Args: "/s /hybrid /t 7200", Hidden: true, Icon: imageresIcon(112)},
	{ID: "abort-shutdown", Name: "取消关机", Group: "电源", Hint: "取消正在进行中的关机 / 重启倒计时。", Aliases: "abort cancel",
		Target: system32Dir + `\shutdown.exe`, Args: "/a", Hidden: true, Icon: imageresIcon(260)},

	// ---- 常用 ----
	{ID: "settings", Name: "Windows 设置", Group: "常用", Hint: "打开「设置」应用。", Aliases: "settings shezhi", Target: "ms-settings:", Icon: imageresIcon(208)},
	{ID: "control-panel", Name: "控制面板", Group: "常用", Hint: "经典控制面板。", Aliases: "control panel kongzhimianban",
		Target: system32Dir + `\control.exe`, Icon: resIcon(system32Dir+`\imageres.dll`, -27)},
	{ID: "taskmgr", Name: "任务管理器", Group: "常用", Hint: "查看进程、性能和启动项。", Aliases: "task manager renwuguanli",
		Target: system32Dir + `\taskmgr.exe`, Icon: resIcon(system32Dir+`\taskmgr.exe`, -30651)},
	{ID: "this-pc", Name: "此电脑", Group: "常用", Hint: "打开「此电脑」。", Aliases: "this pc computer",
		Target: explorerExe, Args: "shell:MyComputerFolder", Icon: shellIcon("MyComputerFolder")},
	{ID: "explorer", Name: "文件资源管理器", Group: "常用", Hint: "打开文件资源管理器。", Aliases: "explorer",
		Target: explorerExe},
	{ID: "recycle-bin", Name: "回收站", Group: "常用", Hint: "打开回收站。", Aliases: "recycle bin huishouzhan",
		Target: explorerExe, Args: "shell:RecycleBinFolder", Icon: shellIcon("RecycleBinFolder")},
	{ID: "empty-recycle-bin", Name: "清空回收站", Group: "常用", Hint: "删除回收站里的全部文件，无法恢复。", Confirm: true, Aliases: "empty recycle bin",
		Action: "empty-recycle-bin", Icon: imageresIcon(49)},
	{ID: "show-desktop", Name: "显示桌面", Group: "常用", Hint: "最小化全部窗口，回到桌面。", Aliases: "show desktop",
		Target: explorerExe, Args: showDesktopCLSID, Icon: imageresIcon(143)},
	{ID: "run", Name: "运行", Group: "常用", Hint: "打开「运行」对话框（Win+R）。", Aliases: "run yunxing winr",
		Target: explorerExe, Args: runDialogCLSID, Icon: resIcon(system32Dir+`\shell32.dll`, -25)},
	{ID: "theme-toggle", Name: "切换深浅色", Group: "常用", Hint: "在深色和浅色模式之间切换：应用和系统（任务栏、开始菜单）一起换，和「设置 → 个性化 → 颜色」是同一个开关。", Aliases: "theme dark light zhuti qiehuan 深色模式 浅色模式 夜间",
		Action: "theme-toggle", Icon: glyphIcon("contrast")},
	{ID: "theme-dark", Name: "深色模式", Group: "常用", Hint: "切换到深色模式（已经是深色时什么也不做）。", Aliases: "dark mode darkmode 深色", Action: "theme-dark", Icon: glyphIcon("moon")},
	{ID: "theme-light", Name: "浅色模式", Group: "常用", Hint: "切换到浅色模式（已经是浅色时什么也不做）。", Aliases: "light mode lightmode 浅色", Action: "theme-light", Icon: glyphIcon("sun")},
	{ID: "windows-tools", Name: "Windows 工具", Group: "常用", Hint: "管理工具文件夹：服务、事件查看器、任务计划程序……", Aliases: "windows tools guanligongju",
		Target: system32Dir + `\control.exe`, Args: "/name Microsoft.AdministrativeTools", Icon: resIcon(system32Dir+`\imageres.dll`, -114)},
	{ID: "snip", Name: "截图", Group: "常用", Hint: "调用系统截图（Win+Shift+S）。", Aliases: "screenshot snip jietu", Target: "ms-screenclip:", Icon: imageresIcon(52)},
	{ID: "cmd", Name: "命令提示符", Group: "常用", Hint: "打开 cmd 窗口。", Aliases: "cmd terminal", Target: system32Dir + `\cmd.exe`},
	{ID: "powershell", Name: "Windows PowerShell", Group: "常用", Hint: "打开 Windows PowerShell 窗口。", Aliases: "powershell ps",
		Target: system32Dir + `\WindowsPowerShell\v1.0\powershell.exe`},
	{ID: "terminal", Name: "Windows 终端", Group: "常用", Hint: "打开 Windows 终端（需要已安装）。", Aliases: "terminal wt",
		Target: `%LOCALAPPDATA%\Microsoft\WindowsApps\wt.exe`, Optional: `%LOCALAPPDATA%\Microsoft\WindowsApps\wt.exe`,
		Icon: shortcutIcon("Windows Terminal", "Windows 终端")},

	// ---- 管理工具 ----
	{ID: "computer-mgmt", Name: "计算机管理", Group: "管理工具", Aliases: "computer management", Target: system32Dir + `\compmgmt.msc`, Icon: resIcon(system32Dir+`\Mycomput.dll`, 2)},
	{ID: "device-mgmt", Name: "设备管理器", Group: "管理工具", Aliases: "device manager", Target: system32Dir + `\devmgmt.msc`, Icon: resIcon(system32Dir+`\devicecenter.dll`, -1)},
	{ID: "disk-mgmt", Name: "磁盘管理", Group: "管理工具", Aliases: "disk management", Target: system32Dir + `\diskmgmt.msc`, Icon: imageresIcon(266)},
	{ID: "services", Name: "服务", Group: "管理工具", Aliases: "services fuwu", Target: system32Dir + `\services.msc`, Icon: resIcon(system32Dir+`\filemgmt.dll`, 0)},
	{ID: "event-viewer", Name: "事件查看器", Group: "管理工具", Aliases: "event viewer", Target: system32Dir + `\eventvwr.msc`, Icon: resIcon(system32Dir+`\miguiresource.dll`, 0)},
	{ID: "task-scheduler", Name: "任务计划程序", Group: "管理工具", Aliases: "task scheduler", Target: system32Dir + `\taskschd.msc`, Icon: resIcon(system32Dir+`\miguiresource.dll`, 1)},
	{ID: "perf-monitor", Name: "性能监视器", Group: "管理工具", Aliases: "performance monitor", Target: system32Dir + `\perfmon.msc`, Icon: resIcon(system32Dir+`\wdc.dll`, -108)},
	{ID: "res-monitor", Name: "资源监视器", Group: "管理工具", Aliases: "resource monitor", Target: system32Dir + `\perfmon.exe`, Args: "/res", Icon: imageresIcon(144)},
	{ID: "firewall", Name: "高级安全 Windows Defender 防火墙", Group: "管理工具", Aliases: "firewall", Target: system32Dir + `\WF.msc`, Icon: resIcon(system32Dir+`\AuthFWGP.dll`, -101)},
	{ID: "local-security", Name: "本地安全策略", Group: "管理工具", Aliases: "secpol", Target: system32Dir + `\secpol.msc`, Optional: system32Dir + `\secpol.msc`, Icon: resIcon(system32Dir+`\wsecedit.dll`, 0)},
	{ID: "system-config", Name: "系统配置", Group: "管理工具", Hint: "msconfig：启动项、服务、引导。", Aliases: "msconfig", Target: system32Dir + `\msconfig.exe`, Icon: resIcon(system32Dir+`\msconfig.exe`, -3000)},
	{ID: "regedit", Name: "注册表编辑器", Group: "管理工具", Aliases: "registry regedit", Target: systemRoot + `\regedit.exe`, Icon: resIcon(systemRoot+`\regedit.exe`, -100)},
	{ID: "msinfo32", Name: "系统信息", Group: "管理工具", Aliases: "system information", Target: system32Dir + `\msinfo32.exe`},
	{ID: "dxdiag", Name: "DirectX 诊断工具", Group: "管理工具", Aliases: "dxdiag", Target: system32Dir + `\dxdiag.exe`},
	{ID: "disk-cleanup", Name: "磁盘清理", Group: "管理工具", Aliases: "disk cleanup", Target: system32Dir + `\cleanmgr.exe`},
	{ID: "defrag", Name: "优化驱动器", Group: "管理工具", Hint: "碎片整理与优化。", Aliases: "defrag", Target: system32Dir + `\dfrgui.exe`},

	// ---- 控制面板项 ----
	{ID: "uninstall", Name: "程序和功能", Group: "控制面板项", Hint: "卸载或更改程序。", Aliases: "uninstall 卸载", Target: system32Dir + `\appwiz.cpl`, Icon: imageresIcon(158)},
	{ID: "connections", Name: "网络连接", Group: "控制面板项", Hint: "网卡、适配器设置。", Aliases: "ncpa", Target: system32Dir + `\ncpa.cpl`, Icon: imageresIcon(170)},
	{ID: "internet-options", Name: "Internet 选项", Group: "控制面板项", Target: system32Dir + `\inetcpl.cpl`},
	{ID: "folder-options", Name: "文件资源管理器选项", Group: "控制面板项", Hint: "文件夹选项：查看、隐藏文件。", Aliases: "folder options",
		Target: system32Dir + `\control.exe`, Args: "/name Microsoft.FolderOptions", Icon: imageresIcon(265)},
	{ID: "user-accounts", Name: "用户账户", Group: "控制面板项", Target: system32Dir + `\control.exe`, Args: "/name Microsoft.UserAccounts", Icon: imageresIcon(264)},
	{ID: "autoplay", Name: "自动播放", Group: "控制面板项", Target: system32Dir + `\control.exe`, Args: "/name Microsoft.AutoPlay", Icon: imageresIcon(269)},
	{ID: "fonts", Name: "字体", Group: "控制面板项", Target: system32Dir + `\control.exe`, Args: "/name Microsoft.Fonts", Icon: imageresIcon(72)},
	{ID: "system-properties", Name: "系统属性", Group: "控制面板项", Hint: "计算机名、高级、环境变量、远程。", Aliases: "sysdm", Target: system32Dir + `\sysdm.cpl`, Icon: imageresIcon(75)},
	{ID: "date-time", Name: "日期和时间", Group: "控制面板项", Target: system32Dir + `\timedate.cpl`, Icon: imageresIcon(273)},
	{ID: "region", Name: "区域", Group: "控制面板项", Target: system32Dir + `\intl.cpl`, Icon: imageresIcon(149)},
	{ID: "sound", Name: "声音", Group: "控制面板项", Hint: "播放设备、录音、声音方案。", Target: system32Dir + `\mmsys.cpl`, Icon: imageresIcon(167)},

	// ---- Windows 设置页 ----
	{ID: "settings-display", Name: "显示", Group: "Windows 设置页", Target: "ms-settings:display", Icon: imageresIcon(186)},
	{ID: "settings-sound", Name: "声音设置", Group: "Windows 设置页", Target: "ms-settings:sound", Icon: imageresIcon(125)},
	{ID: "settings-notifications", Name: "通知", Group: "Windows 设置页", Target: "ms-settings:notifications", Icon: imageresIcon(11)},
	{ID: "settings-power", Name: "电源和电池", Group: "Windows 设置页", Target: "ms-settings:powersleep", Icon: imageresIcon(146)},
	{ID: "settings-bluetooth", Name: "蓝牙和其他设备", Group: "Windows 设置页", Target: "ms-settings:bluetooth", Icon: imageresIcon(226)},
	{ID: "settings-network", Name: "网络和 Internet", Group: "Windows 设置页", Target: "ms-settings:network-network", Icon: imageresIcon(80)},
	{ID: "settings-personalization", Name: "个性化", Group: "Windows 设置页", Hint: "背景、颜色、主题。", Target: "ms-settings:personalization", Icon: imageresIcon(106)},
	{ID: "settings-apps", Name: "应用", Group: "Windows 设置页", Hint: "已安装的应用、默认应用、启动。", Target: "ms-settings:appsfeatures", Icon: imageresIcon(107)},
	{ID: "settings-accounts", Name: "账户", Group: "Windows 设置页", Target: "ms-settings:yourinfo", Icon: imageresIcon(74)},
	{ID: "settings-privacy", Name: "隐私和安全性", Group: "Windows 设置页", Target: "ms-settings:privacy", Icon: imageresIcon(73)},
	{ID: "settings-update", Name: "Windows 更新", Group: "Windows 设置页", Target: "ms-settings:windowsupdate", Icon: imageresIcon(221)},
	{ID: "settings-gaming", Name: "游戏", Group: "Windows 设置页", Hint: "游戏栏、游戏模式。", Target: "ms-settings:gaming", Icon: imageresIcon(283)},
	{ID: "settings-time-language", Name: "时间和语言", Group: "Windows 设置页", Target: "ms-settings:time-language", Icon: imageresIcon(138)},
	{ID: "settings-language", Name: "语言和区域", Group: "Windows 设置页", Target: "ms-settings:regionlanguage", Icon: imageresIcon(119)},
	{ID: "settings-ease-of-access", Name: "辅助功能", Group: "Windows 设置页", Target: "ms-settings:easeofaccess", Icon: imageresIcon(81)},
	{ID: "settings-storage", Name: "存储", Group: "Windows 设置页", Target: "ms-settings:storagesense", Icon: imageresIcon(25)},
	{ID: "settings-default-apps", Name: "默认应用", Group: "Windows 设置页", Target: "ms-settings:defaultapps", Icon: imageresIcon(95)},
	{ID: "settings-clipboard", Name: "剪贴板", Group: "Windows 设置页", Hint: "剪贴板历史记录开关。", Target: "ms-settings:clipboard", Icon: imageresIcon(242)},
	{ID: "settings-multitasking", Name: "多任务", Group: "Windows 设置页", Target: "ms-settings:multitasking", Icon: imageresIcon(282)},
	{ID: "settings-signin", Name: "登录选项", Group: "Windows 设置页", Target: "ms-settings:signin", Icon: imageresIcon(77)},
	{ID: "settings-printers", Name: "打印机和扫描仪", Group: "Windows 设置页", Target: "ms-settings:printers", Icon: imageresIcon(21)},
	{ID: "settings-troubleshoot", Name: "疑难解答", Group: "Windows 设置页", Target: "ms-settings:troubleshoot", Icon: imageresIcon(94)},
	{ID: "settings-remote-desktop", Name: "远程桌面", Group: "Windows 设置页", Target: "ms-settings:remotedesktop", Icon: imageresIcon(20)},
	{ID: "settings-activation", Name: "激活", Group: "Windows 设置页", Target: "ms-settings:activation", Icon: imageresIcon(233)},
	{ID: "settings-about", Name: "关于", Group: "Windows 设置页", Hint: "设备规格、系统版本、重命名电脑。", Target: "ms-settings:about", Icon: imageresIcon(76)},
	{ID: "settings-developers", Name: "开发者选项", Group: "Windows 设置页", Target: "ms-settings:developers", Icon: imageresIcon(63)},
}

var (
	systemCommandIndexOnce sync.Once
	systemCommandIndex     map[string]SystemCommand
)

func indexedSystemCommands() map[string]SystemCommand {
	systemCommandIndexOnce.Do(func() {
		systemCommandIndex = make(map[string]SystemCommand, len(systemCommandLibrary))
		for _, cmd := range systemCommandLibrary {
			systemCommandIndex[cmd.ID] = cmd
		}
	})
	return systemCommandIndex
}

// lookupSystemCommand 按 exe_path 里的写法（sys:<ID>）找出系统命令；不是系统命令或 ID 已不再支持时返回 false。
func lookupSystemCommand(target string) (SystemCommand, bool) {
	target = strings.TrimSpace(target)
	if len(target) <= len(systemCommandPrefix) || !strings.EqualFold(target[:len(systemCommandPrefix)], systemCommandPrefix) {
		return SystemCommand{}, false
	}
	// ID 在库里都是小写；整段写法不区分大小写，查的时候统一转小写。
	cmd, ok := indexedSystemCommands()[strings.ToLower(target[len(systemCommandPrefix):])]
	return cmd, ok
}

// isSystemCommandID 判断一个落库写法（sys:<ID>）是不是库里还有的系统命令。
func isSystemCommandID(target string) bool {
	_, ok := lookupSystemCommand(target)
	return ok
}

// systemCommandTarget 返回一条系统命令落库到 exe_path 的写法。
func systemCommandTarget(cmd SystemCommand) string {
	return systemCommandPrefix + cmd.ID
}

// availableSystemCommands 返回这台电脑上能用的系统命令（标了 Optional 的要先有那个文件）。
func availableSystemCommands() []SystemCommand {
	available := make([]SystemCommand, 0, len(systemCommandLibrary))
	for _, cmd := range systemCommandLibrary {
		if cmd.Optional != "" {
			path, err := expandTargetPath(cmd.Optional)
			if err != nil || !fileExists(path) {
				continue
			}
		}
		available = append(available, cmd)
	}
	return available
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// SystemCommands 把系统命令库交给界面（「添加系统命令」对话框）。Target / Args / Action 不出后端。
func (a *App) SystemCommands() []SystemCommand {
	if !a.pluginActive("ggdesk.system") {
		return nil
	}
	return availableSystemCommands()
}

// AddSystemCommands 把选中的系统命令加进快捷页，返回新加的条数；已经在页里的跳过。
// 它们落在「系统工具」分类里，别名带上英文叫法，搜索时输 shutdown 也能找到「关机」。
func (a *App) AddSystemCommands(ids []string) (int, error) {
	if !a.pluginActive("ggdesk.system") {
		return 0, errPluginInactive
	}
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	existing, err := a.existingTargets()
	if err != nil {
		return 0, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO categories (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories))`, systemCommandCategory); err != nil {
		return 0, err
	}
	added := 0
	now := time.Now().Format(time.RFC3339)
	for _, id := range ids {
		// 界面给的是 ID（lock）；容忍带前缀的写法（sys:lock）。
		cmd, ok := lookupSystemCommand(strings.TrimSpace(id))
		if !ok {
			cmd, ok = lookupSystemCommand(systemCommandPrefix + strings.TrimSpace(id))
		}
		if !ok {
			continue
		}
		key := normalizeTarget(systemCommandTarget(cmd))
		if existing[key] {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO shortcuts (name, exe_path, lnk_path, source_type, args, category, added_at, sort_order, aliases)
			VALUES (?, ?, '', 'system', '', ?, ?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM shortcuts), ?)`,
			cmd.Name, systemCommandTarget(cmd), systemCommandCategory, now, cmd.Aliases); err != nil {
			return added, err
		}
		existing[key] = true
		added++
	}
	if err := tx.Commit(); err != nil {
		return added, err
	}
	return added, nil
}

// withoutSystemCommands 滤掉系统命令：它们不参与自动分类（一律留在「系统工具」）和重复项清理。
func withoutSystemCommands(items []Shortcut) []Shortcut {
	kept := items[:0]
	for _, item := range items {
		if item.SourceType == "system" {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

// executeSystemCommand 执行一条已落库的系统命令。真正动手的是 runSystemCommand（分平台；测试里换成记录器）。
func executeSystemCommand(target string) error {
	cmd, ok := lookupSystemCommand(target)
	if !ok {
		return fmt.Errorf("系统命令 %s 已不再支持，请从快捷页移除后重新添加", strings.TrimSpace(target))
	}
	return runSystemCommand(cmd)
}
