package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func aiFixture(t *testing.T) *App {
	t.Helper()
	a := newShortcutFixture(t)
	a.db.SetMaxOpenConns(1)
	a.plugins = &pluginStore{}
	a.plugins.active.Store(&map[string]bool{"ggdesk.ai": true})
	if _, err := a.db.Exec(`CREATE TABLE categories (name TEXT UNIQUE, sort_order INTEGER DEFAULT 0);
		INSERT INTO categories(name) VALUES ('开发'), ('办公'), ('默认')`); err != nil {
		t.Fatal(err)
	}
	return a
}

// 请求在内存里终止，不打开端口，也不加载机器上的模型配置。
type aiFixtureTransport func(*http.Request) (*http.Response, error)

func (fn aiFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func aiFixtureClient(t *testing.T, respond func(aiChatRequest) string) *aiClient {
	t.Helper()
	settings := map[string]map[string]string{"Settings": {
		aiBaseURLKey: "https://mock.invalid/v1", aiModelKey: "fixture", aiAPIKeyKey: "fixture-key-only",
	}}
	client, err := aiClientFromINI(settings)
	if err != nil {
		t.Fatal(err)
	}
	if aiSettingsFromINI(settings).APIKey != "" {
		t.Fatal("key in public settings")
	}
	client.http.Transport = aiFixtureTransport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.Header.Get("Authorization") != "Bearer fixture-key-only" {
			t.Fatal("missing key on model request")
		}
		var body aiChatRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Messages) != 2 || strings.Contains(fmt.Sprint(body.Messages), "fixture-key-only") {
			t.Fatalf("unexpected messages: %v", body.Messages)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(chatReply(respond(body))))}, nil
	})
	return client
}

func TestExtAIGates(t *testing.T) {
	for _, app := range []*App{{}, {plugins: &pluginStore{}}} {
		_, get := app.GetAIClassifyOptions()
		_, save := app.SaveAIClassifyOptions("balanced", nil)
		_, review := app.AIReviewScan([]AIReviewItem{{Name: "合成"}}, true)
		for _, err := range []error{get, save, review, app.ClearAIClassifyCache()} {
			if !errors.Is(err, errPluginInactive) {
				t.Fatalf("disabled extension: %v", err)
			}
		}
	}
	a := aiFixture(t)
	if _, err := a.AIReviewScan([]AIReviewItem{{Name: "合成"}}, false); err == nil || !strings.Contains(err.Error(), "确认") {
		t.Fatalf("must confirm before reading settings: %v", err)
	}
}

func TestExtAIPresetRoundTrip(t *testing.T) {
	a := aiFixture(t)
	options, err := a.GetAIClassifyOptions()
	if err != nil || options.Preset != "balanced" || len(options.Presets) < 3 || options.CacheEntries != 0 {
		t.Fatalf("defaults: %+v, %v", options, err)
	}
	if _, err = a.SaveAIClassifyOptions("work", map[string]string{
		"work": "  办公优先\n保持原分类  ", "careful": "测试第二个草稿",
	}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{
		{"work": " "}, {"work": "bad\x00text"}, {"apiKey": "unexpected"},
		{"work": strings.Repeat("超", options.PromptLimit+1)},
	} {
		if _, err := a.SaveAIClassifyOptions("work", bad); err == nil {
			t.Fatalf("accepted invalid preset: %v", bad)
		}
	}
	if _, err := a.SaveAIClassifyOptions("unknown", nil); err == nil {
		t.Fatal("accepted unknown preset")
	}
	reopened := &App{db: a.db, plugins: a.plugins}
	saved, err := reopened.GetAIClassifyOptions()
	if err != nil || saved.Preset != "work" || saved.Presets[2].Prompt != "办公优先\n保持原分类" ||
		saved.Presets[1].Prompt != "测试第二个草稿" || saved.Presets[2].DefaultPrompt != options.Presets[2].Prompt {
		t.Fatalf("reopened: %+v, %v", saved, err)
	}
}

func TestExtAICacheRoundTrip(t *testing.T) {
	a := aiFixture(t)
	if _, err := a.SaveAIClassifyOptions("work", map[string]string{"work": "测试办公优先"}); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, a, 1, "样例", `C:\private\demo.exe`, "custom", 0)
	insertShortcut(t, a, 2, "样例", `D:\other\demo.exe`, "custom", 0)
	insertShortcut(t, a, 3, "未识别", "other.exe", "custom", 0)
	calls := 0
	client := aiFixtureClient(t, func(request aiChatRequest) string {
		calls++
		user := request.Messages[1].Content
		if calls == 1 {
			if !strings.Contains(request.Messages[0].Content, "测试办公优先") ||
				strings.Count(user, "样例|demo.exe") != 1 || strings.Contains(user, "private") {
				t.Fatalf("unexpected prompt: %+v", request)
			}
			if err := a.ClearAIClassifyCache(); err == nil {
				t.Fatal("allowed clearing during an in-flight request")
			}
			return `{"结果":{"1":"办公","2":"办公","3":"未知分类","99":"开发"}}`
		}
		if calls == 2 && user != "3|未识别|other.exe|默认\n" {
			t.Fatalf("only invalid assignment should retry: %q", user)
		}
		return `{"结果":{"1":"办公","2":"办公","3":"默认","4":"办公"}}`
	})
	run := func(total, changed, cached, batches int) {
		t.Helper()
		got, err := a.classifyWithAI(client, 40)
		if err != nil || got != (AIClassifyResult{Total: total, Changed: changed, Cached: cached, Batches: batches}) {
			t.Fatalf("classify = %+v, %v", got, err)
		}
	}
	run(3, 2, 0, 1)
	run(3, 0, 2, 1)
	a = &App{db: a.db, plugins: a.plugins}
	insertShortcut(t, a, 4, "样例", `F:\new\demo.exe`, "custom", 0)
	run(4, 1, 4, 0)
	if calls != 2 {
		t.Fatalf("cache hit still called model: %d", calls)
	}
	options, err := a.GetAIClassifyOptions()
	if err != nil || options.CacheEntries != 2 {
		t.Fatalf("cached: %+v, %v", options, err)
	}
	var contents string
	if err := a.db.QueryRow("SELECT group_concat(scope || input || settled || category) FROM ext_ai_cache").Scan(&contents); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"mock.invalid", "fixture", "样例", "demo.exe", "private", "办公优先"} {
		if strings.Contains(contents, forbidden) {
			t.Fatalf("unexpected %q in cache", forbidden)
		}
	}
	if _, err := a.db.Exec("UPDATE shortcuts SET category = '开发' WHERE id = 4"); err != nil {
		t.Fatal(err)
	}
	run(4, 1, 3, 1)
	if _, err := a.SaveAIClassifyOptions("work", map[string]string{"work": "调整后的判断规则"}); err != nil {
		t.Fatal(err)
	}
	run(4, 0, 0, 1)
	if err := a.ClearAIClassifyCache(); err != nil {
		t.Fatal(err)
	}
	options, err = a.GetAIClassifyOptions()
	if err != nil || options.CacheEntries != 0 || options.Preset != "work" {
		t.Fatalf("clear affected preferences: %+v, %v", options, err)
	}
	run(4, 0, 0, 1)
}

func TestExtAICacheKeys(t *testing.T) {
	c := &aiClient{endpoint: "first", model: "model"}
	key := func() string { return aiCacheScope(c, "work", "prompt", []string{"办公", "开发"}) }
	original := key()
	c.key = "other"
	if aiCacheScope(c, "work", "prompt", []string{"开发", "办公"}) != original {
		t.Fatal("key or category ordering changed cache scope")
	}
	if original == aiCacheScope(c, "work", "prompt", []string{"办公"}) ||
		original == aiCacheScope(c, "careful", "prompt", []string{"办公", "开发"}) {
		t.Fatal("category set or preset failed to invalidate cache")
	}
	c.endpoint = "second"
	if key() == original {
		t.Fatal("endpoint ignored")
	}
	c.endpoint, c.model = "first", "another"
	if key() == original {
		t.Fatal("model ignored")
	}
	base := aiClassifyItem{ID: 1, Name: "one", Program: "two"}
	if aiItemKey(base, "默认") == aiItemKey(aiClassifyItem{Name: "one", Program: "three"}, "默认") ||
		aiItemKey(base, "默认") == aiItemKey(aiClassifyItem{Name: "other", Program: "two"}, "默认") {
		t.Fatal("name or executable ignored")
	}
}

func TestExtAICacheBoundAndBatchResume(t *testing.T) {
	a := aiFixture(t)
	if err := a.ensureAIStorage(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`WITH RECURSIVE seeds(n) AS (
		SELECT 1 UNION ALL SELECT n+1 FROM seeds WHERE n < ?
	) INSERT INTO ext_ai_cache(scope, input, settled, category) SELECT 'old', n, n, '默认' FROM seeds`, aiCacheLimit); err != nil {
		t.Fatal(err)
	}
	insertShortcut(t, a, 1, "应用甲", "a.exe", "custom", 0)
	insertShortcut(t, a, 2, "应用乙", "b.exe", "custom", 0)
	var sent []string
	client := aiFixtureClient(t, func(body aiChatRequest) string {
		line := body.Messages[1].Content
		sent = append(sent, line)
		if len(sent) == 2 {
			return "本批返回格式错误"
		}
		id, _, _ := strings.Cut(line, "|")
		return fmt.Sprintf(`{"%s":"办公"}`, id)
	})
	got, err := a.classifyWithAI(client, 1)
	if err == nil || !strings.Contains(err.Error(), "第 2/2 批") || got.Changed != 1 {
		t.Fatalf("first batch should be committed: %+v, %v", got, err)
	}
	got, err = a.classifyWithAI(client, 1)
	if err != nil || got.Cached != 1 || got.Batches != 1 || got.Changed != 1 ||
		len(sent) != 3 || sent[0] == sent[1] || sent[1] != sent[2] {
		t.Fatalf("resume: %+v, %v, requests: %v", got, err, sent)
	}
	var count, oldest int
	if err := a.db.QueryRow(`SELECT COUNT(*), SUM(scope = 'old' AND input IN ('1', '2')) FROM ext_ai_cache`).
		Scan(&count, &oldest); err != nil || count != aiCacheLimit || oldest != 0 {
		t.Fatalf("cache eviction: count=%d, oldest=%d, err=%v", count, oldest, err)
	}
}

func TestExtAIConcurrentEditAndDisable(t *testing.T) {
	a := aiFixture(t)
	insertShortcut(t, a, 1, "测试", "test.exe", "custom", 0)
	client := aiFixtureClient(t, func(aiChatRequest) string {
		if _, err := a.db.Exec("UPDATE shortcuts SET name = '刚编辑' WHERE id = 1"); err != nil {
			t.Fatal(err)
		}
		return `{"1":"开发"}`
	})
	if got, err := a.classifyWithAI(client, 1); err != nil || got.Changed != 0 {
		t.Fatalf("stale category applied: %+v, %v", got, err)
	}
	client = aiFixtureClient(t, func(aiChatRequest) string {
		a.plugins.active.Store(&map[string]bool{})
		return `{"1":"开发"}`
	})
	if _, err := a.classifyWithAI(client, 1); !errors.Is(err, errPluginInactive) {
		t.Fatalf("accepted disabled result: %v", err)
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM ext_ai_cache").Scan(&count); err != nil || count != 1 {
		t.Fatalf("cached after disabling: %d, %v", count, err)
	}
}

func TestExtAIReviewIsDataOnly(t *testing.T) {
	a := aiFixture(t)
	input := []AIReviewItem{
		{Index: 0, Name: "卸载", Program: "uninstall.exe"},
		{Index: 7, Name: `C:\private\report`, Program: "readme.chm"},
		{Index: 9, Name: "主程序", Program: `\\private\app.exe`},
		{Index: 10, Name: "https://private/path", Program: "app.exe --token=private"},
	}
	clean, err := aiReviewInput(input)
	if err != nil || len(clean) != 3 || clean[1].Name != "" || clean[2].Program != "" {
		t.Fatalf("clean = %+v, %v", clean, err)
	}
	for _, invalid := range [][]AIReviewItem{nil, {{Index: -1}}, {{Index: 0}, {Index: 0}}, make([]AIReviewItem, aiBatchSize+1)} {
		if _, err := aiReviewInput(invalid); err == nil {
			t.Fatalf("accepted invalid items: %+v", invalid)
		}
	}
	client := aiFixtureClient(t, func(body aiChatRequest) string {
		var got []AIReviewItem
		if strings.Contains(fmt.Sprint(body.Messages), "private") ||
			json.Unmarshal([]byte(body.Messages[1].Content), &got) != nil || !reflect.DeepEqual(got, clean) {
			t.Fatalf("private or misnumbered input: %+v", body)
		}
		return `<think>{"items":[]}</think>{"items":[
			{"index":7,"reason":"docs","command":"untrusted"},
			{"index":0,"reason":"uninstall"},{"index":0,"reason":"docs"},
			{"index":10,"reason":"setup"},{"index":99,"reason":"setup"},
			{"index":9,"reason":"untrusted"},{"index":"9","reason":"setup"}
		]}`
	})
	got, err := a.reviewWithAI(client, clean)
	want := []AIReviewSuggestion{{Index: 0, Reason: aiReviewReasons["uninstall"]}, {Index: 7, Reason: aiReviewReasons["docs"]}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("suggestions: %+v, %v", got, err)
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'ext_ai_%'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("review created storage: %d, %v", count, err)
	}
	for _, reply := range []string{
		"not json", `{"items":null}`, `{"items":[{"reason":"setup"}]}`, `{"items":[{"index":null,"reason":"setup"}]}`,
		`{"items":[{"index":9,"reason":"untrusted"}]}`, `<think>{"items":[]}`,
	} {
		if rows, err := parseAIReview(reply, clean); err == nil || len(rows) != 0 {
			t.Fatalf("accepted %q: %v, %v", reply, rows, err)
		}
	}
	if rows, err := parseAIReview(`{"items":[]}`, clean); err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("empty: %+v, %v", rows, err)
	}
	client = aiFixtureClient(t, func(aiChatRequest) string {
		a.plugins.active.Store(&map[string]bool{})
		return `{"items":[{"index":7,"reason":"docs"}]}`
	})
	if rows, err := a.reviewWithAI(client, clean); !errors.Is(err, errPluginInactive) || len(rows) != 0 {
		t.Fatalf("disabled mid-request: %+v, %v", rows, err)
	}
}

func TestExtAISyntheticEntryPoints(t *testing.T) {
	a := aiFixture(t)
	insertShortcut(t, a, 1, "编辑器", "https://private.invalid/path?token=private", "custom", 0)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body aiChatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "synthetic" ||
			r.Header.Get("Authorization") != "Bearer fixture-key-only" || len(body.Messages) != 2 ||
			strings.Contains(fmt.Sprint(body.Messages), "private") || strings.Contains(fmt.Sprint(body.Messages), "fixture-key") {
			t.Error("unexpected model, credentials or prompt")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch calls.Add(1) {
		case 1:
			_, _ = io.WriteString(w, chatReply(`{"1":"开发"}`))
		case 2:
			_, _ = io.WriteString(w, chatReply(`{"items":[{"index":6,"reason":"setup"}]}`))
		default:
			http.Error(w, "fixture-key-...", http.StatusUnauthorized)
		}
	}))
	t.Cleanup(model.Close)

	// 先建立合成的项目根，再调用会读取 configFilePath 的真实入口。
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "config"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config", "config.ini")
	if err := saveINI(path, map[string]map[string]string{"Settings": {
		aiBaseURLKey: model.URL, aiModelKey: "synthetic", aiAPIKeyKey: "fixture-key-only",
	}}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if configFilePath() != path {
		t.Fatal("test project root mismatch")
	}
	if got, err := a.AIClassify(); err != nil || got.Changed != 1 {
		t.Fatalf("first: %+v, %v", got, err)
	}
	if got, err := a.AIClassify(); err != nil || got.Cached != 1 || got.Batches != 0 || calls.Load() != 1 {
		t.Fatalf("hit: %+v, %v", got, err)
	}
	rows, err := a.AIReviewScan([]AIReviewItem{
		{Index: 3, Name: `D:\private`, Program: `C:\private\foo.exe`},
		{Index: 6, Name: "安装程序", Program: "setup.exe"},
	}, true)
	if err != nil || len(rows) != 1 || rows[0].Index != 6 || calls.Load() != 2 {
		t.Fatalf("review: %+v, %v", rows, err)
	}
	if err := a.ClearAIClassifyCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AIClassify(); err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "fixture-key") {
		t.Fatalf("unsafe or missing status: %v", err)
	}
	options, err := a.GetAIClassifyOptions()
	if err != nil || calls.Load() != 3 || options.CacheEntries != 0 {
		t.Fatalf("failure or review cached: %+v, %v", options, err)
	}
}
