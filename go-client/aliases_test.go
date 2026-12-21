package main

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
)

func TestNormalizeAliases(t *testing.T) {
	cases := map[string]string{
		"  wx，weixin; 微信 |聊天\n工具\t改 ": "wx weixin 微信 聊天 工具 改",
		"Visual Studio": "Visual Studio",
		",,, ;;":        "",
		"":              "",
	}
	for input, want := range cases {
		if got, err := normalizeAliases(input); err != nil || got != want {
			t.Fatalf("normalizeAliases(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	if _, err := normalizeAliases(strings.Repeat("别名", 101)); err == nil {
		t.Fatal("超过 200 个字符的别名应当被拒绝")
	}
	if got, err := normalizeAliases(strings.Repeat("a", 200)); err != nil || got != strings.Repeat("a", 200) {
		t.Fatalf("正好 200 个字符应当被接受：%v", err)
	}
}

func TestUpdateShortcutAliases(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "微信", "weixin.exe", "uwp", 1)
	if err := app.UpdateShortcutAliases(1, "wx, weixin 微信"); err != nil {
		t.Fatal(err)
	}
	row, err := app.getShortcut(1)
	if err != nil {
		t.Fatal(err)
	}
	if row.Aliases != "wx weixin 微信" {
		t.Fatalf("aliases = %q", row.Aliases)
	}
	// 被拒绝的别名不落库。
	if err := app.UpdateShortcutAliases(1, strings.Repeat("a", 201)); err == nil {
		t.Fatal("太长的别名应当被拒绝")
	}
	if row, _ = app.getShortcut(1); row.Aliases != "wx weixin 微信" {
		t.Fatalf("被拒绝的别名不该写进去，得到 %q", row.Aliases)
	}
	// 留空即清除。
	if err := app.UpdateShortcutAliases(1, "  "); err != nil {
		t.Fatal(err)
	}
	if row, _ = app.getShortcut(1); row.Aliases != "" {
		t.Fatalf("aliases = %q, want empty", row.Aliases)
	}
	if err := app.UpdateShortcutAliases(99, "x"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("改一条不存在的快捷方式：%v, want sql.ErrNoRows", err)
	}
}

func TestListShortcutsMatchesAliases(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "微信", `D:\Chat\Weixin.exe`, "uwp", 1)
	insertShortcut(t, app, 2, "飞书", "Feishu.exe", "uwp", 2)
	insertShortcut(t, app, 3, "记事本", "notepad.exe", "custom", 3)
	if err := app.UpdateShortcutAliases(1, "weixin chat"); err != nil {
		t.Fatal(err)
	}
	if err := app.UpdateShortcutAliases(2, "飞书 feishu"); err != nil {
		t.Fatal(err)
	}
	if err := app.UpdateShortcutAliases(3, " editor "); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		query string
		want  []string
	}{
		// 字面命中别名。
		{"chat", []string{"微信"}},
		{"editor", []string{"记事本"}},
		{"飞书", []string{"飞书"}},
		// 别名走拼音 / 首字母：fs 是「飞书」的首字母。
		{"fs", []string{"飞书"}},
		// 别名不干扰名称命中：记事本本身仍按名称找得到。
		{"jsb", []string{"记事本"}},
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
		if strings.Join(names, "|") != strings.Join(tc.want, "|") {
			t.Fatalf("query %q = %v, want %v", tc.query, names, tc.want)
		}
	}
}

// 同样是首字母命中，名称命中的排在别名命中的前面。
func TestAliasMatchesRankAfterNameMatches(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "聊天工具", "chat-tool.exe", "uwp", 1)
	insertShortcut(t, app, 2, "微信开发者工具", "wechatdev.exe", "uwp", 2)
	// 「聊天工具」靠别名「微信」才命中 wx（别名里没有 wx 这两个字母，所以走的是拼音首字母）。
	if err := app.UpdateShortcutAliases(1, "微信"); err != nil {
		t.Fatal(err)
	}
	got, err := app.ListShortcuts(ShortcutFilter{Query: "wx"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"微信开发者工具", "聊天工具"}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %v", len(got), want)
	}
	for i := range want {
		if got[i].Name != want[i] {
			t.Fatalf("order = %s, want %v", shortcutNames(t, app, "name"), want)
		}
	}
}

func TestShortcutMatchRankPrefersNameOverAlias(t *testing.T) {
	byName := Shortcut{Name: "Visual Studio Code"}
	byAlias := Shortcut{Name: "编辑器", Aliases: "vscode"}
	if rank := shortcutMatchRank(byName, "vscode"); rank != 4 {
		t.Fatalf("name rank = %d, want 4", rank)
	}
	if rank := shortcutMatchRank(byAlias, "vscode"); rank != 1+aliasRankPenalty {
		t.Fatalf("alias rank = %d, want %d", rank, 1+aliasRankPenalty)
	}
	if rank := shortcutMatchRank(Shortcut{Name: "无关", Aliases: "别的"}, "vscode"); rank != 0 {
		t.Fatalf("不命中时 = %d, want 0", rank)
	}
}
