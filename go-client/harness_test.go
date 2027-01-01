package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// 端到端联调台：把真实的 App 方法按 Wails 绑定的调用约定通过本机 HTTP 暴露出来，让构建好的前端页面
// （frontend/dist）在浏览器里跑起来，由自动化脚本操作界面。数据库、配置、图标提取、读任务栏和桌面都是真的，
// 只是不经过 WebView2 窗口。普通 go test 不会运行它。
//
// 只认沙箱：GGDESK_HARNESS 必须指向一个同时有 data\user_data.db 和 config\config.ini 的目录，而且不能是测试进程
// 自己找到的项目目录（那是真实数据）；切进去之后再按正式版一样的规则定位数据库和配置。
//
// 用法：
//
//	GGDESK_HARNESS=%TEMP%\ggdesk-smoke\sandbox-170 GGDESK_HARNESS_PORT=9444 \
//	  go test -count=1 -timeout 20m -run TestHarnessServe .
//
// 页面在 http://127.0.0.1:<端口>/ ；POST /quit 叫停。后端发给界面的事件可以从 GET /events?since=<序号> 轮询。
const harnessDeadline = 15 * time.Minute

// harnessShim 补上 Wails 往页面里注入的东西。window.go.main.App 上的方法都变成一次 /call；
// window.runtime 只管前端用得到的那几个（事件从 /events 轮询，窗口相关的什么都不做）。
const harnessShim = `/* GGDesk harness shim */
(function () {
  var listeners = {};
  function on(name, callback) {
    (listeners[name] = listeners[name] || []).push(callback);
    return function () {
      listeners[name] = (listeners[name] || []).filter(function (item) { return item !== callback; });
    };
  }
  var since = 0;
  async function poll() {
    try {
      var list = await (await fetch("/events?since=" + since)).json();
      for (var i = 0; i < list.length; i += 1) {
        var event = list[i];
        since = event.n;
        (listeners[event.name] || []).slice().forEach(function (callback) {
          callback(event.data === null ? undefined : event.data);
        });
      }
    } catch (error) { /* 桥还没起来或者已经收了，下一轮再看 */ }
    setTimeout(poll, 250);
  }
  async function call(name, args) {
    var reply = await (await fetch("/call?m=" + encodeURIComponent(name), { method: "POST", body: JSON.stringify(args || []) })).json();
    if (!reply.ok) { throw new Error(reply.error); }
    return reply.data;
  }
  window.go = { main: { App: new Proxy({}, { get: function (target, name) { return typeof name === "string" ? function () { return call(name, Array.prototype.slice.call(arguments)); } : undefined; } }) } };
  window.runtime = {
    EventsOnMultiple: function (name, callback) { return on(name, callback); },
    EventsOn: function (name, callback) { return on(name, callback); },
    EventsOnce: function (name, callback) { return on(name, callback); },
    EventsOff: function () { return function () {}; },
    EventsOffAll: function () {},
    EventsEmit: function () {},
    OnFileDrop: function () { return function () {}; },
    OnFileDropOff: function () {},
    ClipboardSetText: function () { return Promise.resolve(); },
    WindowHide: function () {},
    WindowMinimise: function () {},
    WindowToggleMaximise: function () {},
    Quit: function () {}
  };
  poll();
})();
`

type harnessEvent struct {
	N    int    `json:"n"`
	Name string `json:"name"`
	Data any    `json:"data"`
}

// harnessEvents 攒着后端发给界面的事件，让页面轮询。
type harnessEvents struct {
	mu   sync.Mutex
	list []harnessEvent
}

func (h *harnessEvents) emit(name string, data any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.list = append(h.list, harnessEvent{N: len(h.list) + 1, Name: name, Data: data})
}

func (h *harnessEvents) since(index int) []harnessEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	if index < 0 {
		index = 0
	}
	if index > len(h.list) {
		index = len(h.list)
	}
	return append([]harnessEvent{}, h.list[index:]...)
}

func newHarnessMux(app *App, dist string, events *harnessEvents, quit func()) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		var since int
		_, _ = fmt.Sscan(r.URL.Query().Get("since"), &since)
		writeHarnessJSON(w, events.since(since))
	})
	mux.HandleFunc("POST /call", func(w http.ResponseWriter, r *http.Request) {
		var args []json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			writeHarnessJSON(w, map[string]any{"ok": false, "error": "参数不是 JSON：" + err.Error()})
			return
		}
		data, err := harnessCall(app, r.URL.Query().Get("m"), args)
		if err != nil {
			fmt.Printf("CALL-FAIL %s: %v\n", r.URL.Query().Get("m"), err)
			writeHarnessJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeHarnessJSON(w, map[string]any{"ok": true, "data": data})
	})
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, _ *http.Request) {
		if quit != nil {
			quit()
		}
		_, _ = io.WriteString(w, "bye")
	})
	files := http.FileServer(http.Dir(dist))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 页面开头先注入桥接脚本：把 window.go / window.runtime 接到 /call 上。
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			files.ServeHTTP(w, r)
			return
		}
		page, err := os.ReadFile(filepath.Join(dist, "index.html"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, strings.Replace(string(page), "<head>", "<head>\n<script>"+harnessShim+"</script>", 1))
	})
	return mux
}

func writeHarnessJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}

func TestHarnessServe(t *testing.T) {
	root := strings.TrimSpace(os.Getenv("GGDESK_HARNESS"))
	port := strings.TrimSpace(os.Getenv("GGDESK_HARNESS_PORT"))
	dist := strings.TrimSpace(os.Getenv("GGDESK_HARNESS_DIST"))
	if root == "" || port == "" {
		t.Skip("设 GGDESK_HARNESS=<沙箱目录> 和 GGDESK_HARNESS_PORT=<端口> 才起联调台")
	}
	if dist == "" {
		dist = "frontend/dist"
	}
	distDir, err := filepath.Abs(dist)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(distDir, "index.html")); err != nil {
		t.Fatalf("%s 里没有前端产物（先 npm run build）：%v", distDir, err)
	}

	// 只认沙箱：目录里得同时有数据库和配置，并且不能是测试进程自己找到的那个项目目录——那是真实数据。
	sandbox, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	sandbox = filepath.Clean(sandbox)
	if real := filepath.Clean(projectRoot()); strings.EqualFold(real, sandbox) {
		t.Fatalf("拒绝：GGDESK_HARNESS 指向的是真实数据目录 %s", sandbox)
	}
	for _, needed := range []string{`data\user_data.db`, `config\config.ini`} {
		if _, err := os.Stat(filepath.Join(sandbox, needed)); err != nil {
			t.Fatalf("%s 里没有 %s，不像一个沙箱：%v", sandbox, needed, err)
		}
	}
	previousWd, _ := os.Getwd()
	if err := os.Chdir(sandbox); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previousWd)
	if found := filepath.Clean(projectRoot()); !strings.EqualFold(found, sandbox) {
		t.Fatalf("切进去之后找到的项目目录是 %s，不是沙箱 %s", found, sandbox)
	}

	// 照 startup 的顺序来，只是不注册热键、不放托盘图标、不看鼠标边角：这里只验界面和后端。
	app := NewApp()
	app.hotkey, app.tray = nil, nil
	// The HTTP test bridge must never change native desktop visibility.
	app.migration = testDesktopAt(filepath.Join(sandbox, "Desktop"))
	if err := app.ensureDB(); err != nil {
		t.Fatalf("打开沙箱数据库失败：%v", err)
	}
	if dbPath, _ := filepath.Abs(app.dbPath); !strings.HasPrefix(strings.ToLower(dbPath), strings.ToLower(sandbox)+string(os.PathSeparator)) {
		t.Fatalf("数据库不在沙箱里：%s", app.dbPath)
	}
	events := &harnessEvents{}
	app.scanEvent = events.emit
	app.fence.saveSetting = app.saveSettingValue
	app.fence.progress = func(stage string, done, total int) {
		events.emit(fenceProgressEvent, fenceProgress{Stage: stage, Done: done, Total: total})
	}
	// 联调台不经过 Wails 事件：取到天气时直接进事件队列（和正式版里 a.emitWeather 发的 widgets:weather 一样）。
	app.fence.onWeather = func(snapshot WeatherSnapshot) { events.emit(weatherEvent, snapshot) }
	if err := app.startDesktopPlugins(); err != nil {
		t.Fatalf("打开沙箱插件目录失败：%v", err)
	}
	defer app.fence.shutdown()
	// 「查看桌面」在联调台里只是走个过场：真去按「显示桌面」会把用户正开着的窗口全收起来。
	revealDesktop = func() error { return nil }
	emitUpdateEvent = func(_ context.Context, event string, payload any) { events.emit(event, payload) }

	done := make(chan struct{})
	var once sync.Once
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	mux := newHarnessMux(app, distDir, events, func() { once.Do(func() { close(done) }) })
	server := &http.Server{
		Handler:           harnessLocalOnly(listener.Addr().String(), mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	fmt.Printf("HARNESS_URL=http://127.0.0.1:%s/ (root %s)\n", port, sandbox)

	select {
	case <-done:
	case <-time.After(harnessDeadline):
		t.Log("等到超时，没人叫停")
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdown)
}

// The browser fixture is not a remote control for the host session. Only
// expose explicitly selected actions, even when new Wails methods are added.
func harnessLocalOnly(host string, next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
			http.Error(w, "invalid origin", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/call" {
			switch r.URL.Query().Get("m") {
			case "GetOverview", "GetCategories", "GetCategoryCounts", "GetSettingsBundle", "SaveSettingsBundle",
				"GetDesktopIconsVisible", "SetDesktopIconsVisible", "GetDesktopMigrationState", "PreviewDesktopMigration",
				"MigrateDesktopWithVisibility", "MigrateDesktop", "RestoreDesktopMigration", "RefreshDesktopIcons",
				"GetDesktopFenceState", "GetDesktopWidgetSettings", "GetHotCornerSettings", "GetUpdateState",
				"ListPlugins", "ManagePlugin", "GetSystemTheme", "LoadHomeWallpaper", "SaveHomeTheme", "GetAutoStart", "HotkeysPaused",
				"ListShortcuts", "ListWebSearches", "SystemCommands", "GetIconBase64", "ListShortcutStyles",
				"ShortcutIconOverride", "GetShortcutTarget", "CheckShortcutTarget", "UsageSummary", "GetDataStats",
				"ListBackups", "GetAISettings", "GetAIClassifyOptions", "SaveAIClassifyOptions", "ClearAIClassifyCache",
				"ListBookmarks", "SearchBookmarks", "ImportBookmarks", "SaveBookmark", "DeleteBookmark", "ClearBookmarks",
				"ListNotes", "SaveNote", "DeleteNote", "SearchTaggedShortcuts", "ListShortcutArchives",
				"GetPortableRulesSummary", "GetPortableIconCacheStats", "ScanLibraryMatches", "ResolveOutputPath", "GetEdgeBarSettings",
				"GetSystemMetrics", "ListShortcutCollections", "UpdateShortcutTags", "SaveCollectionTag", "DeleteCollectionTag":
			case "SetLauncherCorners", "SetCompactPanel", "SetWindowTheme", "SetAlwaysOnTop", "LogFrontend", "PauseHotkeys":
				writeHarnessJSON(w, map[string]any{"ok": true, "data": nil})
				return
			default:
				writeHarnessJSON(w, map[string]any{"ok": false, "error": "联调模式未开启此操作：" + r.URL.Query().Get("m")})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		}
		next.ServeHTTP(w, r)
	}))
}

// harnessCall 按 Wails 的调用约定调一个绑定方法：参数是 JSON 数组（结构体参数是一个对象，多个基本类型参数是多个元素），
// 返回值按 JSON 编回去（可以是「一个值」「一个值 + error」或者只有 error），error 就是前端那边 promise 被拒绝的原因。
func harnessCall(app *App, method string, args []json.RawMessage) (any, error) {
	function := reflect.ValueOf(app).MethodByName(method)
	if !function.IsValid() {
		return nil, fmt.Errorf("没有这个方法：%s", method)
	}
	signature := function.Type()
	if signature.NumIn() != len(args) || signature.NumOut() > 2 {
		return nil, fmt.Errorf("%s: want %d args, got %d", method, signature.NumIn(), len(args))
	}
	returnsError := signature.NumOut() > 0 && signature.Out(signature.NumOut()-1) == reflect.TypeOf((*error)(nil)).Elem()
	in := make([]reflect.Value, signature.NumIn())
	for i := range in {
		arg := reflect.New(signature.In(i))
		if len(args[i]) > 0 && !strings.EqualFold(string(args[i]), "null") {
			if err := json.Unmarshal(args[i], arg.Interface()); err != nil {
				return nil, fmt.Errorf("%s arg %d: %w", method, i, err)
			}
		}
		in[i] = arg.Elem()
	}
	var out []reflect.Value
	if signature.IsVariadic() {
		out = function.CallSlice(in)
	} else {
		out = function.Call(in)
	}
	if returnsError {
		if last := out[signature.NumOut()-1]; !last.IsNil() {
			return nil, last.Interface().(error)
		}
		out = out[:signature.NumOut()-1]
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out[0].Interface(), nil
}

// 联调台自己也要有测试：调用约定不能靠猜。
func TestHarnessCallFollowsTheBindingConvention(t *testing.T) {
	app := newShortcutFixture(t)
	createCategoriesFixture(t, app)
	// 结构体参数、多个基本类型参数、返回 (值, error)、只返回 error、未知方法。
	categories, err := harnessCall(app, "GetCategories", []json.RawMessage{[]byte("true")})
	if err != nil || fmt.Sprint(categories) != "[全部 默认]" {
		t.Fatalf("GetCategories = %v, %v", categories, err)
	}
	if _, err := harnessCall(app, "AddSystemCommands", []json.RawMessage{[]byte(`["lock"]`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCall(app, "UpdateShortcutAliases", []json.RawMessage{[]byte("1"), []byte(`"wx weixin"`)}); err != nil {
		t.Fatal(err)
	}
	// 系统命令的执行换成记录器：联调台的约定和真机一致，但测试里绝不能真的执行。
	ran := stubSystemCommandRunner(t)
	if _, err := harnessCall(app, "LaunchShortcut", []json.RawMessage{[]byte("1")}); err != nil {
		t.Fatalf("LaunchShortcut: %v", err)
	}
	if strings.Join(*ran, ",") != "lock" {
		t.Fatalf("system command ran = %v, want [lock]", *ran)
	}
	if _, err := harnessCall(app, "NoSuchMethod", nil); err == nil {
		t.Fatal("unknown methods must be reported")
	}
	if _, err := harnessCall(app, "GetCategories", nil); err == nil {
		t.Fatal("wrong argument counts must be reported")
	}
	// 只返回一个值的、只返回 error 的、什么都不返回的绑定方法也要调得动（v1.7.0 的联调就是在这里栽过）。
	if icon, err := harnessCall(app, "GetIconBase64", []json.RawMessage{[]byte(`""`), []byte(`""`), []byte(`""`), []byte(`""`)}); err != nil || icon != "" {
		t.Fatalf("GetIconBase64 = %v, %v", icon, err)
	}
	if _, err := harnessCall(app, "LogFrontend", []json.RawMessage{[]byte(`"harness"`)}); err != nil {
		t.Fatalf("LogFrontend: %v", err)
	}

	events := &harnessEvents{}
	events.emit("app:navigate", "settings")
	events.emit("scan:progress", map[string]int{"done": 1})
	quit := 0
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html><head><title>x</title></head><body></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := newHarnessMux(app, dist, events, func() { quit += 1 })

	page := httptest.NewRecorder()
	mux.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(page.Body.String(), "<head>\n<script>"+harnessShim) {
		t.Fatalf("index.html was not injected: %s", page.Body.String())
	}
	call := httptest.NewRecorder()
	mux.ServeHTTP(call, httptest.NewRequest("POST", "/call?m=GetCategories", strings.NewReader(`[true]`)))
	if body := call.Body.String(); !strings.Contains(body, `"ok":true`) || !strings.Contains(body, "全部") {
		t.Fatalf("POST /call = %s", body)
	}
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, httptest.NewRequest("POST", "/call?m=NoSuchMethod", strings.NewReader(`[]`)))
	if body := failed.Body.String(); !strings.Contains(body, `"ok":false`) {
		t.Fatalf("POST /call (unknown) = %s", body)
	}
	changed := httptest.NewRecorder()
	mux.ServeHTTP(changed, httptest.NewRequest("GET", "/events?since=1", nil))
	if body := changed.Body.String(); !strings.Contains(body, `"n":2`) || strings.Contains(body, `"n":1`) {
		t.Fatalf("GET /events?since=1 = %s", body)
	}
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/quit", nil))
	if quit != 1 {
		t.Fatalf("quit was called %d times, want 1", quit)
	}
}
