//go:build windows

package main

import (
	"strings"
	"testing"
)

// 扫描页的「应用商店」选项靠它列出 Store 应用：此前 FolderItems.Item 被当成属性读取，
// 每一项都报"找不到成员"，整个列表悄悄变成空的。有桌面会话的机器上应当能列出应用包。
func TestEnumerateUWPAppsListsStorePackages(t *testing.T) {
	live, known := appsFolderItemIDs()
	if !known {
		t.Skip("拿不到应用列表（没有桌面会话）")
	}
	apps, err := enumerateUWPApps()
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) == 0 {
		t.Fatalf("应用列表共 %d 项，其中应包含应用商店应用", len(live))
	}
	for _, app := range apps {
		if !strings.Contains(app.AppID, "!") {
			t.Fatalf("只应返回应用包，得到 %+v", app)
		}
		if !live[app.AppID] || strings.TrimSpace(app.Name) == "" {
			t.Fatalf("返回了列表里不存在的条目： %+v", app)
		}
	}
	t.Logf("应用商店应用 %d 个（列表共 %d 项）", len(apps), len(live))
}
