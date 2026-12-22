//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procTestGetLastInputInfo = user32.NewProc("GetLastInputInfo")
	procTestGetTickCount     = kernel32.NewProc("GetTickCount")
)

type lastInputInfo struct {
	Size uint32
	Time uint32
}

// userIdleTime 报告用户多久没动鼠标键盘了。要在真实桌面 / 任务栏上做实验的测试靠它避开用户正在用电脑的时候。
func userIdleTime() time.Duration {
	info := lastInputInfo{Size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	if ret, _, _ := procTestGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ret == 0 {
		return 0
	}
	ticks, _, _ := procTestGetTickCount.Call()
	// uint32 的减法自己会绕过 49.7 天一次的回绕。
	return time.Duration(uint32(ticks)-info.Time) * time.Millisecond
}

// makeRealShortcut 用系统自己的接口写一个真正的 .lnk 文件。
func makeRealShortcut(t *testing.T, link, target string) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "make-shortcut.ps1")
	if err := os.WriteFile(script, []byte("param($link, $target)\n$s = (New-Object -ComObject WScript.Shell).CreateShortcut($link)\n$s.TargetPath = $target\n$s.Save()\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, link, target).CombinedOutput(); err != nil {
		t.Fatalf("写快捷方式失败：%v\n%s", err, out)
	}
}

func touchFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestTaskbarPinTargetFor(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "应用", "tool.exe")
	touchFile(t, program)
	link := filepath.Join(dir, "开始菜单", "我的工具.lnk")
	touchFile(t, link)

	// 本来就是从 .lnk 来的：原样拿这个 .lnk 去固定，名字用它自己的文件名。
	target, err := taskbarPinTargetFor(Shortcut{Name: "我的工具", LnkPath: link, ExePath: program, SourceType: "lnk"})
	if err != nil || target.link != link || target.name != "我的工具" || len(target.check) != 2 {
		t.Errorf("现成的快捷方式：%+v, %v", target, err)
	}
	// 只有程序路径：现做一个快捷方式，带上参数和工作目录，名字用 GGDesk 里的名称。
	target, err = taskbarPinTargetFor(Shortcut{Name: "工具 (便携版)", ExePath: program, Args: "--mini", SourceType: "exe"})
	if err != nil || target.link != "" || target.target != program || target.args != "--mini" || target.workDir != filepath.Dir(program) || target.name != "工具 (便携版)" {
		t.Errorf("只有程序路径：%+v, %v", target, err)
	}
	// 应用列表（开始菜单）里扫进来的条目：路径可能是带 {已知目录} 前缀的真实路径。
	target, err = taskbarPinTargetFor(Shortcut{Name: "Application Verifier (X64)", ExePath: `{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\notepad.exe`, SourceType: "uwp"})
	if err != nil || target.appID != "" || !strings.EqualFold(target.target, notepadPath()) || target.name != "Application Verifier (X64)" {
		t.Errorf("应用列表里的程序路径：%+v, %v", target, err)
	}
	// 应用列表里存的是应用标识的：做一个带应用标识的快捷方式去固定。
	target, err = taskbarPinTargetFor(Shortcut{Name: "计算器: 好*用", ExePath: `Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`, SourceType: "uwp"})
	if err != nil || target.appID != `Microsoft.WindowsCalculator_8wekyb3d8bbwe!App` || target.target != "" || target.name != "计算器_ 好_用" {
		t.Errorf("应用标识：%+v, %v", target, err)
	}
	// .lnk 已经不在了：退回去按程序固定。
	target, err = taskbarPinTargetFor(Shortcut{Name: "工具", LnkPath: filepath.Join(dir, "没了.lnk"), ExePath: program})
	if err != nil || target.link != "" || target.target != program {
		t.Errorf("快捷方式文件没了：%+v, %v", target, err)
	}
	for _, c := range []struct {
		shortcut Shortcut
		want     string
	}{
		{Shortcut{Name: "锁屏", ExePath: "lock", SourceType: "system"}, "系统命令"},
		{Shortcut{Name: "搜索", ExePath: "https://example.com", SourceType: "url"}, "网页"},
		{Shortcut{Name: "设置", ExePath: `steam://rungameid/3419430`, SourceType: "uwp"}, "固定不了"},
		{Shortcut{Name: "丢了", ExePath: `{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\no-such-tool.exe`, SourceType: "uwp"}, "不在原来的位置"},
		{Shortcut{Name: "空的"}, "没有可以固定"},
		{Shortcut{Name: "丢了", ExePath: filepath.Join(dir, "不存在.exe")}, "不在原来的位置"},
		{Shortcut{Name: "文件夹", ExePath: dir}, "不在原来的位置"},
	} {
		state, err := taskbarPinStateFor(c.shortcut)
		if err != nil || state.Supported != true || state.CanPin || !strings.Contains(state.Reason, c.want) {
			t.Errorf("%s：得到 %+v, %v，应当说「%s」", c.shortcut.Name, state, err, c.want)
		}
	}
}

func TestSanitizeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"微信":                    "微信",
		`a/b\c:d*e?f"g<h>i|j`:   "a_b_c_d_e_f_g_h_i_j",
		"  名字...  ":             "名字",
		"...":                   "程序",
		"":                      "程序",
		"a\x01b":                "a_b",
		strings.Repeat("长", 80): strings.Repeat("长", taskbarPinNameMax),
	} {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("sanitizeFileName(%q) = %q，应为 %q", in, got, want)
		}
	}
	if got := taskbarPinName(`C:\Tools\tool.exe`, "工具箱"); got != "工具箱" {
		t.Errorf("程序的名字该用 GGDesk 里的名称，得到 %q", got)
	}
	if got := taskbarPinName(`C:\Tools\我的工具.lnk`, "随便"); got != "我的工具" {
		t.Errorf("快捷方式的名字该用它自己的文件名，得到 %q", got)
	}
}

// 任务栏目录里已经有同名的快捷方式时换一个名字，别把人家固定着的盖掉。
func TestTaskbarPinFreeName(t *testing.T) {
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	target := taskbarPinTarget{name: "工具"}
	if got := target.freeName(); got != "工具" {
		t.Fatalf("目录里没有同名的时候该用原名，得到 %q", got)
	}
	touchFile(t, filepath.Join(taskbarLinkFolder(), "工具.lnk"))
	if got := target.freeName(); got != "工具 (2)" {
		t.Errorf("有同名的该加序号，得到 %q", got)
	}
	touchFile(t, filepath.Join(taskbarLinkFolder(), "工具 (2).lnk"))
	if got := target.freeName(); got != "工具 (3)" {
		t.Errorf("序号被占了往后排，得到 %q", got)
	}
}

// 读得懂系统写的 .lnk：指向哪里。
func TestShellLinkTargetPathReadsRealShortcut(t *testing.T) {
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	link := filepath.Join(t.TempDir(), "记事本.lnk")
	makeRealShortcut(t, link, notepad)
	if got := shellLinkTargetPath(link); !strings.EqualFold(got, notepad) {
		t.Errorf("快捷方式指向 %q，应为 %q", got, notepad)
	}
	if !taskbarLinkPointsTo(link, strings.ToUpper(notepad)) || taskbarLinkPointsTo(link, link) {
		t.Errorf("判断快捷方式指向谁不对")
	}
	if got := shellLinkTargetPath(filepath.Join(t.TempDir(), "没有.lnk")); got != "" {
		t.Errorf("读不存在的快捷方式应当得到空，得到 %q", got)
	}
	// 现做一个快捷方式对象（不落盘）也读得回它指向的程序。COM 对象要在初始化了 COM 的那段里用完。
	fresh, err := "", error(nil)
	withComShell(func() {
		obj, err := taskbarPinShellLink(taskbarPinTarget{target: notepad, args: "/A", workDir: filepath.Dir(notepad)})
		if err != nil {
			return
		}
		defer iunknownRelease(obj)
		fresh = shellLinkPath(obj)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(fresh, notepad) {
		t.Errorf("现做的快捷方式指向 %q，应为 %q", fresh, notepad)
	}
	// 现成的 .lnk 读进来之后还是指向原来的程序。
	withComShell(func() {
		obj, err := taskbarPinShellLink(taskbarPinTarget{link: link})
		if err != nil {
			return
		}
		defer iunknownRelease(obj)
		fresh = shellLinkPath(obj)
	})
	if !strings.EqualFold(fresh, notepad) {
		t.Errorf("读进来的快捷方式指向 %q，应为 %q", fresh, notepad)
	}
	if _, err := taskbarPinShellLink(taskbarPinTarget{link: filepath.Join(t.TempDir(), "没有这个.lnk")}); err == nil {
		t.Errorf("读不存在的快捷方式应当报错")
	}
}

func notepadPath() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
}

// 给快捷方式写上应用标识之后再读回来。
func TestShellLinkAppIDRoundTrip(t *testing.T) {
	appID := "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App"
	read := ""
	withComShell(func() {
		obj, err := taskbarPinShellLink(taskbarPinTarget{appID: appID})
		if err != nil {
			t.Fatal(err)
		}
		defer iunknownRelease(obj)
		read = shellLinkAppID(obj)
	})
	if read != appID {
		t.Errorf("应用标识写的是 %q，读回来 %q", appID, read)
	}
	// 普通程序的快捷方式上没有应用标识。
	link := filepath.Join(t.TempDir(), "记事本.lnk")
	makeRealShortcut(t, link, notepadPath())
	appID2 := ""
	withComShell(func() {
		obj, err := taskbarPinShellLink(taskbarPinTarget{link: link})
		if err != nil {
			t.Fatal(err)
		}
		defer iunknownRelease(obj)
		appID2 = shellLinkAppID(obj)
	})
	if appID2 != "" {
		t.Errorf("普通程序的快捷方式不该有应用标识，读到 %q", appID2)
	}
}

var procTestPSGetPropertyKeyFromName = windows.NewLazySystemDLL("propsys.dll").NewProc("PSGetPropertyKeyFromName")

func keyText(key propertyKey) string {
	g := key.FormatID
	return fmt.Sprintf("%08X-%04X-%04X-%X,%d", g.Data1, g.Data2, g.Data3, g.Data4, key.ID)
}

// 应用标识那个属性的 key 抄错一位就全盘皆错（用户自己固定的程序一个都认不出来）：拿系统按名字解析出来的对一遍。
func TestAppUserModelIDKeyMatchesSystem(t *testing.T) {
	name, err := syscall.UTF16PtrFromString("System.AppUserModel.ID")
	if err != nil {
		t.Fatal(err)
	}
	var key propertyKey
	ret, _, _ := procTestPSGetPropertyKeyFromName.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&key)))
	if hr := int32(ret); hr < 0 {
		t.Fatalf("系统不认识 System.AppUserModel.ID：0x%08X", uint32(hr))
	}
	if key != pkeyAppUserModelID {
		t.Errorf("System.AppUserModel.ID 的 key 记错了：系统说是 %s，代码里是 %s", keyText(key), keyText(pkeyAppUserModelID))
	}
}

func sortedLinkPaths() []string {
	paths := taskbarLinkPaths()
	sort.Strings(paths)
	return paths
}

func sameLinkPaths(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 只读：用户自己固定的那几个程序——按任务栏目录里的快捷方式问、按它指向的 exe 问，「固定了没有」是不是都认得。
// 这决定了「现状」查得准不准、取消固定找不找得到原条目。不改任务栏，用户正在用电脑时也可以跑。
//
//	GGDESK_PIN_LIVE_READ=1 go test -count=1 -run TestTaskbarPinLiveReadOnly -v .
func TestTaskbarPinLiveReadOnly(t *testing.T) {
	if os.Getenv("GGDESK_PIN_LIVE_READ") != "1" {
		t.Skip("设 GGDESK_PIN_LIVE_READ=1 才读真实的任务栏固定列表")
	}
	for _, link := range sortedLinkPaths() {
		target := shellLinkTargetPath(link)
		byLink, _ := taskbarPinnedNow(taskbarPinTarget{check: []string{link}})
		byTarget := "（它不指向文件）"
		if target != "" {
			yes, err := taskbarPinnedNow(taskbarPinTarget{check: []string{target}})
			byTarget = yesText(yes, err)
		}
		// 只知道程序路径的一条快捷方式，也得认出它其实已经固定了。
		if target != "" {
			state, _ := taskbarPinStateFor(Shortcut{Name: filepath.Base(link), ExePath: target, SourceType: "exe"})
			byTarget += "，按 GGDesk 的查法=" + yesText(state.Pinned, nil)
		}
		t.Logf("%-26s 按快捷方式问=%s  按程序问=%s  → %s", filepath.Base(link), yesText(byLink, nil), byTarget, target)
		// 只知道应用标识的一条快捷方式（应用列表里的条目就是这样存的）同理。
		appID := shellLinkAppIDPath(link)
		if appID == "" {
			appID = "（没有应用标识）"
		}
		yes, err := taskbarPinnedNow(taskbarPinTarget{appID: appID})
		t.Logf("%-26s 应用标识=%s  按应用标识问=%s", filepath.Base(link), appID, yesText(yes, err))
	}
	// 一个肯定没固定的系统程序。
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if pinned, err := taskbarPinnedNow(taskbarPinTarget{check: []string{notepad}}); pinned || err != nil {
		t.Errorf("记事本不该是固定的：%v %v", pinned, err)
	}
}

func yesText(yes bool, err error) string {
	if err != nil {
		return "出错(" + err.Error() + ")"
	}
	if yes {
		return "是"
	}
	return "否"
}

// 走正式的代码在真实的任务栏上固定一次、再取消一次：一条快捷方式是现成的 .lnk，一条只有程序路径，两条是应用列表里的条目
// （其中一种存的是应用标识）。只在电脑空闲、并且用 GGDESK_PIN_LAB=1 点名时才跑；结束时任务栏必须和开始时一模一样。
//
//	GGDESK_PIN_LAB=1 go test -count=1 -run TestTaskbarPinLiveRoundTrip -v .
func TestTaskbarPinLiveRoundTrip(t *testing.T) {
	if os.Getenv("GGDESK_PIN_LAB") != "1" {
		t.Skip("设 GGDESK_PIN_LAB=1 才在真实的任务栏上固定 / 取消固定")
	}
	if idle := userIdleTime(); idle < 2*time.Minute {
		t.Skipf("有人在用电脑（空闲 %s），不动任务栏", idle)
	}
	labDir := filepath.Join(os.TempDir(), "ggdesk-smoke", "pin-lab")
	if err := os.MkdirAll(labDir, 0755); err != nil {
		t.Fatal(err)
	}
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	link := filepath.Join(labDir, "GGDeskPinLab.lnk")
	makeRealShortcut(t, link, notepad)
	before := sortedLinkPaths()
	// 走一步（固定 / 取消固定），等它做完，核对；固定没成就把它在任务栏目录里留下的东西收掉。
	try := func(label string, target taskbarPinTarget, want bool) bool {
		t.Helper()
		started := time.Now()
		opErr := taskbarPinApply(target, want)
		if !taskbarSettled(target, want) {
			t.Errorf("%s：%s没成（%v，用了 %s）", label, pinText(want), opErr, time.Since(started).Round(time.Millisecond))
			if want {
				taskbarUndoPinAttempt(before, target)
			}
			return false
		}
		t.Logf("%s：%s了，用了 %s；任务栏目录里多了：%s", label, pinText(want), time.Since(started).Round(time.Millisecond),
			strings.Join(newLinkNames(before, sortedLinkPaths()), " | "))
		return true
	}
	cases := []struct {
		label    string
		shortcut Shortcut
	}{
		{"现成的 .lnk", Shortcut{Name: "GGDeskPinLab", LnkPath: link, ExePath: notepad, SourceType: "lnk"}},
		{"只有程序路径", Shortcut{Name: "GGDeskPinLab", ExePath: notepad, SourceType: "exe"}},
		// 应用列表里的条目：路径带着 {已知目录} 前缀 / 存的是应用标识（这里用「设置」）。
		{"应用列表里的程序路径", Shortcut{Name: "GGDeskPinLab", ExePath: `{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\notepad.exe`, SourceType: "uwp"}},
		{"应用列表里的应用标识", Shortcut{Name: "GGDeskPinLab 设置", ExePath: labSettingsAppID, SourceType: "uwp"}},
	}
	for _, c := range cases {
		state, stateErr := taskbarPinStateFor(c.shortcut)
		target, err := taskbarPinTargetFor(c.shortcut)
		if err != nil || stateErr != nil || !state.CanPin || state.Pinned {
			t.Errorf("%s：一开始的状态不对：%+v %v %v", c.label, state, err, stateErr)
			continue
		}
		if try(c.label, target, true) {
			try(c.label, target, false)
		}
	}
	if after := sortedLinkPaths(); !sameLinkPaths(before, after) {
		// 实验多出来的快捷方式收掉，再看任务栏回到原样没有。
		for _, path := range newLinkNames(before, after) {
			t.Logf("收尾：删 %s", path)
			_ = os.Remove(path)
		}
		time.Sleep(2 * time.Second)
		if final := sortedLinkPaths(); !sameLinkPaths(before, final) {
			t.Errorf("任务栏没有恢复成实验之前的样子\n之前: %v\n之后: %v", before, final)
		}
	}
}

func pinText(want bool) string {
	if want {
		return "固定"
	}
	return "取消固定"
}

// newLinkNames 是 after 里那些 before 没有的（完整路径）。
func newLinkNames(before, after []string) []string {
	names := []string{}
	for _, path := range after {
		if !taskbarLinkListHas(before, path) {
			names = append(names, path)
		}
	}
	return names
}

// labSettingsAppID 是「设置」的应用标识，哪台 Windows 10 / 11 上都有。
const labSettingsAppID = "windows.immersivecontrolpanel_cw5n1h2txyewy!microsoft.windows.immersivecontrolpanel"

// 应用列表条目的名字解析得出条目标识；照这个做出来的快捷方式带着条目标识和应用标识（和开始菜单里这些应用的条目一样）。
// 不碰任务栏。
func TestShellLinkAppIDCarriesIDList(t *testing.T) {
	if appsFolderItem("Chrome") != `shell:AppsFolder\Chrome` {
		t.Errorf("应用列表条目的名字不对：%q", appsFolderItem("Chrome"))
	}
	var pidl, obj unsafe.Pointer
	parseErr, linkErr := error(nil), error(nil)
	withComShell(func() {
		pidl, parseErr = pidlFromDisplayName(appsFolderItem(labSettingsAppID))
		obj, linkErr = taskbarPinShellLink(taskbarPinTarget{name: "设置", appID: labSettingsAppID})
	})
	if parseErr != nil || pidl == nil {
		t.Fatalf("解析「设置」失败：%v", parseErr)
	}
	windows.CoTaskMemFree(pidl)
	if linkErr != nil || obj == nil {
		t.Fatalf("做快捷方式失败：%v", linkErr)
	}
	withComShell(func() {
		defer iunknownRelease(obj)
		var idList unsafe.Pointer
		syscall.Syscall(iunknownVtable(obj, 4), 2, uintptr(obj), uintptr(unsafe.Pointer(&idList)), 0) // GetIDList
		if idList == nil {
			t.Error("快捷方式里没有条目标识")
		}
		windows.CoTaskMemFree(idList)
		if got := shellLinkAppID(obj); got != labSettingsAppID {
			t.Errorf("应用标识写的是 %q，读回来 %q", labSettingsAppID, got)
		}
	})
}

// 固定没成要收尾：认得出任务栏目录里哪条快捷方式是「它的」。不碰任务栏，快捷方式都放在临时目录里。
func TestTaskbarLinkBelongs(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "记事本.lnk")
	other := filepath.Join(dir, "别的.lnk")
	makeRealShortcut(t, mine, notepadPath())
	makeRealShortcut(t, other, filepath.Join(os.Getenv("SystemRoot"), "System32", "calc.exe"))
	if !taskbarLinkBelongs(mine, taskbarPinTarget{target: notepadPath()}) || taskbarLinkBelongs(other, taskbarPinTarget{target: notepadPath()}) {
		t.Error("按程序认快捷方式认错了")
	}
	if !taskbarLinkBelongs(mine, taskbarPinTarget{link: mine}) || taskbarLinkBelongs(other, taskbarPinTarget{link: mine}) {
		t.Error("按文件认快捷方式认错了")
	}
	withAppID := filepath.Join(dir, "带应用标识.lnk")
	withComShell(func() {
		obj, err := taskbarPinShellLink(taskbarPinTarget{appID: labSettingsAppID})
		if err != nil {
			t.Error(err)
			return
		}
		defer iunknownRelease(obj)
		if err := saveShellLink(obj, withAppID); err != nil {
			t.Error(err)
		}
	})
	if !taskbarLinkBelongs(withAppID, taskbarPinTarget{appID: labSettingsAppID}) {
		t.Error("按应用标识认快捷方式认错了")
	}
	if taskbarLinkBelongs(withAppID, taskbarPinTarget{appID: "别的"}) || taskbarLinkBelongs(mine, taskbarPinTarget{appID: labSettingsAppID}) {
		t.Error("不是它的也认成它的了")
	}
	list := []string{"a", "b"}
	if !taskbarLinkListHas(list, "b") || taskbarLinkListHas(list, "c") {
		t.Error("taskbarLinkListHas 认错了")
	}
}

// saveShellLink 把做好的快捷方式存成文件。
func saveShellLink(obj unsafe.Pointer, path string) error {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	persist, err := shellLinkPersistFile(obj)
	if err != nil {
		return err
	}
	defer iunknownRelease(persist)
	ret, _, _ := syscall.Syscall(iunknownVtable(persist, 6), 3, uintptr(persist), uintptr(unsafe.Pointer(ptr)), 1) // IPersistFile::Save
	if hr := int32(ret); hr < 0 {
		return fmt.Errorf("IPersistFile::Save: 0x%08X", uint32(hr))
	}
	return nil
}
