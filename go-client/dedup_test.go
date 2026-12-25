package main

import (
	"slices"
	"testing"
)

// 重复项的判定宁可漏报也不能误报：分析出来的每一组默认都是勾着待清理的。
// 这里的「不算」全是从一份真实的快捷方式库里抄下来的误报——以前它们被归成一组，一点「清理」就少一个启动入口。
func TestLooksSimilarOnlyFlagsTheSameProgram(t *testing.T) {
	jetBrains := func(product string) DuplicateItem {
		return DuplicateItem{Name: product + " 2025.2.4", ExePath: `D:\Win\JetBrains\` + product + ` 2025.2.4\bin\` + product + "64.exe"}
	}
	cases := []struct {
		name    string
		a, b    DuplicateItem
		similar bool
	}{
		// ---- 同一个程序的两个入口 ----
		{"只差版本号", DuplicateItem{Name: "Clion 2025.2.4", ExePath: `D:\JetBrains\clion64.exe`}, DuplicateItem{Name: "CLion", ExePath: `D:\JetBrains\clion64.exe`}, true},
		{"差着版本和位数，主程序相同", DuplicateItem{Name: "7-Zip 23.01 (x64)", ExePath: `C:\Program Files\7-Zip\7zFM.exe`}, DuplicateItem{Name: "7-Zip", ExePath: `C:\Program Files\7-Zip\7zFM.exe`}, true},
		{"带版本号的和没带版本号的", DuplicateItem{Name: "Chrome 118", ExePath: `C:\Chrome\chrome.exe`}, DuplicateItem{Name: "Chrome", ExePath: `C:\Chrome\chrome.exe`}, true},
		{"同一个工具的两种叫法", DuplicateItem{Name: "Application Verifier (WOW)", ExePath: `C:\System32\appverif.exe`}, DuplicateItem{Name: "Application Verifier (x64)", ExePath: `C:\System32\appverif.exe`}, true},
		{"名字是另一个的一部分，同一个主程序", DuplicateItem{Name: "Google Chrome", ExePath: `C:\Program Files\Google\Chrome\Application\chrome.exe`}, DuplicateItem{Name: "Chrome", ExePath: `C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`}, true},
		{"同一个主程序，名字说法不同", DuplicateItem{Name: "Visual Studio Code", ExePath: `C:\Users\a\AppData\Local\Programs\Microsoft VS Code\Code.exe`}, DuplicateItem{Name: "VS Code", ExePath: `D:\VSCode\Code.exe`}, true},
		{"多词的名字打错一个词", DuplicateItem{Name: "Visual Studo Code", ExePath: `D:\a\Code.exe`}, DuplicateItem{Name: "Visual Studio Code", ExePath: `D:\b\Code.exe`}, true},
		{"单个词的名字差一个字母", DuplicateItem{Name: "Telegram", ExePath: `D:\a\Telegram.exe`}, DuplicateItem{Name: "Telegran", ExePath: `D:\a\Telegram.exe`}, true},
		{"带加号的版本和同一个程序", DuplicateItem{Name: "Notepad++ 8.6.4", ExePath: `D:\npp\notepad++.exe`}, DuplicateItem{Name: "Notepad++", ExePath: `D:\npp\notepad++.exe`}, true},
		{"中文和英文叫法里有共同的词，同一个主程序", DuplicateItem{Name: "腾讯 QQ 音乐", ExePath: `D:\Tencent\QQMusic\QQMusic.exe`}, DuplicateItem{Name: "QQ音乐", ExePath: `D:\Tencent\QQMusic\QQMusic.exe`}, true},

		// ---- 不同的程序，以前算重复 ----
		{"同一版本号的 JetBrains 全家桶", jetBrains("CLion"), jetBrains("GoLand"), false},
		{"同一版本号的 JetBrains 全家桶（二）", jetBrains("PhpStorm"), jetBrains("PyCharm"), false},
		{"短的英文名碰巧像", DuplicateItem{Name: "Codex", ExePath: "OpenAI.Codex_2p2nqsrdc76g0!App"}, DuplicateItem{Name: "Comet", ExePath: "Comet.ZURL2!App"}, false},
		{"短的英文名碰巧像（二）", DuplicateItem{Name: "Cubox", ExePath: "pro.cubox.desktop"}, DuplicateItem{Name: "Xbox", ExePath: "Microsoft.GamingApp_8wekyb3d8bbwe!App"}, false},
		{"password 里有 word", DuplicateItem{Name: "1Password", ExePath: "Agilebits_1Password_awmvd953whsfe!App"}, DuplicateItem{Name: "Word", ExePath: "Microsoft.Office.WINWORD.EXE.15"}, false},
		{"X for Visual Studio 不是 Visual Studio", DuplicateItem{Name: "Blend for Visual Studio 2022", ExePath: "Blend_91b297e9!App"}, DuplicateItem{Name: "Visual Studio 2022", ExePath: "Microsoft.VisualStudio.Community.Msix!App"}, false},
		{"各架构的开发者命令提示各是各的", DuplicateItem{Name: "x64 Native Tools Command Prompt for VS 2022", ExePath: `C:\VC\Auxiliary\Build\vcvars64.bat`}, DuplicateItem{Name: "x86 Native Tools Command Prompt for VS 2022", ExePath: `C:\VC\Auxiliary\Build\vcvars32.bat`}, false},
		{"开发者命令提示和开发者 PowerShell", DuplicateItem{Name: "Developer Command Prompt for VS 2022", ExePath: `C:\Common7\Tools\VsDevCmd.bat`}, DuplicateItem{Name: "Developer PowerShell for VS 2022", ExePath: `C:\Common7\Tools\Microsoft.VisualStudio.DevShell.dll`}, false},
		{"Notepad++ 不是 Notepad", DuplicateItem{Name: "Notepad++", ExePath: `D:\npp\notepad++.exe`}, DuplicateItem{Name: "Notepad", ExePath: `C:\Windows\notepad.exe`}, false},
		{"Chrome 不是 Chromium", DuplicateItem{Name: "Chrome", ExePath: `C:\Chrome\chrome.exe`}, DuplicateItem{Name: "Chromium", ExePath: `C:\Chromium\chromium.exe`}, false},
		{"工具和它的帮助文件", DuplicateItem{Name: "Application Verifier", ExePath: `C:\System32\appverif.exe`}, DuplicateItem{Name: "Application Verifier Help", ExePath: `C:\System32\appverif.chm`}, false},
		{"主程序是大家共用的文件名", DuplicateItem{Name: "卸载 甲", ExePath: `C:\甲\uninstall.exe`}, DuplicateItem{Name: "卸载 乙", ExePath: `C:\乙\uninstall.exe`}, false},
		{"名字里带数字的产品名和它后面的通名", DuplicateItem{Name: "115浏览器", ExePath: `D:\115\115browser.exe`}, DuplicateItem{Name: "浏览器", ExePath: `D:\Chrome\chrome.exe`}, false},
		{"主程序名太短说明不了问题", DuplicateItem{Name: "QQ", ExePath: "QQScLauncher"}, DuplicateItem{Name: "腾讯 QQ", ExePath: "TIM"}, false},
		{"名字里只剩下版本号", DuplicateItem{Name: "1.1.1.1", ExePath: `C:\Cloudflare\Cloudflare WARP.exe`}, DuplicateItem{Name: "1.1.1.2", ExePath: `C:\Other\Other.exe`}, false},
		{"多年份的不同版本", DuplicateItem{Name: "AutoCAD 2023", ExePath: `C:\AutoCAD 2023\acad.exe`}, DuplicateItem{Name: "AutoCAD 2024", ExePath: `C:\AutoCAD 2024\acad.exe`}, false},
		{"同一个软件的两个小版本", DuplicateItem{Name: "Python 3.11 (64-bit)", ExePath: `C:\Python311\python.exe`}, DuplicateItem{Name: "Python 3.9 (64-bit)", ExePath: `C:\Python39\python.exe`}, false},
		{"同一个软件的两个小版本（文档也一样）", DuplicateItem{Name: "IDLE (Python 3.11 64-bit)", ExePath: `C:\Python311\Lib\idlelib\idle.bat`}, DuplicateItem{Name: "IDLE (Python 3.9 64-bit)", ExePath: `C:\Python39\Lib\idlelib\idle.bat`}, false},
		{"64 位和 32 位是两个工具", DuplicateItem{Name: "Application Verifier (x64)", ExePath: `C:\System32\appverif.exe`}, DuplicateItem{Name: "Application Verifier (x86)", ExePath: `C:\SysWOW64\appverif.exe`}, false},
		{"32 位和 64 位的管理工具", DuplicateItem{Name: "ODBC Data Sources (32-bit)", ExePath: `C:\SysWOW64\odbcad32.exe`}, DuplicateItem{Name: "ODBC 数据源(64 位)", ExePath: `C:\System32\odbcad32.exe`}, false},
	}
	for _, tc := range cases {
		if got := looksSimilar(tc.a, tc.b, 0.6); got != tc.similar {
			t.Errorf("%s：looksSimilar = %v，应为 %v（%+v / %+v）", tc.name, got, tc.similar, tc.a, tc.b)
		}
		if got := looksSimilar(tc.b, tc.a, 0.6); got != tc.similar {
			t.Errorf("%s：looksSimilar 和参数顺序有关：%v", tc.name, got)
		}
	}
}

// 相似度阈值只管「差一个词」的那条路：拉满之后打错字的也不算了，调低之后差得多的词也算。
func TestLooksSimilarThresholdControlsTypoTolerance(t *testing.T) {
	correct := DuplicateItem{Name: "Visual Studio Code", ExePath: `C:\Apps\B\code.exe`}
	typo := DuplicateItem{Name: "Visual Studo Code", ExePath: `D:\Apps\A\studio.exe`}    // 少一个字母
	sloppy := DuplicateItem{Name: "Viusal Studio Code", ExePath: `D:\Apps\A\studio.exe`} // 两个字母写反
	// 主程序不同，只看名字：这一组只考「差一个词」那一条路。
	if looksSimilar(typo, correct, 1) {
		t.Errorf("阈值拉满时不该再把打错字的算成重复")
	}
	if !looksSimilar(typo, correct, 0.6) {
		t.Errorf("默认阈值下打错一个词的应当算重复")
	}
	if looksSimilar(sloppy, correct, 0.6) {
		t.Errorf("默认阈值下差得多的词不该算重复")
	}
	if !looksSimilar(sloppy, correct, 0.3) {
		t.Errorf("阈值调低之后差得多的词也该算重复")
	}
	// 阈值只影响「差一个词」：只差版本号、同一个主程序这两条不随阈值变。
	versioned := DuplicateItem{Name: "Clion 2025.2.4", ExePath: `D:\JetBrains\clion64.exe`}
	plain := DuplicateItem{Name: "CLion", ExePath: `D:\JetBrains\clion64.exe`}
	if !looksSimilar(versioned, plain, 1) {
		t.Errorf("只差版本号的在任何阈值下都是重复")
	}
}

func TestDuplicateTokens(t *testing.T) {
	cases := map[string][]string{
		"Clion 2025.2.4":             {"clion"},
		"Python 3.11 (64-bit)":       {"python", "64", "bit"},
		"Application Verifier (X64)": {"application", "verifier", "x64"},
		"Notepad++ 8.6":              {"notepad", "++"},
		"QQ 音乐":                      {"qq", "音乐"},
		"腾讯QQMusic":                  {"腾讯", "qqmusic"},
		"115浏览器":                     {"115", "浏览器"},
		"v2.1.0 版":                   {"版"},
		"":                           {},
	}
	for name, want := range cases {
		if got := duplicateTokens(name); !slices.Equal(got, want) {
			t.Errorf("duplicateTokens(%q) = %v，应为 %v", name, got, want)
		}
	}
}

// 「名称相近」的分组：两条只差版本号的归到一组，建议保留得分高的那条；完全不相干的各自不在任何组里。
func TestAnalyzeDuplicatesGroupsVersionsOfOneProgram(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	insertShortcut(t, app, 1, "微信", `C:\WeChat\WeChat.exe`, "custom", 1)
	insertShortcut(t, app, 2, "微信 3.9", `C:\WeChat\WeChat.exe`, "custom", 2)
	insertShortcut(t, app, 3, "浏览器", `C:\Browser\browser.exe`, "custom", 3)
	insertShortcut(t, app, 4, "115浏览器", `D:\115\115browser.exe`, "custom", 4)
	// 用过几次的那条得分高。
	if _, err := app.db.Exec(`UPDATE shortcuts SET run_count = 3 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}

	result, err := app.AnalyzeDuplicates(0.6)
	if err != nil {
		t.Fatal(err)
	}
	// 两条指向同一个文件：这是「目标路径相同」，不是「名称相近」。
	if len(result.Groups) != 1 || result.Groups[0].Reason != "目标路径相同" || len(result.Groups[0].Items) != 2 {
		t.Fatalf("分组不对：%+v", result.Groups)
	}
	if result.Groups[0].Items[0].Name != "微信 3.9" || !result.Groups[0].Items[0].Keep || result.Groups[0].Items[1].Keep {
		t.Errorf("应当建议保留得分高的那条：%+v", result.Groups[0].Items)
	}

	if _, err := app.db.Exec(`UPDATE shortcuts SET exe_path = 'D:\WeChat\WeChat.exe' WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	result, err = app.AnalyzeDuplicates(0.6)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Groups) != 1 || result.Groups[0].Reason != "名称相近" || len(result.Groups[0].Items) != 2 {
		t.Fatalf("只差版本号、装在两个地方的应当归成「名称相近」：%+v", result.Groups)
	}
	for _, item := range result.Groups[0].Items {
		if item.Name == "浏览器" || item.Name == "115浏览器" {
			t.Errorf("名字碰巧有包含关系的两个程序不该进这一组：%+v", result.Groups[0].Items)
		}
	}
}
