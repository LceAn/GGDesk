//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// 用画布单独画三个小组件（不需要桌面）：时钟 / 万年历 / 天气各在一个已知位置，检查：
// 面板底色、边框、里面有文字像素、格子外面还是色键。用 GGDESK_FENCE_DIR 还能存 PNG 看。
// stableTempDir 是一个固定的临时目录（每次调用都返回同一个，和真实的数据目录一样）。
func stableTempDir(t *testing.T) func() string {
	t.Helper()
	dir := t.TempDir()
	return func() string { return dir }
}

var shownMu sync.Mutex

func syncDo(mu *sync.Mutex, f func())                   { mu.Lock(); defer mu.Unlock(); f() }
func syncList(mu *sync.Mutex, f func() bool) bool       { mu.Lock(); defer mu.Unlock(); return f() }
func syncListValue[T any](mu *sync.Mutex, f func() T) T { mu.Lock(); defer mu.Unlock(); return f() }

func TestWidgetCanvasRendersWidgets(t *testing.T) {
	canvas, err := newFenceCanvas(520, 330)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.close()
	layer := &fenceLayerService{}
	defer func() {
		for _, font := range layer.fonts {
			procDeleteObject.Call(font)
		}
	}()
	widgets := []FenceWidget{
		{Kind: "clock", Title: "时钟", X: 10, Y: 10, W: 300, H: 170},
		{Kind: "calendar", Title: "万年历", X: 320, Y: 10, W: 190, H: 260},
		{Kind: "weather", Title: "天气", X: 10, Y: 190, W: 300, H: 130},
	}
	now := time.Date(2026, 12, 30, 17, 5, 0, 0, time.Local)
	weather := &WeatherSnapshot{City: "北京", CityKey: "Beijing", UpdatedAt: "17:05",
		Current:  weatherNow{Code: 3, Temperature: -0.2, Apparent: -3.9, Humidity: 44, WindSpeed: 2.8},
		Today:    weatherDay{Code: 85, High: 1.9, Low: -5.6, Rain: 0, Weekday: "三"},
		Tomorrow: weatherDay{Code: 3, High: 1.1, Low: -10.7, Rain: 30, Weekday: "四"},
	}
	request := fenceLayerRequest{widgets: widgets, dark: false, scale: 1, weather: weather, now: now}

	pixel := func(x, y int) fenceColor {
		i := (y*canvas.width + x) * 4
		return fenceColor{r: canvas.bits[i+2], g: canvas.bits[i+1], b: canvas.bits[i]}
	}
	nonBackground := func(w FenceWidget, background fenceColor) int {
		count := 0
		for y := w.Y + 2; y < w.Y+w.H-2; y++ {
			for x := w.X + 2; x < w.X+w.W-2; x++ {
				if pixel(x, y) != background {
					count++
				}
			}
		}
		return count
	}

	for _, dark := range []bool{false, true} {
		request.dark = dark
		canvas.clear()
		if err := canvas.renderWidgets(request, layer); err != nil {
			t.Fatal(err)
		}
		procGdiFlush.Call()
		palette := finishFor(widgets[0].Style, dark).palette
		key := fenceColor{r: 0xFF, g: 0x00, b: 0xFF}
		// 格子外面（左下角这里空着）还是色键。
		if got := pixel(5, 5); got != key {
			t.Errorf("dark=%v: 面板外面的 (5,5) 是 %+v，应当是色键", dark, got)
		}
		// 边框是 palette.border，里面大部分是底色。
		if got := pixel(widgets[0].X, widgets[0].Y+widgets[0].H/2); got != palette.border {
			t.Errorf("dark=%v: 时钟左边框是 %+v，应为 %+v", dark, got, palette.border)
		}
		if got := pixel(widgets[0].X+widgets[0].W-1, widgets[0].Y+widgets[0].H/2); got != palette.border {
			t.Errorf("dark=%v: 时钟右边框是 %+v，应为 %+v", dark, got, palette.border)
		}
		if got := pixel(widgets[0].X+widgets[0].W/2, widgets[0].Y+widgets[0].H-3); got != palette.body {
			t.Errorf("dark=%v: 时钟里面靠下是 %+v，应为底色 %+v", dark, got, palette.body)
		}
		for i, w := range widgets {
			if n := nonBackground(w, palette.body); n < 80 {
				t.Errorf("dark=%v: 第 %d 个小组件（%s）里几乎没画出字：非底色的像素只有 %d 个", dark, i, w.Kind, n)
			}
		}
		// 今天（30 号）的圆点：强调色的像素应当能找到。
		accent := 0
		for y := widgets[1].Y; y < widgets[1].Y+widgets[1].H; y++ {
			for x := widgets[1].X; x < widgets[1].X+widgets[1].W; x++ {
				if pixel(x, y) == palette.accent {
					accent++
				}
			}
		}
		if accent < 20 {
			t.Errorf("dark=%v: 万年历里没找到今天的高亮（强调色的像素只有 %d 个）", dark, accent)
		}
		if dir := os.Getenv("GGDESK_FENCE_DIR"); dir != "" {
			name := "widgets-light.png"
			if dark {
				name = "widgets-dark.png"
			}
			_ = os.WriteFile(filepath.Join(dir, name), canvasCrop(canvas, 0, 0, canvas.width, canvas.height, 2), 0644)
		}
	}
}

func TestWidgetCanvasDesktopSizes(t *testing.T) {
	if weatherTempText(-.2) != "0°" || weatherTempText(-10.7) != "-11°" {
		t.Fatal("温度取整不正确")
	}
	for _, scale := range []int{100, 125, 150, 200} {
		factor := float64(scale) / 100
		grid := FenceGrid{SpacingX: scaled(76, factor), SpacingY: scaled(84, factor), Width: scaled(1140, factor), Height: scaled(252, factor)}
		placed := placeWidgets(widgetKinds, "bottom-left", grid, nil, nil)
		if len(placed) != len(widgetKinds) {
			t.Fatalf("scale %d: %+v", scale, placed)
		}
		canvas, err := newFenceCanvas(grid.Width, grid.Height)
		if err != nil {
			t.Fatal(err)
		}
		layer := &fenceLayerService{canvas: canvas}
		defer layer.teardown()
		for _, dark := range []bool{false, true} {
			canvas.clear()
			req := fenceLayerRequest{widgets: placed, scale: factor, dark: dark, now: time.Date(2026, 8, 7, 9, 41, 0, 0, time.Local),
				weather: &WeatherSnapshot{City: "杭州", UpdatedAt: "09:38", Current: weatherNow{Day: true, Code: 2, Temperature: 26, Apparent: 27, Humidity: 58, WindSpeed: 9},
					Today: weatherDay{Weekday: "五", High: 30, Low: 21, Code: 2}, Tomorrow: weatherDay{Weekday: "六", High: 28, Low: 19, Code: 61, Rain: 70}}}
			if err := canvas.renderWidgets(req, layer); err != nil {
				t.Fatal(err)
			}
			// 8 月有六周，7 号恰好是节气，今天的背景应落在第二行周五。
			cal := placed[1]
			highlight := 0
			for y := cal.Y + cal.H*36/100; y < cal.Y+cal.H/2; y++ {
				for x := cal.X + cal.W*56/100; x < cal.X+cal.W*71/100; x++ {
					i := 4 * (y*canvas.width + x)
					if (fenceColor{canvas.bits[i+2], canvas.bits[i+1], canvas.bits[i]}) == widgetPaletteFor(dark).accent {
						highlight++
					}
				}
			}
			if highlight < 80 {
				t.Errorf("scale %d: missing highlight on festival (%d)", scale, highlight)
			}
			if dir := os.Getenv("GGDESK_FENCE_DIR"); dir != "" {
				name := fmt.Sprintf("desktop-%d-%t.png", scale, dark)
				if err := os.WriteFile(filepath.Join(dir, name), canvasCrop(canvas, 0, 0, canvas.width, canvas.height, 1), 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// 天气没取到时也能绘制空状态。
func TestWidgetCanvasWeatherWithoutData(t *testing.T) {
	canvas, err := newFenceCanvas(200, 160)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.close()
	layer := &fenceLayerService{}
	defer func() {
		for _, font := range layer.fonts {
			procDeleteObject.Call(font)
		}
	}()
	request := fenceLayerRequest{widgets: []FenceWidget{{Kind: "weather", Title: "天气", X: 6, Y: 6, W: 180, H: 140}}, scale: 1, now: time.Now()}
	if err := canvas.renderWidgets(request, layer); err != nil {
		t.Fatal(err)
	}
	procGdiFlush.Call()
	body := widgetPaletteFor(false).body
	text := 0
	for y := 10; y < 140; y++ {
		for x := 10; x < 180; x++ {
			i := (y*canvas.width + x) * 4
			if (fenceColor{canvas.bits[i+2], canvas.bits[i+1], canvas.bits[i]}) != body {
				text++
			}
		}
	}
	if text < 40 {
		t.Errorf("没有天气数据时面板里也该写着提示文字：非底色像素 %d", text)
	}
}

// 服务：开了时钟 + 天气、格子没开，refresh 时把小组件交给图层；关掉就不画（图层藏起来）。
// 图层的请求被换成记录器，不碰真的桌面。
func TestFenceServiceShowsWidgetsWithoutFences(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, shown, settings := newFenceTestService(t, view)
	weatherCacheDir = stableTempDir(t)
	// 先把这一份天气数据放进缓存里（store 用 CityKey 认）。
	weatherCache.apply(WeatherSnapshot{City: "北京", CityKey: "Beijing", UpdatedSec: time.Date(2026, 12, 30, 17, 0, 0, 0, time.Local).Unix(),
		Current: weatherNow{Code: 0, Temperature: 3}, Today: weatherDay{High: 5, Low: -2}, Tomorrow: weatherDay{High: 4, Low: -3}})
	t.Cleanup(func() { weatherCache.mu.Lock(); weatherCache.snapshot = nil; weatherCache.mu.Unlock() })

	if err := service.setWidgets(DesktopWidgetSettings{Clock: true, Weather: true, Position: "bottom-left"}); err != nil {
		t.Fatal(err)
	}
	if (*settings)[settingWidgets] == "" {
		t.Errorf("设置没写进配置")
	}
	syncDo(&shownMu, func() { *shown = (*shown)[:0] })
	if err := service.refresh(); err != nil {
		t.Fatal(err)
	}
	if len((*shown)) != 1 {
		t.Fatalf("刷新后应当给图层一次请求，得到 %d 次", len(*shown))
	}
	request := (*shown)[0]
	if len(request.boxes) != 0 {
		t.Errorf("格子没开，不该画格子：%+v", request.boxes)
	}
	if len(request.widgets) != 2 || request.widgets[0].Kind != "clock" || request.widgets[1].Kind != "weather" {
		t.Fatalf("应当画时钟和天气：%+v", request.widgets)
	}
	if request.weather == nil || request.weather.City != "北京" || request.weather.Current.Temperature != 3 {
		t.Errorf("天气数据没带上：%+v", request.weather)
	}
	if request.now.IsZero() {
		t.Errorf("请求里应当带着画这一帧的时刻（时钟要按它画）")
	}
	// 时钟在左下角：列 0、最下面两行；天气紧挨着它右边。
	clock, weather := request.widgets[0], request.widgets[1]
	if clock.Col != 0 || clock.Row != gridRows(request.widgetsGrid(t, view))-2 {
		t.Errorf("时钟应摆在左下角：%+v", clock)
	}
	if weather.Col != 4 {
		t.Errorf("天气应紧挨在时钟右边（列 4）：%+v", weather)
	}
	// 再刷新一次，什么都没变就不重复画。
	if err := service.refresh(); err != nil {
		t.Fatal(err)
	}
	if len(*shown) != 1 {
		t.Errorf("同样的内容不该重复给图层，得到 %d 次", len(*shown))
	}
	// 改位置到右下：马上重画，组件挪到右边。（setWidgets 会顺手起轮询和一次异步重画，先等它做完再量。）
	if err := service.setWidgets(DesktopWidgetSettings{Clock: true, Weather: true, Position: "bottom-right"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		// 往下挪到最右边的那几列（左下角是从左往右排的第 0 列）。
		if syncList(&shownMu, func() bool {
			return len(*shown) > 0 && (*shown)[len(*shown)-1].widgets[0].Col == gridCols(request.widgetsGrid(t, view))-4
		}) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	last := syncListValue(&shownMu, func() fenceLayerRequest { return (*shown)[len(*shown)-1] })
	if len(last.widgets) == 0 || last.widgets[0].Col != gridCols(request.widgetsGrid(t, view))-4 {
		t.Errorf("改到右下后应当重画并挪到最右边：%+v", last.widgets)
	}
	// 全部关掉、格子也没开：图层还显示着 → 下一次刷新要让图层藏起来。
	// setWidgets 收到「都关了」时会异步刷一次、把图层藏掉；这里让 layerShown 一直说「还显示着」，
	// 就能看到那次刷新交出一份空的请求（格子、小组件都没有）。
	syncDo(&shownMu, func() { *shown = (*shown)[:0] })
	service.mu.Lock()
	service.layerShown = func() bool { return true }
	service.mu.Unlock()
	if err := service.setWidgets(DesktopWidgetSettings{}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if syncList(&shownMu, func() bool { return len(*shown) > 0 }) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	last = syncListValue(&shownMu, func() fenceLayerRequest { return (*shown)[len(*shown)-1] })
	if len(*shown) == 0 || len(last.widgets) != 0 || len(last.boxes) != 0 {
		t.Errorf("组件全关、格子没开时应当让图层藏起来（交一份空请求）：%+v", last)
	}
	// 图层已经藏起、内容也没变：再刷新不再给图层发。
	syncDo(&shownMu, func() { *shown = (*shown)[:0] })
	service.mu.Lock()
	service.layerShown = func() bool { return false }
	service.mu.Unlock()
	if err := service.refresh(); err != nil {
		t.Fatal(err)
	}
	if n := syncList(&shownMu, func() bool { return len(*shown) == 0 }); !n {
		t.Errorf("图层已经藏起来了就不该再发请求：%+v", *shown)
	}
}

// 整理之后格子开着、又开了小组件：一次刷新里同时给格子（左上）和小组件（左下）。
func TestFenceServiceShowsWidgetsAlongsideFences(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, shown, _ := newFenceTestService(t, view)
	if _, err := service.organize(); err != nil {
		t.Fatal(err)
	}
	if err := service.setWidgets(DesktopWidgetSettings{Calendar: true, Position: "bottom-left"}); err != nil {
		t.Fatal(err)
	}
	syncDo(&shownMu, func() { *shown = (*shown)[:0] })
	if err := service.refresh(); err != nil {
		t.Fatal(err)
	}
	if len(*shown) != 1 || len((*shown)[0].boxes) != 4 || len((*shown)[0].widgets) != 1 || (*shown)[0].widgets[0].Kind != "calendar" {
		t.Fatalf("应当同时画格子和万年历：%+v", *shown)
	}
	calendar := (*shown)[0].widgets[0]
	for _, box := range (*shown)[0].boxes {
		if fenceRectsOverlap(calendar.X, calendar.Y, calendar.W, calendar.H, box.X, box.Y, box.W, box.H) {
			t.Errorf("万年历压到了格子 %+v 上：%+v", box, calendar)
		}
	}
	// 恢复整理（格子撤掉）后图层还在：小组件还开着。
	syncDo(&shownMu, func() { *shown = (*shown)[:0] })
	if _, err := service.restore(); err != nil {
		t.Fatal(err)
	}
	last := (*shown)[len(*shown)-1]
	if len(last.boxes) != 0 || len(last.widgets) != 1 {
		t.Errorf("恢复后应当只剩小组件：%+v", last)
	}
}

// widgetsGrid 是测试里那块假桌面的网格（和 service 里算出来的一样）。
func (r fenceLayerRequest) widgetsGrid(t *testing.T, view *fakeDesktopView) FenceGrid {
	t.Helper()
	return fenceGridFor(view.icons, view)
}

// state() 里带着小组件设置、摆在哪几格、天气数据。
func TestFenceServiceStateIncludesWidgets(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, _, _ := newFenceTestService(t, view)
	if err := service.setWidgets(DesktopWidgetSettings{Clock: true, Weather: true, Position: "bottom-right", WeatherAt: "31.22,121.46,上海", Label: "上海"}); err != nil {
		t.Fatal(err)
	}
	state := service.state()
	if state.WidgetSettings.Clock != true || state.WidgetSettings.Position != "bottom-right" || state.WidgetSettings.Label != "上海" {
		t.Errorf("状态里的小组件设置不对：%+v", state.WidgetSettings)
	}
	if len(state.Widgets) != 2 || state.Widgets[0].Kind != "clock" || state.Widgets[1].Kind != "weather" {
		t.Errorf("状态里的小组件位置不对：%+v", state.Widgets)
	}
	// 还没取到天气（缓存里没有上海）：nil。
	if state.WidgetWeather != nil {
		t.Errorf("缓存里没有上海的天气，不该有数据：%+v", state.WidgetWeather)
	}
}

// 取天气：假服务器上先按名字查城市（Beijing → 北京），再按坐标取此刻和两天；结果进缓存文件。
func TestFetchWeatherAgainstFakeService(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var forecastQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/search":
			switch r.URL.Query().Get("name") {
			case "Beijing":
				_, _ = w.Write([]byte(`{"results":[{"name":"北京","latitude":39.9042,"longitude":116.4074}]}`))
			case "Shanghai":
				_, _ = w.Write([]byte(`{"results":[{"name":"上海","admin1":"上海市","country":"中国","latitude":31.22222,"longitude":121.45806}]}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		case "/forecast":
			mu.Lock()
			forecastQuery = r.URL.RawQuery
			mu.Unlock()
			_, _ = w.Write([]byte(sampleForecast))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	originalClient, originalEndpoint, originalGeo, originalDir := widgetsHTTPClient, widgetsForecastEndpoint, widgetsGeocodingURL, weatherCacheDir
	widgetsHTTPClient, widgetsForecastEndpoint, widgetsGeocodingURL, weatherCacheDir = server.Client(), server.URL+"/forecast", server.URL+"/search", stableTempDir(t)
	t.Cleanup(func() {
		widgetsHTTPClient, widgetsForecastEndpoint, widgetsGeocodingURL, weatherCacheDir = originalClient, originalEndpoint, originalGeo, originalDir
		weatherCache.mu.Lock()
		weatherCache.snapshot, weatherCache.lastTry, weatherCache.lastErr = nil, time.Time{}, nil
		weatherCache.mu.Unlock()
	})
	weatherCache.mu.Lock()
	weatherCache.snapshot, weatherCache.lastTry, weatherCache.lastErr = nil, time.Time{}, nil
	weatherCache.mu.Unlock()

	service := &desktopFenceService{widgets: DesktopWidgetSettings{Weather: true, Position: "bottom-left", WeatherAt: "Beijing"}, now: func() time.Time { return time.Date(2026, 12, 30, 9, 5, 0, 0, time.UTC) }}
	snapshot, err := service.refreshWeather()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.City != "北京" || snapshot.Current.Temperature != -0.2 || snapshot.Today.High != 1.9 || snapshot.Stale {
		t.Errorf("取回来的天气不对：%+v", snapshot)
	}
	if !strings.Contains(forecastQuery, "latitude=39.9") || !strings.Contains(forecastQuery, "longitude=116.41") {
		t.Errorf("按坐标查天气的请求不对：%s", forecastQuery)
	}
	// 写进了缓存文件；下一次开机读得回来。
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := readWeatherCache("Beijing"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("天气没写进缓存文件")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// 别的城市标识读不出这份缓存。
	if _, ok := readWeatherCache("31.22,121.46,上海"); ok {
		t.Errorf("缓存应当按城市区分")
	}

	// 城市标识里带着坐标时不去查名字。
	mu.Lock()
	paths = nil
	mu.Unlock()
	service.widgets = DesktopWidgetSettings{Weather: true, WeatherAt: "31.22,121.46,上海", Label: "上海"}
	snapshot, err = service.refreshWeather()
	if err != nil || snapshot.City != "上海" || snapshot.CityKey != "31.22,121.46,上海" {
		t.Fatalf("按坐标取天气不对：%+v %v", snapshot, err)
	}
	mu.Lock()
	for _, path := range paths {
		if path == "/search" {
			t.Errorf("带着坐标的城市不该再按名字查：%v", paths)
		}
	}
	mu.Unlock()

	// 按名字搜城市：返回候选（默认城市保持原来的标识，其他的是「纬度,经度,名字」）。
	mu.Lock()
	paths = nil
	mu.Unlock()
	cities, err := searchWeatherCities("Shanghai", 6)
	if err != nil || len(cities) != 1 || cities[0].Name != "上海" || cities[0].Admin != "上海市" || cities[0].Key != "31.22,121.46,上海" || cities[0].Lat < 31.22 || cities[0].Lat > 31.23 || cities[0].Lon < 121.45 || cities[0].Lon > 121.46 {
		t.Fatalf("按名字搜城市不对：%+v %v", cities, err)
	}
	// 搜默认城市的名字：标识还是 Beijing。
	if cities, err := searchWeatherCities("Beijing", 6); err != nil || len(cities) != 1 || cities[0].Key != "Beijing" {
		t.Fatalf("默认城市的搜索不对：%+v %v", cities, err)
	}
	if _, err := searchWeatherCities("  ", 6); err == nil {
		t.Errorf("空名字应当报错")
	}
	// 搜到的城市标识能直接用来取天气（带着坐标，不再查名字）。
	if _, _, name, ok := parseWeatherCityKey(cities[0].Key); !ok || name != "上海" {
		t.Errorf("搜到的城市标识读不回来：%q", cities[0].Key)
	}

	// 取不到：报出原因，旧数据标成「旧」。
	server.Close()
	old, err := service.refreshWeather()
	if err == nil || !strings.Contains(err.Error(), "连不上天气服务") {
		t.Errorf("服务连不上时应当说连不上，得到 %v", err)
	}
	if old == nil || !old.Stale {
		t.Errorf("取不到时应当留着旧数据并标成旧的：%+v", old)
	}
}

// 取到的天气会通过 onWeather 通知界面。
func TestRefreshWeatherNotifiesListener(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sampleForecast))
	}))
	defer server.Close()
	originalClient, originalEndpoint, originalDir := widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir
	widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir = server.Client(), server.URL+"/forecast", stableTempDir(t)
	t.Cleanup(func() {
		widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir = originalClient, originalEndpoint, originalDir
		weatherCache.mu.Lock()
		weatherCache.snapshot, weatherCache.lastTry = nil, time.Time{}
		weatherCache.mu.Unlock()
	})
	var got []WeatherSnapshot
	service := &desktopFenceService{
		widgets:   DesktopWidgetSettings{Weather: true, WeatherAt: "31.22,121.46,上海", Label: "上海"},
		now:       func() time.Time { return time.Date(2026, 12, 30, 9, 5, 0, 0, time.UTC) },
		onWeather: func(s WeatherSnapshot) { got = append(got, s) },
	}
	if _, err := service.refreshWeather(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].City != "上海" || got[0].Current.Code != 3 {
		t.Errorf("取到天气后应当通知界面一次：%+v", got)
	}
}

// 启动时从配置里读回小组件设置（上一次存下的样子）。
func TestFenceServiceStartRestoresWidgetSettings(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, _, settings := newFenceTestService(t, view)
	(*settings)[settingWidgets] = `{"clock":true,"calendar":false,"weather":false,"position":"bottom-right","weatherAt":"Beijing","label":"北京"}`
	service.start()
	defer service.shutdown()
	if got := service.widgetsSettings(); !got.Clock || got.Position != "bottom-right" {
		t.Errorf("启动后没读回小组件设置：%+v", got)
	}
}

// 服务能取到的天气数据编码成 JSON 交给界面时不丢字段（前端要读它画缩略图里的天气）。
func TestWeatherSnapshotJSONShape(t *testing.T) {
	data, err := json.Marshal(WeatherSnapshot{City: "北京", CityKey: "Beijing", UpdatedAt: "17:05", Current: weatherNow{Code: 3, Temperature: -0.2, Humidity: 44, WindSpeed: 2.8}, Today: weatherDay{Code: 85, High: 1.9, Low: -5.6, Weekday: "三"}, Tomorrow: weatherDay{Weekday: "四"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"city":"北京"`, `"temperature":-0.2`, `"humidity":44`, `"windSpeed":2.8`, `"high":1.9`, `"low":-5.6`, `"weekday":"三"`, `"code":3`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("天气数据的 JSON 里少了 %s：%s", field, data)
		}
	}
}

// 系统从浅色切到深色：SetWindowTheme 之后让桌面图形层重画；第一次（启动时）不算切换。
func TestSetWindowThemeNotifiesLayerOnSystemThemeChange(t *testing.T) {
	previous := systemIsDark
	dark := false
	systemIsDark = func() bool { return dark }
	t.Cleanup(func() { systemIsDark = previous })
	app := &App{fence: &desktopFenceService{}}
	calls := 0
	app.fence.onSystemTheme = func() { calls++ }
	app.SetWindowTheme("system")
	if app.systemTheme != "light" || calls != 0 {
		t.Fatalf("第一次只是记下系统颜色：systemTheme=%q calls=%d", app.systemTheme, calls)
	}
	dark = true
	app.SetWindowTheme("system")
	if app.systemTheme != "dark" || calls != 1 {
		t.Fatalf("切到深色应当叫图层一声：systemTheme=%q calls=%d", app.systemTheme, calls)
	}
	app.SetWindowTheme("system")
	if calls != 1 {
		t.Errorf("颜色没变就不该再叫：calls=%d", calls)
	}
	if got := app.GetSystemTheme(); got != "dark" {
		t.Errorf("GetSystemTheme = %q，应为 dark", got)
	}
}

// 定时天气刷新：取失败、手里还有旧数据时，把它标成「旧」并通知界面（图层会跟着重画）。
func TestRefreshWeatherIfStaleMarksOldDataOnFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()
	originalClient, originalEndpoint, originalDir := widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir
	widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir = server.Client(), server.URL+"/forecast", stableTempDir(t)
	t.Cleanup(func() {
		widgetsHTTPClient, widgetsForecastEndpoint, weatherCacheDir = originalClient, originalEndpoint, originalDir
		weatherCache.mu.Lock()
		weatherCache.snapshot, weatherCache.lastTry, weatherCache.lastErr = nil, time.Time{}, nil
		weatherCache.mu.Unlock()
	})
	now := time.Date(2026, 12, 30, 9, 5, 0, 0, time.UTC)
	old := WeatherSnapshot{City: "上海", CityKey: "31.22,121.46,上海", UpdatedSec: now.Add(-time.Hour).Unix(), UpdatedAt: "16:05", Current: weatherNow{Code: 0, Temperature: 3}}
	weatherCache.mu.Lock()
	weatherCache.snapshot, weatherCache.lastTry, weatherCache.lastErr = &old, time.Time{}, nil
	weatherCache.mu.Unlock()
	var notified []WeatherSnapshot
	service := &desktopFenceService{
		widgets:   DesktopWidgetSettings{Weather: true, WeatherAt: "31.22,121.46,上海", Label: "上海"},
		now:       func() time.Time { return now },
		openView:  nil, // 没有界面：refreshWeather 不会去刷新桌面
		onWeather: func(s WeatherSnapshot) { notified = append(notified, s) },
	}
	service.refreshWeatherIfStale()
	if len(notified) != 1 || !notified[0].Stale || notified[0].City != "上海" {
		t.Fatalf("取失败后应当把旧数据标成「旧」并通知一次：%+v", notified)
	}
	if got := weatherCache.current(service.widgets); got == nil || !got.Stale {
		t.Errorf("内存里的那份也应当标成旧")
	}
}
