package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// 设置 GGDESK_TEST_PLAYWRIGHT 为本机已有的 Playwright 模块路径后运行。
// 浏览器只对隔离库调用这五个方法，不启动 Wails、桌面服务或通用联调台。
func TestCollectionsBrowser(t *testing.T) {
	if os.Getenv("GGDESK_TEST_PLAYWRIGHT") == "" {
		t.Skip("未指定本机 Playwright 驱动")
	}
	script, err := filepath.Abs("frontend/test/collections-browser.test.mjs")
	if err != nil {
		t.Fatal(err)
	}
	a := collectionsFixture(t)
	dir := t.TempDir()
	collectionExec(t, a, `INSERT INTO shortcuts(id,name,exe_path,source_type,category,is_pinned) VALUES
		(1,'A <b>样本</b>',?,'custom','设计',1),
		(2,'B 工具',?,'custom','开发',0),
		(3,'C 网页','https://three.example','url','阅读',0),
		(4,'D 工具',?,'custom','开发',0)`,
		filepath.Join(dir, "One", "Tools", "a.exe"), filepath.Join(dir, "one", "tools", "b.exe"),
		filepath.Join(dir, "Two", "Tools", "d.exe"))
	collectionExec(t, a, `WITH RECURSIVE sample(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM sample WHERE i<65)
		INSERT INTO shortcuts(name,exe_path,source_type) SELECT 'Sample '||i,'https://sample.example/'||i,'url' FROM sample`)
	group := collectionTag(t, a, "项目")
	single := collectionTag(t, a, "个人")
	if err := a.UpdateShortcutTags([]int64{1, 2}, []string{group}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateShortcutTags([]int64{1}, []string{single}, nil); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			Name string
			Args []json.RawMessage
		}
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&call) != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		switch call.Name {
		case "ListShortcutCollections", "SearchTaggedShortcuts", "SaveCollectionTag", "DeleteCollectionTag", "UpdateShortcutTags":
			result, err := harnessCall(a, call.Name, call.Args)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeHarnessJSON(w, result)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "node", "--test", script)
	cmd.Env = append(os.Environ(), "GGDESK_COLLECTIONS_TEST_API="+server.URL)
	cmd.Stdout, cmd.Stderr = t.Output(), t.Output()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
