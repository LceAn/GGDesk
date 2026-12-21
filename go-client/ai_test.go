package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNormalizeAIBaseURL(t *testing.T) {
	cases := map[string]string{
		"https://api.openai.com/v1":               "https://api.openai.com/v1",
		"  https://api.deepseek.com/v1/  ":        "https://api.deepseek.com/v1",
		"api.deepseek.com":                        "https://api.deepseek.com/v1",
		"http://127.0.0.1:11434/":                 "http://127.0.0.1:11434/v1",
		"http://localhost:1234/v1/":               "http://localhost:1234/v1",
		"https://example.com/v1/chat/completions": "https://example.com/v1/chat/completions",
	}
	for input, want := range cases {
		got, err := normalizeAIBaseURL(input)
		if err != nil || got != want {
			t.Errorf("normalizeAIBaseURL(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "   ", "not a url at all", "https://"} {
		if _, err := normalizeAIBaseURL(input); err == nil {
			t.Errorf("normalizeAIBaseURL(%q) should fail", input)
		}
	}
}

func TestParseAICategoriesAcceptsModelQuirks(t *testing.T) {
	cases := []string{
		`{"结果":{"1":"开发","2":"通讯"}}`,
		"```json\n{\"结果\":{\"1\":\"开发\",\"2\":\"通讯\"}}\n```",
		`好的，分类如下：{"结果":{"1":"开发","2":"通讯"}} 希望有帮助`,
		`{"1":" 开发 ","2":"通讯"}`,
		`{"categories":{"1":"开发","2":"通讯"}}`,
		"<think>格式大概是 {\"结果\":{}}，逐条判断……</think>{\"结果\":{\"1\":\"开发\",\"2\":\"通讯\"}}",
	}
	for _, content := range cases {
		got, err := parseAICategories(content)
		if err != nil || len(got) != 2 || got["1"] != "开发" || got["2"] != "通讯" {
			t.Errorf("parseAICategories(%q) = %v, %v", content, got, err)
		}
	}
	// 不是「编号 → 分类名」的项跳过，而不是让整批作废。
	got, err := parseAICategories(`{"结果":{"1":"开发","note":null,"2":7}}`)
	if err != nil || len(got) != 1 || got["1"] != "开发" {
		t.Fatalf("non-string entries should be skipped, got %v, %v", got, err)
	}
	// 思考块没写完就断了：答案根本没出来，不能把思考里的例子当成结果。
	for _, content := range []string{"", "没有任何 JSON", `{"结果":[]}`, `{"foo": 1}`, `<think>{"结果":{"1":"开发"}`} {
		if _, err := parseAICategories(content); err == nil {
			t.Errorf("parseAICategories(%q) should fail", content)
		}
	}
}

func TestApplyAISettingsKeepsStoredKey(t *testing.T) {
	ini := map[string]map[string]string{"Settings": {}, "Rules": {}}
	if saved := aiSettingsFromINI(ini); saved.Configured() || saved.HasKey {
		t.Fatalf("an empty config must read as not configured: %+v", saved)
	}

	if err := applyAISettings(ini, AISettings{BaseURL: "api.deepseek.com", Model: "deepseek-chat", APIKey: "sk-abcdefghijklmnop"}); err != nil {
		t.Fatal(err)
	}
	saved := aiSettingsFromINI(ini)
	if !saved.Configured() || saved.BaseURL != "https://api.deepseek.com/v1" || saved.Model != "deepseek-chat" {
		t.Fatalf("saved = %+v", saved)
	}
	// 密钥本身绝不回传，只告诉界面「有」和尾号。
	if !saved.HasKey || saved.APIKey != "" || saved.KeyHint != "sk-…mnop" {
		t.Fatalf("key state = %+v", saved)
	}

	// 密钥留空 = 不动已存的那把。
	if err := applyAISettings(ini, AISettings{BaseURL: saved.BaseURL, Model: "deepseek-reasoner"}); err != nil {
		t.Fatal(err)
	}
	if ini["Settings"][aiAPIKeyKey] != "sk-abcdefghijklmnop" || ini["Settings"][aiModelKey] != "deepseek-reasoner" {
		t.Fatalf("a blank key must keep the stored one: %+v", ini["Settings"])
	}

	// 只填一项、或地址不合法：报错且不改任何值。
	before := fmt.Sprint(ini["Settings"])
	for _, bad := range []AISettings{{BaseURL: "api.deepseek.com"}, {Model: "x"}, {BaseURL: "not a url", Model: "x"}} {
		if err := applyAISettings(ini, bad); err == nil {
			t.Errorf("applyAISettings(%+v) should fail", bad)
		}
		if fmt.Sprint(ini["Settings"]) != before {
			t.Fatalf("a rejected save must not change anything: %+v", ini["Settings"])
		}
	}

	if err := applyAISettings(ini, AISettings{ClearKey: true}); err != nil {
		t.Fatal(err)
	}
	if aiSettingsFromINI(ini).HasKey {
		t.Fatal("ClearKey must remove the stored key")
	}
	if got := maskAPIKey("sk-123"); got != "••••••••" {
		t.Fatalf("short keys should be fully masked, got %q", got)
	}
}

// TestAISettingsSurviveINIFile AI 配置落在 config.ini 的 [Settings] 里，存盘再读回不丢。
func TestAISettingsSurviveINIFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.ini")
	ini := map[string]map[string]string{"Settings": {
		aiBaseURLKey: "http://127.0.0.1:11434/v1", aiModelKey: "qwen2.5:7b", aiAPIKeyKey: "sk-secret-1234",
	}, "Rules": {}}
	if err := saveINI(path, ini); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadINI(path)
	if err != nil {
		t.Fatal(err)
	}
	settings := aiSettingsFromINI(loaded)
	if !settings.Configured() || settings.Model != "qwen2.5:7b" || !settings.HasKey || settings.KeyHint != "sk-…1234" {
		t.Fatalf("settings = %+v", settings)
	}
}

// fakeAIServer 冒充 OpenAI 兼容服务：记下收到的请求和请求头，按给定内容回复。
// aiRequestRecord 是测试里读回来的请求体：在 aiChatRequest 之外再认「别思考」的三个参数。
type aiRequestRecord struct {
	aiChatRequest
	ReasoningEffort    string          `json:"reasoning_effort"`
	ChatTemplateKwargs map[string]bool `json:"chat_template_kwargs"`
	Think              *bool           `json:"think"`
}

func fakeAIServer(t *testing.T, status int, reply string) (*httptest.Server, *aiRequestRecord, *http.Header) {
	t.Helper()
	var gotRequest aiRequestRecord
	var gotHeader http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()
		_ = json.NewDecoder(r.Body).Decode(&gotRequest)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)
	return server, &gotRequest, &gotHeader
}

func chatReply(content string) string {
	body, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}, "finish_reason": "stop"}},
	})
	return string(body)
}

func TestAIClientSpeaksOpenAIProtocol(t *testing.T) {
	server, gotRequest, gotHeader := fakeAIServer(t, http.StatusOK, chatReply("OK"))
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "test-model", APIKey: "sk-test"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"})
	if err != nil || reply != "OK" {
		t.Fatalf("reply = %q, %v", reply, err)
	}
	if client.endpoint != server.URL+"/v1/chat/completions" {
		t.Fatalf("endpoint = %q", client.endpoint)
	}
	if gotHeader.Get("Authorization") != "Bearer sk-test" || gotHeader.Get("Content-Type") != "application/json" {
		t.Fatalf("headers = %v", gotHeader)
	}
	if gotRequest.Model != "test-model" || len(gotRequest.Messages) != 1 || gotRequest.Temperature != 0 || !gotRequest.Stream {
		t.Fatalf("request = %+v", gotRequest)
	}
	// 假服务的地址在本机：请求里要带上「别思考」的参数，三家服务的开关一起带。
	if gotRequest.ReasoningEffort != "none" || gotRequest.ChatTemplateKwargs["enable_thinking"] != false || gotRequest.Think == nil || *gotRequest.Think {
		t.Fatalf("a local server must be told not to think: %+v", gotRequest)
	}

	// 本机服务不需要密钥：没配密钥就不带 Authorization 头。
	client.key = ""
	if _, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	if gotHeader.Get("Authorization") != "" {
		t.Fatalf("no key configured, yet an Authorization header went out: %q", gotHeader.Get("Authorization"))
	}
}

func TestIsLoopbackURL(t *testing.T) {
	local := []string{
		"http://127.0.0.1:1234/v1/chat/completions",
		"http://localhost:11434/v1/chat/completions",
		"http://[::1]:8080/v1/chat/completions",
		"http://LOCALHOST/v1/chat/completions",
	}
	for _, raw := range local {
		if !isLoopbackURL(raw) {
			t.Errorf("isLoopbackURL(%q) = false, want true", raw)
		}
	}
	remote := []string{
		"https://api.openai.com/v1/chat/completions",
		"http://192.168.2.125:1234/v1/chat/completions",
		"http://192.168.2.125.example/v1/chat/completions",
		"http://localhost.example.com/v1/chat/completions",
		"::not a url::",
	}
	for _, raw := range remote {
		if isLoopbackURL(raw) {
			t.Errorf("isLoopbackURL(%q) = true, want false", raw)
		}
	}
}

// TestAIClientNeverThinksOffLoopback 云端接口对不认识的参数可能直接拒绝：非本机地址不带「别思考」。
func TestAIClientNeverThinksOffLoopback(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(chatReply("OK")))
	}))
	t.Cleanup(server.Close)
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.noThinking = false // 假服务的地址是本机的，这里按「云端」对待
	if _, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"reasoning_effort", "chat_template_kwargs", `"think"`} {
		if strings.Contains(string(body), field) {
			t.Fatalf("request to a remote endpoint carries %s: %s", field, body)
		}
	}
	if !strings.Contains(string(body), `"stream":true`) {
		t.Fatalf("requests are streamed: %s", body)
	}
}

// fakeAIStreamServer 冒充支持流式的服务：把给定的片段逐段写出，每段之间 flush 一次。
func fakeAIStreamServer(t *testing.T, pieces []string) (*httptest.Server, *aiRequestRecord) {
	t.Helper()
	var gotRequest aiRequestRecord
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotRequest)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		for _, piece := range pieces {
			_, _ = w.Write([]byte(piece))
			flusher.Flush()
			time.Sleep(5 * time.Millisecond)
		}
	}))
	t.Cleanup(server.Close)
	return server, &gotRequest
}

func sseChunk(t *testing.T, delta map[string]string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": delta}}})
	if err != nil {
		t.Fatal(err)
	}
	return "data: " + string(body) + "\n\n"
}

// TestAIClientReadsStream 覆盖流式接收：一个中文字符被拆在两段里也能拼回来，
// 思考过程不进正文，心跳注释和结束标记之后的杂音都不影响，每段正文都会回调一次。
func TestAIClientReadsStream(t *testing.T) {
	server, gotRequest := fakeAIStreamServer(t, []string{
		": keep-alive\n\n",
		sseChunk(t, map[string]string{"reasoning_content": "先想一想 {\"例子\": 1}"}),
		sseChunk(t, map[string]string{"content": "{\"结"}),
		sseChunk(t, map[string]string{"content": "果\":{\"1\":\"开发\"}}"}),
		"data: [DONE]\n\n",
		sseChunk(t, map[string]string{"content": "结束标记之后不该再读到的内容"}),
	})
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var deltas []string
	client.onDelta = func(delta string) { deltas = append(deltas, delta) }
	reply, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"})
	if err != nil || reply != `{"结果":{"1":"开发"}}` {
		t.Fatalf("reply = %q, %v", reply, err)
	}
	if strings.Join(deltas, "|") != `{"结|果":{"1":"开发"}}` {
		t.Fatalf("deltas = %q", deltas)
	}
	if !gotRequest.Stream {
		t.Fatal("the request must ask for a streamed reply")
	}
}

// TestAIClientIdleTimeout 服务吐了一段之后就没了下文：空闲超过时限要报错，而不是一直挂着。
func TestAIClientIdleTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sseChunk(t, map[string]string{"content": "半句"})))
		w.(http.Flusher).Flush()
		<-r.Context().Done() // 再也没有下文，直到客户端放弃
	}))
	t.Cleanup(server.Close)
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 200*time.Millisecond, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err = client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"})
	if err == nil || !strings.Contains(err.Error(), "没有返回任何数据") {
		t.Fatalf("err = %v, want an idle timeout", err)
	}
	if elapsed := time.Since(started); elapsed < 200*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("gave up after %s, want right after the 200ms idle limit", elapsed)
	}
}

// TestAIClientDropsNoThinkingWhenRejected 本机端口也可能转发到对参数挑剔的接口：
// 带上「别思考」被 400 拒绝时去掉重试，并且之后不再带。
func TestAIClientDropsNoThinkingWhenRejected(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		if strings.Contains(string(raw), "reasoning_effort") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Unrecognized request argument supplied: reasoning_effort"}}`))
			return
		}
		_, _ = w.Write([]byte(chatReply("OK")))
	}))
	t.Cleanup(server.Close)
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if reply, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"}); err != nil || reply != "OK" {
			t.Fatalf("reply = %q, %v", reply, err)
		}
	}
	if len(bodies) != 3 || !strings.Contains(bodies[0], "reasoning_effort") || strings.Contains(bodies[1], "reasoning_effort") || strings.Contains(bodies[2], "reasoning_effort") {
		t.Fatalf("bodies = %q, want one rejected attempt with the switch and then clean requests", bodies)
	}
	if client.noThinking {
		t.Fatal("the switch must stay off after the server rejected it")
	}
}

// TestAIClientReportsThoughtWithoutAnswer 模型只想了没答（比如输出被截断在思考里）：要明确说出来。
func TestAIClientReportsThoughtWithoutAnswer(t *testing.T) {
	server, _ := fakeAIStreamServer(t, []string{
		sseChunk(t, map[string]string{"reasoning_content": "让我想想……"}),
		"data: [DONE]\n\n",
	})
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"}); err == nil || !strings.Contains(err.Error(), "只想了没答") {
		t.Fatalf("err = %v, want it to say the model only thought", err)
	}
}

func TestAIClientReportsServerErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{http.StatusUnauthorized, `{"error":{"message":"Incorrect API key provided"}}`, "Incorrect API key provided"},
		{http.StatusNotFound, `{"message":"model not found"}`, "model not found"},
		{http.StatusInternalServerError, `plain text outage`, "plain text outage"},
		{http.StatusOK, `not json at all`, "不是合法的 JSON"},
		{http.StatusOK, `{"choices":[]}`, "没有返回内容"},
	}
	for _, c := range cases {
		server, _, _ := fakeAIServer(t, c.status, c.body)
		client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.chat(context.Background(), aiMessage{Role: "user", Content: "hi"}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("status %d body %s: err = %v, want it to mention %q", c.status, c.body, err, c.want)
		}
	}
	if _, err := newAIClient(AISettings{}, time.Second, time.Second); err == nil {
		t.Fatal("an unconfigured client must refuse to be created")
	}
}

// TestClassifyWithAIEndToEnd 用假服务走完一轮 AI 智能分类：
// 只发名称和文件名、模型编出来的分类被忽略、分类没变的不计改动、分批发送。
func TestClassifyWithAIEndToEnd(t *testing.T) {
	var prompt strings.Builder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request aiChatRequest
		_ = json.NewDecoder(r.Body).Decode(&request)
		prompt.WriteString(request.Messages[0].Content)
		prompt.WriteString("\n--user--\n")
		prompt.WriteString(request.Messages[1].Content)
		_, _ = w.Write([]byte(chatReply(`{"结果":{"1":"通讯","2":"编出来的分类","3":"默认","4":"通讯"}}`)))
	}))
	t.Cleanup(server.Close)

	app := newShortcutFixture(t)
	if _, err := app.db.Exec(`CREATE TABLE categories (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"默认", "开发", "通讯"} {
		if _, err := app.db.Exec(`INSERT INTO categories (name) VALUES (?)`, name); err != nil {
			t.Fatal(err)
		}
	}
	insertShortcut(t, app, 1, "微信", `C:\Users\someonePrivate\Weixin\Weixin.exe`, "uwp", 0)
	insertShortcut(t, app, 2, "神秘程序", `D:\Tools\mystery.exe`, "custom", 0)
	insertShortcut(t, app, 3, "VS Code", `D:\Dev\Code.exe`, "custom", 0)
	if _, err := app.db.Exec(`INSERT INTO shortcuts (id, name, exe_path, source_type, category, sort_order) VALUES (4, '飞书', 'Feishu.exe', 'uwp', '通讯', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.db.Exec(`UPDATE shortcuts SET category = '开发' WHERE id = 3`); err != nil {
		t.Fatal(err)
	}

	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.classifyWithAI(client, 3)
	if err != nil {
		t.Fatal(err)
	}
	// 1 → 通讯（改动）；2 → 忽略；3 → 默认（改动）；4 本来就是通讯 → 不动。
	if result.Total != 4 || result.Batches != 2 || result.Changed != 2 {
		t.Fatalf("result = %+v", result)
	}

	categories := map[string]string{}
	rows, err := app.db.Query(`SELECT id, category FROM shortcuts`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int
		var category string
		_ = rows.Scan(&id, &category)
		categories[fmt.Sprint(id)] = category
	}
	rows.Close()
	if categories["1"] != "通讯" || categories["2"] != "默认" || categories["3"] != "默认" || categories["4"] != "通讯" {
		t.Fatalf("categories = %v", categories)
	}

	sent := prompt.String()
	if strings.Contains(sent, "someonePrivate") || strings.Contains(sent, `D:\Tools`) || strings.Contains(sent, `D:\Dev`) {
		t.Fatalf("full paths leaked to the model: %q", sent)
	}
	if !strings.Contains(sent, "微信|Weixin.exe") || !strings.Contains(sent, "4|飞书|Feishu.exe") || strings.Count(sent, "--user--") != 2 {
		t.Fatalf("prompt should carry name + executable file name in two batches: %q", sent)
	}
	if systemMessage := strings.SplitN(sent, "\n--user--\n", 2)[0]; !strings.Contains(systemMessage, "开发、通讯、默认") {
		t.Fatalf("the system message must list the categories to choose from: %q", systemMessage)
	}
	var count int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("unknown categories must not be created (count=%d, err=%v)", count, err)
	}
}

// TestClassifyWithAIStopsOnBadReply 某一批的回复看不懂时停下来，错误里说明是第几批。
func TestClassifyWithAIStopsOnBadReply(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(chatReply("我不知道怎么分类")))
	}))
	t.Cleanup(server.Close)
	app := newShortcutFixture(t)
	if _, err := app.db.Exec(`CREATE TABLE categories (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"默认", "开发"} {
		if _, err := app.db.Exec(`INSERT INTO categories (name) VALUES (?)`, name); err != nil {
			t.Fatal(err)
		}
	}
	insertShortcut(t, app, 1, "微信", "Weixin.exe", "uwp", 0)
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.classifyWithAI(client, aiBatchSize)
	if err == nil || !strings.Contains(err.Error(), "第 1/1 批") || result.Total != 1 {
		t.Fatalf("err = %v, result = %+v", err, result)
	}
}

// TestClassifyWithAIReportsProgress 覆盖进度事件：一批在写的时候推「已经输出多少字」，写完一批推一次汇总。
func TestClassifyWithAIReportsProgress(t *testing.T) {
	reply := `{"结果":{"1":"通讯","2":"编出来的分类","3":"默认","4":"通讯"}}`
	pieces := []string{}
	// 每三个字一段（按字符切，不能把一个汉字劈成两半）。
	for start := 0; start < len(reply); {
		end := start
		for i := 0; i < 3 && end < len(reply); i++ {
			_, size := utf8.DecodeRuneInString(reply[end:])
			end += size
		}
		pieces = append(pieces, sseChunk(t, map[string]string{"content": reply[start:end]}))
		start = end
	}
	pieces = append(pieces, "data: [DONE]\n\n")
	server, gotRequest := fakeAIStreamServer(t, pieces)
	client, err := newAIClient(AISettings{BaseURL: server.URL, Model: "m"}, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	var events []aiClassifyProgress
	original := emitAIProgressEvent
	emitAIProgressEvent = func(_ context.Context, progress aiClassifyProgress) { events = append(events, progress) }
	t.Cleanup(func() { emitAIProgressEvent = original })

	app := newShortcutFixture(t)
	if _, err := app.db.Exec(`CREATE TABLE categories (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE NOT NULL, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"默认", "通讯"} {
		if _, err := app.db.Exec(`INSERT INTO categories (name) VALUES (?)`, name); err != nil {
			t.Fatal(err)
		}
	}
	for id := 1; id <= 4; id++ {
		insertShortcut(t, app, int64(id), fmt.Sprintf("程序%d", id), fmt.Sprintf("app%d.exe", id), "custom", 0)
	}
	if _, err := app.classifyWithAI(client, 3); err != nil {
		t.Fatal(err)
	}
	if len(events) < 4 {
		t.Fatalf("events = %+v, want progress while each batch is being written plus one per finished batch", events)
	}
	writing, finished := []aiClassifyProgress{}, []aiClassifyProgress{}
	for _, event := range events {
		if event.Chars > 0 {
			writing = append(writing, event)
		} else {
			finished = append(finished, event)
		}
	}
	if len(writing) < 2 || writing[0].Done != 0 || writing[len(writing)-1].Done != 1 {
		t.Fatalf("in-progress events = %+v, want some for batch 1 and some for batch 2", writing)
	}
	if last := writing[len(writing)-1]; last.Total != 2 || last.Changed != 1 {
		t.Fatalf("in-progress event must carry the running totals: %+v", last)
	}
	if len(finished) != 2 || finished[0].Done != 1 || finished[1].Done != 2 || finished[1].Changed != 2 {
		t.Fatalf("finished events = %+v, want one after each batch with the final counts", finished)
	}
	// 请求里带着每一条现有的分类（最后一栏）：第二批只有第 4 条，夹具里它的分类是「默认」。
	if len(gotRequest.Messages) != 2 || gotRequest.Messages[1].Content != "4|程序4|app4.exe|默认\n" {
		t.Fatalf("last request's user message = %+v", gotRequest.Messages)
	}
}

// TestAIClassifyMessagesCarriesTheCurrentCategory 请求里每条固定四栏，末尾是现有分类——模型判断不了的一条
// 原样填回它，不至于被降进「默认」；没有程序文件名的那一栏留空而不是少一列。
func TestAIClassifyMessagesCarriesTheCurrentCategory(t *testing.T) {
	messages := aiClassifyMessages([]aiClassifyItem{
		{ID: 7, Name: "Windows PowerShell", Program: "powershell.exe", Category: "系统工具"},
		{ID: 8, Name: "Git FAQs", Category: "开发"},
	}, []string{"默认", "开发", "系统工具"})
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("messages = %+v", messages)
	}
	if want := "7|Windows PowerShell|powershell.exe|系统工具\n8|Git FAQs||开发\n"; messages[1].Content != want {
		t.Fatalf("user message = %q, want %q", messages[1].Content, want)
	}
	prompt := messages[0].Content
	for _, needle := range []string{
		"编号|名称|程序文件名|原分类",
		"原样填回原分类",
		"分类清单（只能从这里选，原样填写）：默认、开发、系统工具",
		"附属项归入「默认」",
	} {
		if !strings.Contains(prompt, needle) {
			t.Errorf("system prompt is missing %q:\n%s", needle, prompt)
		}
	}
	// 旧规则的两句话都换掉了：命令行环境不再算附属项，判断不了的不再一律归「默认」。
	for _, gone := range []string{"各种命令行环境这类", "信息不足判断不了的，都归入"} {
		if strings.Contains(prompt, gone) {
			t.Errorf("system prompt still carries the old rule %q", gone)
		}
	}
}
