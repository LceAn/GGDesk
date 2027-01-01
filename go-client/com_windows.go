//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// AppRecord 描述一个 UWP / Microsoft Store 应用。
// Name 为显示名，AppID 为 AUMID（如 Microsoft.WindowsCalculator_8wekyb3d8bbwe!App）。
type AppRecord struct {
	Name  string `json:"name"`
	AppID string `json:"appId"`
}

// resolveShortcutsBatch 批量解析多个 .lnk，单次 COM 初始化，性能更优。
// 返回每个 lnk 对应的目标路径（解析失败的为空字符串）。
func resolveShortcutsBatch(lnkPaths []string) []string {
	results := make([]string, len(lnkPaths))
	withComShell(func() { resolveShortcutsInto(lnkPaths, results, nil) })
	return results
}

func scanLinkTargets(paths []string) ([]string, []string) {
	targets, args := make([]string, len(paths)), make([]string, len(paths))
	withComShell(func() { resolveShortcutsInto(paths, targets, args) })
	return targets, args
}

// Reuse one COM apartment and shell for the whole export. Write into a
// private subdirectory first so a concurrent export cannot overwrite a link.
func createShortcutFilesBatch(jobs []lnkJob) (map[int]string, error) {
	failures := make(map[int]string)
	if len(jobs) == 0 {
		return failures, nil
	}
	dir, err := filepath.Abs(filepath.Dir(jobs[0].Path))
	if err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(dir, ".ggdesk-export-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(stage)

	err = errors.New("初始化 Windows 快捷方式服务失败")
	withComShell(func() {
		var shell *ole.IDispatch
		unknown, createErr := oleutil.CreateObject("WScript.Shell")
		if createErr != nil {
			err = createErr
			return
		}
		defer unknown.Release()
		shell, err = unknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return
		}
		defer shell.Release()
		for i, job := range jobs {
			file := filepath.Join(stage, fmt.Sprintf("item-%d.lnk", i))
			if failure := saveScanShortcut(shell, file, job); failure != nil {
				failures[i] = failure.Error()
				os.Remove(file)
			}
		}
	})
	return failures, err
}

func saveScanShortcut(shell *ole.IDispatch, staging string, job lnkJob) error {
	v, err := oleutil.CallMethod(shell, "CreateShortcut", staging)
	if err != nil {
		return err
	}
	defer v.Clear()
	link := v.ToIDispatch()
	if link == nil {
		return errors.New("Windows 未创建快捷方式对象")
	}
	properties := [][2]string{{"TargetPath", job.Target}, {"Arguments", job.Args}}
	if filepath.IsAbs(job.Target) && !strings.HasPrefix(job.Target, `\\`) {
		if info, err := os.Stat(job.Target); err != nil || info.IsDir() {
			return errors.New("目标文件已失效，请重新扫描")
		}
		properties = append(properties, [2]string{"WorkingDirectory", filepath.Dir(job.Target)}, [2]string{"IconLocation", job.Target})
	}
	for _, prop := range properties {
		value, err := oleutil.PutProperty(link, prop[0], prop[1])
		if err != nil {
			return err
		}
		if value != nil {
			value.Clear()
		}
	}
	saved, err := oleutil.CallMethod(link, "Save")
	if err != nil {
		return err
	}
	if saved != nil {
		saved.Clear()
	}

	from, err := windows.UTF16PtrFromString(staging)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(job.Path)
	if err != nil {
		return err
	}
	// MoveFile, unlike os.Rename, fails if another writer claimed the name.
	return windows.MoveFile(from, to)
}

// resolveShortcutsInto 在已初始化 COM 的线程上逐个解析 .lnk；调用方负责线程与 COM 环境。
func resolveShortcutsInto(lnkPaths []string, results, args []string) {
	unknown, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return
	}
	defer unknown.Release()

	shell, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return
	}
	defer shell.Release()

	for i, lnk := range lnkPaths {
		if _, err := os.Stat(lnk); err != nil {
			continue
		}
		scVariant, err := oleutil.CallMethod(shell, "CreateShortcut", lnk)
		if err != nil {
			continue
		}
		sc := scVariant.ToIDispatch()
		if sc == nil {
			scVariant.Clear()
			continue
		}
		targetVariant, err := oleutil.GetProperty(sc, "TargetPath")
		if err == nil {
			results[i] = strings.TrimSpace(targetVariant.ToString())
			targetVariant.Clear()
		}
		if args != nil && results[i] != "" {
			if v, err := oleutil.GetProperty(sc, "Arguments"); err == nil {
				args[i] = strings.TrimSpace(v.ToString())
				v.Clear()
			}
		}
		// 仅 Clear VARIANT（会 Release 内部 dispatch），不再单独 Release sc。
		scVariant.Clear()
	}
}

// enumerateUWPApps 通过 Shell.Application 枚举 shell:AppsFolder，
// 返回已安装的 UWP / Microsoft Store 应用列表。
// 对应 Python core_discovery.py 的 scan_uwp_apps。
func enumerateUWPApps() (apps []AppRecord, err error) {
	apps = []AppRecord{}
	withComShell(func() { apps, err = enumerateUWPAppsInSTA() })
	return apps, err
}

// enumerateUWPAppsInSTA 在已初始化 COM 的线程上枚举 AppsFolder；调用方负责线程与 COM 环境。
// 只返回真正的应用包（AUMID 形态：PackageFamilyName!AppId）。
func enumerateUWPAppsInSTA() ([]AppRecord, error) {
	items, err := appsFolderItemsInSTA()
	if err != nil {
		return nil, err
	}
	apps := []AppRecord{}
	for _, item := range items {
		// 系统残留项（如空名 / 以 "Microsoft.SharePoint" 之类的框架）会被 AUMID 形态过滤。
		if strings.Contains(item.AppID, "!") || strings.HasPrefix(item.AppID, "windowsCommunications") {
			apps = append(apps, item)
		}
	}
	return apps, nil
}

// appsFolderItemIDs 返回 shell:AppsFolder 里当前全部条目的 ID 集合。
// 开始菜单里的桌面程序、已卸载应用的残留项都在这里见分晓：ID 不在集合里，入口就已经不存在了。
// known=false 表示枚举失败或一枚条目都没拿到，调用方此时不该据此下结论。
func appsFolderItemIDs() (ids map[string]bool, known bool) {
	ids = map[string]bool{}
	withComShell(func() {
		items, err := appsFolderItemsInSTA()
		if err != nil || len(items) == 0 {
			return
		}
		for _, item := range items {
			ids[item.AppID] = true
		}
		known = true
	})
	return ids, known
}

// appsFolderItemsInSTA 枚举 shell:AppsFolder 的全部条目（显示名 + ID）；调用方负责线程与 COM 环境。
// ID 的形态很多：应用包是 PackageFamilyName!AppId，开始菜单里的桌面程序是它的解析路径。
func appsFolderItemsInSTA() ([]AppRecord, error) {
	unknown, err := oleutil.CreateObject("Shell.Application")
	if err != nil {
		return nil, fmt.Errorf("创建 Shell.Application: %w", err)
	}
	defer unknown.Release()

	shell, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, fmt.Errorf("查询 IDispatch: %w", err)
	}
	defer shell.Release()

	// NameSpace("shell:AppsFolder") -> Folder 对象。
	folderVariant, err := oleutil.CallMethod(shell, "NameSpace", "shell:AppsFolder")
	if err != nil {
		return nil, fmt.Errorf("NameSpace AppsFolder: %w", err)
	}
	defer folderVariant.Clear()

	folder := folderVariant.ToIDispatch()
	if folder == nil {
		return nil, errors.New("AppsFolder 为空")
	}

	// folder.Items() -> FolderItems 集合。
	itemsVariant, err := oleutil.CallMethod(folder, "Items")
	if err != nil {
		return nil, fmt.Errorf("Items: %w", err)
	}
	defer itemsVariant.Clear()

	items := itemsVariant.ToIDispatch()
	if items == nil {
		return nil, errors.New("FolderItems 为空")
	}

	// 通过 Count + Item 逐个枚举（比 ForEach 在 go-ole 里更稳）。
	countVariant, err := oleutil.GetProperty(items, "Count")
	if err != nil {
		return nil, fmt.Errorf("读取 Count: %w", err)
	}
	count := int(countVariant.Val)
	countVariant.Clear()

	records := []AppRecord{}
	for i := 0; i < count; i++ {
		// Item 是带参数的方法，必须按方法调用：按属性读取会报"找不到成员"，整份列表悄悄变成空的。
		itemVariant, err := oleutil.CallMethod(items, "Item", i)
		if err != nil {
			continue
		}
		item := itemVariant.ToIDispatch()
		if item == nil {
			itemVariant.Clear()
			continue
		}

		// Name: 显示名（如 "计算器"）。
		// Path: 对 UWP 是 AUMID（如 Microsoft.WindowsCalculator_...!App）。
		name := dispatchString(item, "Name")
		path := dispatchString(item, "Path")
		if strings.TrimSpace(name) != "" && strings.TrimSpace(path) != "" {
			records = append(records, AppRecord{Name: name, AppID: path})
		}
		// 仅 Clear VARIANT（会 Release 内部 dispatch），不再单独 Release item。
		itemVariant.Clear()
	}
	return records, nil
}

// dispatchString 安全读取 IDispatch 的字符串属性。
func dispatchString(disp *ole.IDispatch, name string) string {
	if disp == nil {
		return ""
	}
	v, err := oleutil.GetProperty(disp, name)
	if err != nil {
		return ""
	}
	defer v.Clear()
	return v.ToString()
}

// shortcutIconSource 读出快捷方式的图标来源：返回「资源文件, 序号」。
// 快捷方式单独设了图标就用它，否则用它的目标文件（序号 0）。
func shortcutIconSource(lnk string) (location string, index int) {
	location, index, _ = shortcutIconPaths(lnk)
	return location, index
}

func shortcutIconPaths(lnk string) (location string, index int, target string) {
	withComShell(func() {
		unknown, err := oleutil.CreateObject("WScript.Shell")
		if err != nil {
			return
		}
		defer unknown.Release()
		shell, err := unknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return
		}
		defer shell.Release()
		scVariant, err := oleutil.CallMethod(shell, "CreateShortcut", lnk)
		if err != nil {
			return
		}
		sc := scVariant.ToIDispatch()
		if sc == nil {
			scVariant.Clear()
			return
		}
		defer scVariant.Clear()
		target = strings.TrimSpace(strings.Trim(dispatchString(sc, "TargetPath"), `"`))
		if file, idx, ok := parseIconLocation(dispatchString(sc, "IconLocation")); ok {
			location, index = file, idx
			return
		}
		location, index = target, 0
	})
	return location, index, target
}

// parseIconLocation 解析 "C:\app\app.exe,3" 形态；只有序号没有文件时视为未设置。
func parseIconLocation(value string) (string, int, bool) {
	file := strings.TrimSpace(value)
	index := 0
	if comma := strings.LastIndexByte(file, ','); comma >= 0 && !strings.HasSuffix(file, `"`) {
		parsed, err := strconv.Atoi(strings.TrimSpace(file[comma+1:]))
		if err != nil {
			return "", 0, false
		}
		file = file[:comma]
		index = parsed
	}
	file = strings.Trim(strings.TrimSpace(file), `"`)
	return file, index, file != ""
}

// expandStartMenuRoots 返回开始菜单的两个 Program 目录（用户级 + 系统级）。
func expandStartMenuRoots() []string {
	roots := []string{}
	programData := os.Getenv("ProgramData")
	if programData != "" {
		roots = append(roots, filepath.Join(programData, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	appData := os.Getenv("APPDATA")
	if appData != "" {
		roots = append(roots, filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	return roots
}
