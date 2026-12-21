package main

import "testing"

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestBuildNameIndexVariants(t *testing.T) {
	wechat := buildNameIndex("微信")
	if !containsString(wechat.full, "weixin") || !containsString(wechat.initials, "wx") {
		t.Fatalf("微信 = full %v initials %v", wechat.full, wechat.initials)
	}
	// 乐 是多音字：音乐读 yue，默认读音是 le，两种写法都要能命中。
	music := buildNameIndex("网易云音乐")
	if !containsString(music.full, "wangyiyunyinle") || !containsString(music.full, "wangyiyunyinyue") {
		t.Fatalf("网易云音乐 full = %v", music.full)
	}
	if !containsString(music.initials, "wyyyy") || !containsString(music.initials, "wyyyl") {
		t.Fatalf("网易云音乐 initials = %v", music.initials)
	}
	speed := buildNameIndex("UU加速器")
	if speed.squashed != "uu" || !containsString(speed.full, "uujiasuqi") || !containsString(speed.initials, "uujsq") {
		t.Fatalf("UU加速器 = %+v", speed)
	}
	vscode := buildNameIndex("Visual Studio Code")
	if vscode.squashed != "visualstudiocode" || vscode.acronym != "vsc" {
		t.Fatalf("Visual Studio Code = %+v", vscode)
	}
	gitbash := buildNameIndex("Git Bash")
	if gitbash.squashed != "gitbash" || gitbash.acronym != "gb" {
		t.Fatalf("Git Bash = %+v", gitbash)
	}
}

func TestBuildNameIndexCapsPolyphonicVariants(t *testing.T) {
	index := buildNameIndex("行长重要行为调节降落还都")
	if len(index.full) > maxPinyinVariants || len(index.initials) > maxPinyinVariants {
		t.Fatalf("多音字组合应封顶 %d，得到 full=%d initials=%d", maxPinyinVariants, len(index.full), len(index.initials))
	}
}

func TestFoldSearchQuery(t *testing.T) {
	cases := map[string]string{
		"Git  Bash": "gitbash",
		"VS Code":   "vscode",
		"WX":        "wx",
		"":          "",
		"   ":       "",
		"微信":        "",
		"c++":       "",
		"50%":       "",
	}
	for input, want := range cases {
		if got := foldSearchQuery(input); got != want {
			t.Fatalf("foldSearchQuery(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNameIndexMatchRank(t *testing.T) {
	cases := []struct {
		name, query string
		want        int
	}{
		{"微信", "wx", 2},
		{"微信", "w", 1},
		{"微信", "weix", 1},
		{"微信", "weixin", 1},
		{"微信", "xi", 3},
		{"微信", "zz", 0},
		{"网易云音乐", "wyyy", 2},
		{"网易云音乐", "wangyi", 1},
		{"网易云音乐", "yinyue", 3},
		{"Git Bash", "gitbash", 1},
		{"Git Bash", "gitb", 1},
		{"Git Bash", "bash", 3},
		{"Git Bash", "gb", 2},
		{"Git Bash", "xyz", 0},
		{"Visual Studio Code", "vscode", 4},
		{"Visual Studio Code", "vsc", 2},
		{"Visual Studio Code", "code", 3},
		// 子序列匹配有长度下限，三个字母不做模糊命中。
		{"Visual Studio Code", "vso", 0},
		{"UU加速器", "uu", 1},
		{"UU加速器", "jsq", 3},
	}
	for _, tc := range cases {
		if got := buildNameIndex(tc.name).matchRank(tc.query); got != tc.want {
			t.Fatalf("%q 对 %q 命中程度 = %d, want %d", tc.name, tc.query, got, tc.want)
		}
	}
}

func TestListShortcutsMatchesPinyinAndSquashedNames(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "微信", `D:\WeChat\Weixin.exe`, "uwp", 1)
	insertShortcut(t, app, 2, "网易云音乐", `D:\Music\cloudmusic.exe`, "uwp", 2)
	insertShortcut(t, app, 3, "Git Bash", `C:\Git\git-bash.exe`, "custom", 3)
	insertShortcut(t, app, 4, "Visual Studio Code", `C:\VSCode\Code.exe`, "custom", 4)
	insertShortcut(t, app, 5, "记事本", "notepad.exe", "uwp", 5)

	cases := []struct {
		query string
		want  []string
	}{
		{"wx", []string{"微信"}},
		{"jsb", []string{"记事本"}},
		{"wyyy", []string{"网易云音乐"}},
		{"gitbash", []string{"Git Bash"}},
		{"vscode", []string{"Visual Studio Code"}},
		// 直接命中与连写命中是同一条时不重复。
		{"code", []string{"Visual Studio Code"}},
		// 直接用输入法打出来的中文仍按名称匹配。
		{"微信", []string{"微信"}},
		{"zzzz", []string{}},
	}
	for _, tc := range cases {
		got, err := app.ListShortcuts(ShortcutFilter{Query: tc.query})
		if err != nil {
			t.Fatalf("ListShortcuts(%q): %v", tc.query, err)
		}
		names := []string{}
		for _, s := range got {
			names = append(names, s.Name)
		}
		if len(names) != len(tc.want) {
			t.Fatalf("query %q = %v, want %v", tc.query, names, tc.want)
		}
		for i := range names {
			if names[i] != tc.want[i] {
				t.Fatalf("query %q = %v, want %v", tc.query, names, tc.want)
			}
		}
	}
}

// 直接命中的结果排在前面，连写 / 拼音命中的按命中程度从准到模糊排在后面。
func TestListShortcutsOrdersFuzzyMatchesAfterDirectOnes(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "微信开发者工具", "wechatdev.exe", "uwp", 1)
	insertShortcut(t, app, 2, "微信", "weixin.exe", "uwp", 2)
	insertShortcut(t, app, 3, "企业微信", "wxwork.exe", "uwp", 3)

	got, err := app.ListShortcuts(ShortcutFilter{Query: "wx"})
	if err != nil {
		t.Fatal(err)
	}
	// 企业微信的路径里直接含有 wx 排第一；其后首字母命中的两条按名称顺序排列。
	want := []string{"企业微信", "微信", "微信开发者工具"}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %v", len(got), want)
	}
	for i := range want {
		if got[i].Name != want[i] {
			t.Fatalf("order = %v, want %v", []string{got[0].Name, got[1].Name, got[2].Name}, want)
		}
	}
}
