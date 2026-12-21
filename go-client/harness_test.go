package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// 端到端联调台：把真实的 App 方法按 Wails 绑定的调用约定通过本机 HTTP 暴露出来，
// 让构建好的前端页面（frontend/dist）在任意浏览器里跑起来，由自动化脚本操作界面。
// 用途是没有交互桌面时（屏幕保护、锁屏）仍能对界面做真实验收：数据库、配置、图标提取、
// 系统命令的执行都是真的，只是不经过 WebView2 窗口。普通 go test 不会运行它。
//
// 用法：
//
//	GGDESK_HARNESS=1 GGDESK_HARNESS_DIST=<frontend/dist> GGDESK_HARNESS_SHIM=<harness-shim.js> go test -run TestHarnessServe -timeout 0
//
// 数据库和配置按和正式版一样的规则定位（运行目录旁的 data/ config/），所以要在沙箱目录里跑。

var harnessShimPath string

func newHarnessMux(t *testing.T, app *App, dist string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/call", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string            `json:"method"`
			Args   []json.RawMessage `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		result, err := harnessCall(app, request.Method, request.Args)
		if err != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result})
	})
	mux.HandleFunc("/harness-shim.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, harnessShimPath)
	})
	files := http.FileServer(http.Dir(dist))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 页面开头先注入桥接脚本：把 window.go / window.runtime 接到 /call 上。
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			page, err := os.ReadFile(filepath.Join(dist, "index.html"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			page = bytes.Replace(page, []byte("<head>"), []byte(`<head><script src="/harness-shim.js"></script>`), 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}

func TestHarnessServe(t *testing.T) {
	if os.Getenv("GGDESK_HARNESS") == "" {
		t.Skip("set GGDESK_HARNESS=1 to start the end-to-end harness")
	}
	dist := os.Getenv("GGDESK_HARNESS_DIST")
	harnessShimPath = os.Getenv("GGDESK_HARNESS_SHIM")
	if dist == "" || harnessShimPath == "" {
		t.Fatal("GGDESK_HARNESS_DIST and GGDESK_HARNESS_SHIM are required")
	}
	app := NewApp()
	// 没有窗口：不起热键线程和托盘，其余（数据库、配置、图标、启动）都是真的。
	if err := app.ensureDB(); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("HARNESS_URL=http://%s/\n", listener.Addr())
	server := &http.Server{Handler: newHarnessMux(t, app, dist), ReadHeaderTimeout: 30 * time.Minute}
	_ = server.Serve(listener)
}

// harnessCall 按 Wails 的调用约定调一个绑定方法：参数是 JSON 数组（结构体参数是一个对象，多个基本类型参数是多个元素），
// 返回值里的 error 变成响应里的错误。
func harnessCall(app *App, method string, args []json.RawMessage) (any, error) {
	function := reflect.ValueOf(app).MethodByName(method)
	if !function.IsValid() {
		return nil, fmt.Errorf("unknown method %q", method)
	}
	signature := function.Type()
	if len(args) != signature.NumIn() {
		return nil, fmt.Errorf("%s: want %d args, got %d", method, signature.NumIn(), len(args))
	}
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
	out := function.Call(in)
	if len(out) == 0 {
		return nil, nil
	}
	last := out[len(out)-1]
	if last.Type() == reflect.TypeOf((*error)(nil)).Elem() {
		if !last.IsNil() {
			return nil, last.Interface().(error)
		}
		if len(out) > 1 {
			return out[0].Interface(), nil
		}
		return nil, nil
	}
	return last.Interface(), nil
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
	page := httptest.NewRecorder()
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html><head><title>x</title></head><body></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	harnessShimPath = filepath.Join(t.TempDir(), "shim.js")
	if err := os.WriteFile(harnessShimPath, []byte("window.go = 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	newHarnessMux(t, app, dist).ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(page.Body.String(), `<head><script src="/harness-shim.js"></script>`) {
		t.Fatalf("index.html was not injected: %s", page.Body.String())
	}
}
