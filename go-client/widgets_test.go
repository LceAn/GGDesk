package main

import (
	"strings"
	"testing"
	"time"
)

// 1980 年的春节是 2 月 16 日（庚申年），2026 年的春节是 2 月 17 日（丙午年），2027 年的春节是 2 月 6 日。
func TestSolarToLunarKnownDates(t *testing.T) {
	cases := []struct {
		day  time.Time
		want string
		leap bool
	}{
		{time.Date(1980, 2, 16, 12, 0, 0, 0, time.Local), "正月初一", false},
		{time.Date(2026, 2, 17, 12, 0, 0, 0, time.Local), "正月初一", false},
		{time.Date(2027, 2, 6, 12, 0, 0, 0, time.Local), "正月初一", false},
		{time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local), "冬月廿二", false},
	}
	for _, tc := range cases {
		got := solarToLunar(tc.day)
		if got.Text != tc.want || got.Leap != tc.leap {
			t.Errorf("solarToLunar(%s) = %q（闰 %v），应为 %q", tc.day.Format("2006-01-02"), got.Text, got.Leap, tc.want)
		}
	}
	if got := solarToLunar(time.Date(2026, 12, 30, 12, 0, 0, 0, time.Local)); got.YearLabel != "丙午年" || got.Zodiac != "马" || got.Year != 2026 {
		t.Errorf("2026 年应当是丙午年（马）：%+v", got)
	}
	// 2025 年闰六月：6 月之后还有闰六月。
	leap := solarToLunar(time.Date(2025, 8, 1, 12, 0, 0, 0, time.Local))
	if !leap.Leap || leap.Month != 6 {
		t.Errorf("2025-08-01 应当是闰六月：%+v", leap)
	}
	if strings.Contains(leap.Text, "闰") != true {
		t.Errorf("闰月的说法里应带「闰」：%q", leap.Text)
	}
	// 超出表范围的年份不炸。
	if got := solarToLunar(time.Date(1850, 1, 1, 12, 0, 0, 0, time.Local)); got.Text != "" {
		t.Errorf("1850 年不该有农历：%+v", got)
	}
}

// 农历每一年的天数在 353–385 之间；表里 201 项（1900–2100）。
func TestLunarTableYears(t *testing.T) {
	if len(lunarYearTable) != 201 {
		t.Fatalf("农历表有 %d 项，应为 201", len(lunarYearTable))
	}
	for year := 1900; year <= 2100; year++ {
		info := lunarInfo(year)
		if info.days < 353 || info.days > 385 {
			t.Errorf("%d 年的农历有 %d 天", year, info.days)
		}
	}
}

// 月历：2026 年 12 月 1 日是周二，31 天；今天 12 月 30 日应当标出来。
func TestCalendarForMonth(t *testing.T) {
	month := calendarFor(2026, time.December, time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local), true)
	if !strings.Contains(month.Title, "2026 年 12 月") || !strings.Contains(month.Title, "丙午年") {
		t.Errorf("标题不对：%q", month.Title)
	}
	if len(month.Weeks) != 5 {
		t.Fatalf("2026 年 12 月应有 5 行，得到 %d", len(month.Weeks))
	}
	// 周一开头：第 1 行第 0 列是 11 月 30 日（不在本月），第 1 列是 12 月 1 日。
	if month.Weeks[0][0].Day != 30 || month.Weeks[0][0].InMonth || month.Weeks[0][1].Day != 1 || !month.Weeks[0][1].InMonth {
		t.Errorf("第一行不对：%+v", month.Weeks[0])
	}
	today := 0
	for _, week := range month.Weeks {
		for _, cell := range week {
			if cell.Today {
				today++
				if cell.Day != 30 {
					t.Errorf("标成今天的是 %d 号", cell.Day)
				}
			}
		}
	}
	if today != 1 {
		t.Errorf("今天应当恰好标出一个，得到 %d 个", today)
	}
	// 周日开头：第 1 行第 0 列是 12 月 1 日。
	// 2026 年 12 月 1 日是周二：周日开头时前面空两格（11 月 29、30 日）。
	sunday := calendarFor(2026, time.December, time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local), false)
	if sunday.Weeks[0][2].Day != 1 || !sunday.Weeks[0][2].InMonth || sunday.Weeks[0][0].InMonth {
		t.Errorf("周日开头第一行不对：%+v", sunday.Weeks[0])
	}
	// 冬至在 12 月 22 日前后标出来。
	found := false
	for _, week := range month.Weeks {
		for _, cell := range week {
			if cell.InMonth && cell.Day == 22 && cell.Festival == "冬至" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("12 月 22 日应当标着冬至")
	}
}

func TestWeatherTextCoversWMOCodes(t *testing.T) {
	cases := map[int]string{0: "晴", 2: "多云", 3: "阴", 45: "雾", 61: "小雨", 73: "雪", 95: "雷阵雨"}
	for code, want := range cases {
		if got := weatherText(code); got != want {
			t.Errorf("weatherText(%d) = %q，应为 %q", code, got, want)
		}
	}
	if got := weatherText(1234); got == "" {
		t.Errorf("没见过的代码也该有个说法")
	}
}

const sampleForecast = `{"timezone":"Asia/Shanghai","current":{"temperature_2m":-0.2,"apparent_temperature":-3.9,"relative_humidity_2m":44,"weather_code":3,"wind_speed_10m":2.8,"is_day":0},"daily":{"time":["2026-12-30","2026-12-31","2027-01-01"],"weather_code":[85,3,0],"temperature_2m_max":[1.9,1.1,-2.1],"temperature_2m_min":[-5.6,-10.7,-12.9],"precipitation_probability_max":[0,30,null]}}`

func TestParseWeatherForecast(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 5, 0, 0, time.UTC)
	got, err := parseWeatherForecast([]byte(sampleForecast), "北京", "Beijing", now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Current.Code != 3 || got.Current.Temperature != -0.2 || got.Current.Humidity != 44 || got.Current.Day || got.Current.WindSpeed != 2.8 {
		t.Errorf("此刻的天气不对：%+v", got.Current)
	}
	if got.Today.High != 1.9 || got.Today.Low != -5.6 || got.Today.Code != 85 || got.Today.Rain != 0 || got.Today.Weekday != "三" {
		t.Errorf("今天的天气不对：%+v", got.Today)
	}
	if got.Tomorrow.High != 1.1 || got.Tomorrow.Rain != 30 || got.Tomorrow.Weekday != "四" {
		t.Errorf("明天的天气不对：%+v", got.Tomorrow)
	}
	// 时间按接口说的地方时（北京）显示：没装时区库的环境（比如精简的 Linux CI）退回机器本地时区，就只核对是 09:05。
	if _, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		if got.UpdatedAt != "17:05" {
			t.Errorf("更新时间应是北京时间 17:05，得到 %q", got.UpdatedAt)
		}
	} else if got.UpdatedAt != "09:05" {
		t.Errorf("没有时区库时应按本地时间显示 09:05，得到 %q", got.UpdatedAt)
	}
	if _, err := parseWeatherForecast([]byte("not json"), "北京", "Beijing", now); err == nil {
		t.Errorf("乱七八糟的内容应当报错")
	}
	if _, err := parseWeatherForecast([]byte(`{"current":{}}`), "北京", "Beijing", now); err == nil {
		t.Errorf("空的回应应当报错")
	}
}

func TestWeatherCityKeyRoundTrip(t *testing.T) {
	key := weatherCityKey("上海", 31.22222, 121.45806)
	if key != "31.22,121.46,上海" {
		t.Fatalf("key = %q", key)
	}
	lat, lon, name, ok := parseWeatherCityKey(key)
	if !ok || lat != 31.22 || lon != 121.46 || name != "上海" {
		t.Fatalf("parseWeatherCityKey(%q) = %v %v %q %v", key, lat, lon, name, ok)
	}
	for _, bad := range []string{"Beijing", "1,2", "a,b,c", "95,0,北", "0,200,某", "1,2,"} {
		if _, _, _, ok := parseWeatherCityKey(bad); ok {
			t.Errorf("parseWeatherCityKey(%q) 不该成立", bad)
		}
	}
	if got := weatherForecastURL(39.9042, 116.4074); !strings.Contains(got, "latitude=39.9") || !strings.Contains(got, "longitude=116.41") || !strings.Contains(got, "weather_code") || !strings.Contains(got, "forecast_days=2") {
		t.Errorf("forecast url 不对：%s", got)
	}
	if got := weatherGeoURL("北京"); !strings.Contains(got, "name=%E5%8C%97%E4%BA%AC") {
		t.Errorf("geocoding url 不对：%s", got)
	}
}

func TestWidgetSettingsRoundTrip(t *testing.T) {
	settings, ok := parseWidgetSettings("")
	if ok || settings.enabledKinds() != nil || settings.Position != "bottom-left" || settings.WeatherAt != "Beijing" || settings.Label != "北京" {
		t.Errorf("空设置应当是默认值：%+v", settings)
	}
	settings, ok = parseWidgetSettings(`{"clock":true,"weather":true,"position":"bottom-left","weatherAt":"31.22,121.46,上海","label":"上海"}`)
	if !ok || len(settings.enabledKinds()) != 2 || settings.enabledKinds()[0] != "clock" || settings.enabledKinds()[1] != "weather" || settings.Label != "上海" {
		t.Errorf("读回来的设置不对：%+v", settings)
	}
	settings, ok = parseWidgetSettings(`{"calendar":true,"position":"somewhere","weatherAt":""}`)
	if !ok || settings.Position != "bottom-left" || settings.WeatherAt != "Beijing" || settings.Label != "北京" || settings.enabledKinds()[0] != "calendar" {
		t.Errorf("不认识的设置应当收成默认值：%+v", settings)
	}
	encoded := encodeWidgetSettings(DesktopWidgetSettings{Clock: true, Position: "bottom-right"})
	if again, ok := parseWidgetSettings(encoded); !ok || !again.Clock || again.Position != "bottom-right" || again.WeatherAt != "Beijing" {
		t.Errorf("存了再读不一样：%q -> %+v", encoded, again)
	}
}

// 左下角：时钟（4×2）和万年历（4×3）并排摆在桌面最后几列，天气（3×3）摆在它们上面；不碰任何图标。
func TestPlaceWidgetsBottomCorners(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1920, Height: 1040}
	// 图标都堆在左上角。
	icons := makeIcons(map[string]int{"shortcut": 30, "system": 2})
	widgets := placeWidgets([]string{"clock", "calendar"}, "bottom-left", grid, icons, nil)
	if len(widgets) != 2 {
		t.Fatalf("应当摆下两个：%+v", widgets)
	}
	clock, calendar := widgets[0], widgets[1]
	if clock.Kind != "clock" || calendar.Kind != "calendar" {
		t.Fatalf("顺序不对：%+v", widgets)
	}
	if clock.Col != 0 || clock.Row != gridRows(grid)-2 || clock.Cols != 4 || clock.Rows != 2 {
		t.Errorf("时钟应在左下角（列 0、最下面两行）：%+v", clock)
	}
	if calendar.Col != 4 || calendar.Row != gridRows(grid)-3 || calendar.Cols != 4 || calendar.Rows != 3 {
		t.Errorf("万年历应紧挨着时钟在右边、高一格：%+v", calendar)
	}
	if calendar.Y+calendar.H > grid.Height || clock.Y+clock.H > grid.Height {
		t.Errorf("小组件顶到了桌面底边外面：%+v", widgets)
	}
	// 右下角：从最右一列起，往左排。
	right := placeWidgets([]string{"clock", "calendar"}, "bottom-right", grid, icons, nil)
	if len(right) != 2 || right[0].Col != gridCols(grid)-4 || right[1].Col != gridCols(grid)-8 {
		t.Errorf("右下角应从最右一列往左排：%+v", right)
	}
}

func TestPlaceWidgetsWrapDoesNotOverlap(t *testing.T) {
	for _, corner := range []string{"bottom-left", "bottom-right"} {
		grid := FenceGrid{SpacingX: 76, SpacingY: 84, Width: 5 * 76, Height: 10 * 84}
		placed := placeWidgets(widgetKinds, corner, grid, nil, nil)
		if len(placed) != len(widgetKinds) {
			t.Fatalf("%s: %+v", corner, placed)
		}
		for i, a := range placed {
			for _, b := range placed[:i] {
				if fenceRectsOverlap(a.X, a.Y, a.W, a.H, b.X, b.Y, b.W, b.H) {
					t.Errorf("%s: %s overlaps %s", corner, a.Kind, b.Kind)
				}
			}
		}
	}
}

// 图标占着的地方不能用：左下角被图标占了，小组件只能另找地方（或者摆不下）。
func TestPlaceWidgetsAvoidsIconsAndBoxes(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1920, Height: 1040}
	icons := makeIcons(map[string]int{"shortcut": 10})
	// 往最下面一行左下角的 4 列各塞一个图标。
	rows := gridRows(grid)
	for i := 0; i < 4; i++ {
		icons = append(icons, DesktopIcon{Index: len(icons), Name: "挡路的", X: grid.OriginX + i*grid.SpacingX, Y: grid.OriginY + (rows-1)*grid.SpacingY})
	}
	widgets := placeWidgets([]string{"clock"}, "bottom-left", grid, icons, nil)
	if len(widgets) != 1 {
		t.Fatalf("应当还能摆下一个：%+v", widgets)
	}
	clock := widgets[0]
	// 时钟占了最下面两行：它的任何一格都不能压到图标上。
	for r := clock.Row; r < clock.Row+clock.Rows; r++ {
		for c := clock.Col; c < clock.Col+clock.Cols; c++ {
			for _, icon := range icons {
				if icon.X == grid.OriginX+c*grid.SpacingX && icon.Y == grid.OriginY+r*grid.SpacingY {
					t.Errorf("时钟压到了图标上：%+v（占着第 %d 列第 %d 行）", clock, c, r)
				}
			}
		}
	}
	// 有格子框时同样避开。
	box := FenceBox{X: grid.OriginX, Y: grid.OriginY + (rows-2)*grid.SpacingY, W: 4 * grid.SpacingX, H: 2 * grid.SpacingY}
	withBox := placeWidgets([]string{"clock"}, "bottom-left", grid, makeIcons(map[string]int{"shortcut": 10}), []FenceBox{box})
	if len(withBox) != 1 {
		t.Fatalf("有格子框时也应当摆得下：%+v", withBox)
	}
	got := withBox[0]
	if fenceRectsOverlap(got.X, got.Y, got.W, got.H, box.X, box.Y, box.W, box.H) {
		t.Errorf("时钟压到了格子框上：%+v（格子框 x=%d..%d y=%d..%d）", got, box.X, box.X+box.W, box.Y, box.Y+box.H)
	}
	// 整块桌面都被图标占住了：一个也摆不下，但不报错、不挪图标。
	full := []DesktopIcon{}
	for r := 0; r < rows; r++ {
		for c := 0; c < gridCols(grid); c++ {
			full = append(full, DesktopIcon{Index: len(full), Name: "满", X: grid.OriginX + c*grid.SpacingX, Y: grid.OriginY + r*grid.SpacingY})
		}
	}
	if got := placeWidgets([]string{"clock", "weather"}, "bottom-left", grid, full, nil); len(got) != 0 {
		t.Errorf("桌面全满时不该摆出组件：%+v", got)
	}
}
