package main

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// 桌面小组件（v1.9.0）：和桌面格子画在同一张图层上（壁纸上面、图标下面），摆在桌面空着的格子里，
// 不挪任何图标。支持时钟、万年历、天气、蓝牙电量。
//
// 这一份文件是不带平台后缀的通用部分：设置项和数据、日历、天气的解析、在桌面上找空位排版；
// 怎么画、怎么取天气在各自的 *_windows.go 里。

var widgetKinds = []string{"clock", "calendar", "weather", "bluetooth"}

func isWidgetKind(kind string) bool {
	for _, k := range widgetKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// 桌面小组件的设置项。位置只有「左下」「右下」两种：那两块地方大多空着，图标集中在左上角。
const (
	settingWidgets         = "desktop_widgets"
	settingWidgetsPos      = "desktop_widgets_position"
	settingWidgetWeather   = "desktop_widgets_weather_city"
	defaultWidgetPos       = "bottom-left"
	defaultWidgetCity      = "Beijing"
	weatherEvent           = "widgets:weather"
	widgetWeatherCacheFile = "widgets-weather.json"
)

// widgetCorner 是「左下 / 右下」：在桌面空着的格子区域里从哪个角开始摆、怎么对齐。
type widgetCorner struct {
	x0, x1 int     // 水平范围（像素）
	alignX float64 // 0 = 从 x0 往右排（和 x0 对齐）；1 = 从 x1 往左排（和 x1 对齐）
	yEnd   int     // 竖直方向的起点：从这里向上排（留着任务栏）
	fromY  int     // 竖直方向的堆叠起点（最低那一行）；多行时向上生长
}

const (
	widgetBaseX   = 76 // 100% 缩放时一个图标格子的宽
	widgetBaseY   = 84 // 100% 缩放时一个图标格子的高
	widgetPad     = 10 // 组件之间留的间距（100% 缩放时的像素）
	widgetMinSize = 45 // 缩放后最小的边长（像素），再小就看不清
)

// DesktopWidgetSettings 是界面读写的一组小组件设置。
type DesktopWidgetSettings struct {
	Clock     bool   `json:"clock"`
	Calendar  bool   `json:"calendar"`
	Weather   bool   `json:"weather"`
	Bluetooth bool   `json:"bluetooth"`
	Position  string `json:"position"`  // "bottom-left" | "bottom-right"
	WeatherAt string `json:"weatherAt"` // 天气城市标识：默认城市的英文名，或者 "lat,lon,城市名"
	Label     string `json:"label"`     // 天气城市的显示名，比如「北京」
}

// defaultDesktopWidgetSettings 是没设置过时的样子：全部关闭，位置左下，城市是系统默认城市。
func defaultDesktopWidgetSettings() DesktopWidgetSettings {
	return DesktopWidgetSettings{Position: defaultWidgetPos, WeatherAt: defaultWidgetCity, Label: defaultWidgetLabel(defaultWidgetCity)}
}

// enabledKinds 返回开着的小组件，顺序固定为时钟、万年历、天气、蓝牙电量（也就是它们在桌面上排的先后）。
func (s DesktopWidgetSettings) enabledKinds() []string {
	var kinds []string
	for _, kind := range widgetKinds {
		switch kind {
		case "clock":
			if s.Clock {
				kinds = append(kinds, kind)
			}
		case "calendar":
			if s.Calendar {
				kinds = append(kinds, kind)
			}
		case "weather":
			if s.Weather {
				kinds = append(kinds, kind)
			}
		case "bluetooth":
			if s.Bluetooth {
				kinds = append(kinds, kind)
			}
		}
	}
	return kinds
}

// normalize 把读进来的设置收进合理范围：不认识的文字当默认值。
func (s DesktopWidgetSettings) normalize() DesktopWidgetSettings {
	if s.Position != "bottom-left" && s.Position != "bottom-right" {
		s.Position = defaultWidgetPos
	}
	// 城市标识是空的、或者是默认城市的英文名时，界面上显示中文名「北京」。
	placeholder := strings.TrimSpace(s.Label) == "" || s.Label == defaultWidgetCity || s.Label == defaultWidgetLabel(s.WeatherAt)
	if strings.TrimSpace(s.WeatherAt) == "" {
		s.WeatherAt = defaultWidgetCity
		s.Label = defaultWidgetLabel(defaultWidgetCity)
	} else if placeholder {
		s.Label = defaultWidgetLabel(s.WeatherAt)
	}
	return s
}

// defaultWidgetLabel 给一个城市标识一个能读的名字：默认城市显示「北京」，其他的就是原样。
func defaultWidgetLabel(at string) string {
	switch strings.ToLower(strings.TrimSpace(at)) {
	case "", defaultWidgetCity, "beijing":
		return "北京"
	}
	return at
}

// parseWidgetSettings 读回设置；写得不对的当没有。
func parseWidgetSettings(text string) (DesktopWidgetSettings, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return defaultDesktopWidgetSettings(), false
	}
	var settings DesktopWidgetSettings
	if err := json.Unmarshal([]byte(text), &settings); err != nil {
		return defaultDesktopWidgetSettings(), false
	}
	return settings.normalize(), true
}

// encodeWidgetSettings 把设置写成一行 JSON 存进配置。
func encodeWidgetSettings(settings DesktopWidgetSettings) string {
	data, err := json.Marshal(settings.normalize())
	if err != nil {
		return ""
	}
	return string(data)
}

// ---------- 万年历 ----------

var (
	weekdayShort = [...]string{"日", "一", "二", "三", "四", "五", "六"}
	// 农历的月、日、干支、生肖（只用固定的几个汉字，不用农历库）。
	lunarMonthNames = [...]string{"正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}
	lunarDayNames   = [...]string{
		"初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
		"十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
		"廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
	}
	heavenlyStems   = [...]string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
	earthlyBranches = [...]string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"}
	zodiacNames     = [...]string{"鼠", "牛", "虎", "兔", "龙", "蛇", "马", "羊", "猴", "鸡", "狗", "猪"}
)

// lunarYearInfo 是一年农历的布局：闰哪个月（0 表示没有闰月）、每个月的天数（13 项，闰月也占一项）、
// 从正月初一到腊月结束一共多少天。1900–2100 年的数据（常见的农历查表）。
type lunarYearInfo struct {
	leapMonth int
	months    [13]int
	days      int
}

// lunarYearTable 是 1900–2100 年的农历（从 1900 年起，每年一项）。
var lunarYearTable = [...]uint32{
	0x04bd8, 0x04ae0, 0x0a570, 0x054d5, 0x0d260, 0x0d950, 0x16554, 0x056a0, 0x09ad0, 0x055d2,
	0x04ae0, 0x0a5b6, 0x0a4d0, 0x0d250, 0x1d255, 0x0b540, 0x0d6a0, 0x0ada2, 0x095b0, 0x14977,
	0x04970, 0x0a4b0, 0x0b4b5, 0x06a50, 0x06d40, 0x1ab54, 0x02b60, 0x09570, 0x052f2, 0x04970,
	0x06566, 0x0d4a0, 0x0ea50, 0x06e95, 0x05ad0, 0x02b60, 0x186e3, 0x092e0, 0x1c8d7, 0x0c950,
	0x0d4a0, 0x1d8a6, 0x0b550, 0x056a0, 0x1a5b4, 0x025d0, 0x092d0, 0x0d2b2, 0x0a950, 0x0b557,
	0x06ca0, 0x0b550, 0x15355, 0x04da0, 0x0a5b0, 0x14573, 0x052b0, 0x0a9a8, 0x0e950, 0x06aa0,
	0x0aea6, 0x0ab50, 0x04b60, 0x0aae4, 0x0a570, 0x05260, 0x0f263, 0x0d950, 0x05b57, 0x056a0,
	0x096d0, 0x04dd5, 0x04ad0, 0x0a4d0, 0x0d4d4, 0x0d250, 0x0d558, 0x0b540, 0x0b6a0, 0x195a6,
	0x095b0, 0x049b0, 0x0a974, 0x0a4b0, 0x0b27a, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570,
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x055c0, 0x0ab60, 0x096d5, 0x092e0,
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5,
	0x0a950, 0x0b4a0, 0x0baa4, 0x0ad50, 0x055d9, 0x04ba0, 0x0a5b0, 0x15176, 0x052b0, 0x0a930,
	0x07954, 0x06aa0, 0x0ad50, 0x05b52, 0x04b60, 0x0a6e6, 0x0a4e0, 0x0d260, 0x0ea65, 0x0d530,
	0x05aa0, 0x076a3, 0x096d0, 0x04afb, 0x04ad0, 0x0a4d0, 0x1d0b6, 0x0d250, 0x0d520, 0x0dd45,
	0x0b5a0, 0x056d0, 0x055b2, 0x049b0, 0x0a577, 0x0a4b0, 0x0aa50, 0x1b255, 0x06d20, 0x0ada0,
	0x14b63, 0x09370, 0x049f8, 0x04970, 0x064b0, 0x168a6, 0x0ea50, 0x06b20, 0x1a6c4, 0x0aae0,
	0x0a2e0, 0x0d2e3, 0x0c960, 0x0d557, 0x0d4a0, 0x0da50, 0x05d55, 0x056a0, 0x0a6d0, 0x055d4,
	0x052d0, 0x0a9b8, 0x0a950, 0x0b4a0, 0x0b6a6, 0x0ad50, 0x055a0, 0x0aba4, 0x0a5b0, 0x052b0,
	0x0b273, 0x06930, 0x07337, 0x06aa0, 0x0ad50, 0x14b55, 0x04b60, 0x0a570, 0x054e4, 0x0d160,
	0x0e968, 0x0d520, 0x0daa0, 0x16aa6, 0x056d0, 0x04ae0, 0x0a9d4, 0x0a2d0, 0x0d150, 0x0f252,
	0x0d520,
}

// lunarBaseDate 是农历 1900 年正月初一公历的日子。
var lunarBaseDate = time.Date(1900, 1, 31, 0, 0, 0, 0, time.UTC)

func lunarInfo(year int) lunarYearInfo {
	if year < 1900 || year > 2100 {
		return lunarYearInfo{}
	}
	value := lunarYearTable[year-1900]
	info := lunarYearInfo{leapMonth: int(value & 0xf)}
	for month := 1; month <= 12; month++ {
		days := 29
		if value&(0x10000>>month) != 0 {
			days = 30
		}
		info.months[month-1] = days
		info.days += days
	}
	if info.leapMonth > 0 {
		days := 29
		if value&0x10000 != 0 {
			days = 30
		}
		info.months[12] = days
		info.days += days
	}
	return info
}

// lunarDate 把公历日子换成农历：哪一年（干支 + 生肖）、几月、初几、是不是闰月。
type lunarDate struct {
	Year      int
	Month     int
	Day       int
	Leap      bool
	YearLabel string // 丙午年
	Zodiac    string // 马
	Text      string // 冬月十七 / 闰六月十二
}

func solarToLunar(day time.Time) lunarDate {
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	offset := int(date.Sub(lunarBaseDate).Hours() / 24)
	if offset < 0 || day.Year() < 1900 || day.Year() > 2100 {
		return lunarDate{}
	}
	year, month, isLeap := 1900, 1, false
	for year <= 2100 {
		days := lunarInfo(year).days
		if offset < days {
			break
		}
		offset -= days
		year++
	}
	if year > 2100 {
		return lunarDate{}
	}
	info := lunarInfo(year)
	for month = 1; month <= 12; month++ {
		days := info.months[month-1]
		if offset < days {
			break
		}
		offset -= days
		if info.leapMonth == month {
			leapDays := info.months[12]
			if offset < leapDays {
				isLeap = true
				break
			}
			offset -= leapDays
		}
	}
	// 干支：1900 年是庚子年（甲子序号 36）。
	cycle := (year - 1900 + 36) % 60
	stem, branch := cycle%10, cycle%12
	if offset < 0 || month < 1 || month > 12 {
		return lunarDate{}
	}
	lunar := lunarDate{Year: year, Month: month, Day: offset + 1, Leap: isLeap,
		YearLabel: heavenlyStems[stem] + earthlyBranches[branch] + "年", Zodiac: zodiacNames[branch]}
	monthText := lunarMonthNames[month-1] + "月"
	if lunar.Leap {
		monthText = "闰" + monthText
	}
	lunar.Text = monthText + lunarDayNames[offset]
	return lunar
}

// calendarCell 是月历里的一格：几号、是不是这个月、是不是今天、有没有节假日记号。
type calendarCell struct {
	Day      int
	InMonth  bool
	Today    bool
	Festival string // 节气或节日，最多一个字或两个字
}

// calendarMonth 是一个月的月历（以周一为一行开头），和标题文字。
type calendarMonth struct {
	Title string // 2027 年 1 月 · 丙午年
	Weeks [][]calendarCell
}

// solarTerms 是二十四个节气里在固定公历日子的那几个常见的近似（够万年历上标出来）。
var solarTerms = map[string]string{
	"0105": "小寒", "0120": "大寒", "0204": "立春", "0219": "雨水", "0305": "惊蛰", "0320": "春分",
	"0405": "清明", "0420": "谷雨", "0505": "立夏", "0521": "小满", "0605": "芒种", "0621": "夏至",
	"0707": "小暑", "0723": "大暑", "0807": "立秋", "0823": "处暑", "0907": "白露", "0923": "秋分",
	"1008": "寒露", "1023": "霜降", "1107": "立冬", "1122": "小雪", "1207": "大雪", "1222": "冬至",
}

var solarFestivals = map[string]string{
	"0101": "元旦", "0501": "劳动", "1001": "国庆",
}

// calendarFor 排出一个月的月历。firstMonday 为真时一行从周一开始（默认），否则从周日开始。
func calendarFor(year int, month time.Month, today time.Time, firstMonday bool) calendarMonth {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	days := time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()
	offset := int(first.Weekday()) // 周日 = 0，正好是「周日开头」时前面空几格
	if firstMonday {
		offset = (offset + 6) % 7 // 周一 = 0
	}
	cells := make([][]calendarCell, 0, 6)
	row := make([]calendarCell, 7)
	col := 0
	fill := func(day time.Time, inMonth bool) calendarCell {
		cell := calendarCell{Day: day.Day(), InMonth: inMonth, Today: sameDate(day, today)}
		if inMonth {
			key := day.Format("0102")
			if term, ok := solarTerms[key]; ok {
				cell.Festival = term
			} else if festival, ok := solarFestivals[key]; ok && day.Month() != 5 && day.Month() != 10 {
				cell.Festival = festival
			}
		}
		return cell
	}
	for i := 0; i < offset; i++ {
		row[col] = fill(first.AddDate(0, 0, i-offset), false)
		col++
	}
	for d := 0; d < days; d++ {
		if col == 7 {
			cells = append(cells, row)
			row = make([]calendarCell, 7)
			col = 0
		}
		row[col] = fill(first.AddDate(0, 0, d), true)
		col++
	}
	if col > 0 {
		for next := 1; col < 7; next++ {
			row[col] = fill(first.AddDate(0, 0, days+next-1), false)
			col++
		}
		cells = append(cells, row)
	}
	title := first.Format("2006 年 1 月")
	if lunar := solarToLunar(first); lunar.YearLabel != "" {
		title += " · " + lunar.YearLabel
	}
	return calendarMonth{Title: title, Weeks: cells}
}

func sameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

// ---------- 天气（Open-Meteo，不需要密钥） ----------

// weatherNow 是此刻的天气（气温取整，风速 km/h，次数百分比）。
type weatherNow struct {
	Code        int     `json:"code"`
	Temperature float64 `json:"temperature"`
	Apparent    float64 `json:"apparent"`
	Humidity    int     `json:"humidity"`
	WindSpeed   float64 `json:"windSpeed"`
	Day         bool    `json:"day"`
}

// weatherDay 是今天或接下来几天的概况。
type weatherDay struct {
	Date    string  `json:"date"`
	Weekday string  `json:"weekday"`
	Code    int     `json:"code"`
	High    float64 `json:"high"`
	Low     float64 `json:"low"`
	Rain    int     `json:"rain"` // 降水概率 %
}

// WeatherSnapshot 是天气小组件要画的全部内容：城市、此刻、今天、明天，什么时候取的。
type WeatherSnapshot struct {
	City       string     `json:"city"`
	CityKey    string     `json:"cityKey"`
	Current    weatherNow `json:"current"`
	Today      weatherDay `json:"today"`
	Tomorrow   weatherDay `json:"tomorrow"`
	UpdatedAt  string     `json:"updatedAt"`
	UpdatedSec int64      `json:"updatedSec"`
	Timezone   string     `json:"timezone"`
	Stale      bool       `json:"stale"` // 取不到新的，这是旧数据
	Error      string     `json:"error"`
}

// weatherText 是 WMO 天气代码的中文说法（Open-Meteo 的 weather_code）。
func weatherText(code int) string {
	switch code {
	case 0:
		return "晴"
	case 1:
		return "少云"
	case 2:
		return "多云"
	case 3:
		return "阴"
	case 45, 48:
		return "雾"
	case 51, 53, 55:
		return "毛毛雨"
	case 56, 57:
		return "冻毛毛雨"
	case 61:
		return "小雨"
	case 63:
		return "中雨"
	case 65:
		return "大雨"
	case 66, 67:
		return "冻雨"
	case 71, 73, 75:
		return "雪"
	case 77:
		return "米雪"
	case 80, 81, 82:
		return "阵雨"
	case 85, 86:
		return "阵雪"
	case 95:
		return "雷阵雨"
	case 96, 99:
		return "雷雨冰雹"
	}
	return "未知"
}

// 下面的结构对应 Open-Meteo 的 JSON 字段。
type weatherForecastResponse struct {
	Timezone string `json:"timezone"`
	Current  struct {
		Temperature *float64 `json:"temperature_2m"`
		Apparent    *float64 `json:"apparent_temperature"`
		Humidity    *float64 `json:"relative_humidity_2m"`
		Code        *int     `json:"weather_code"`
		Wind        *float64 `json:"wind_speed_10m"`
		IsDay       *int     `json:"is_day"`
	} `json:"current"`
	Daily struct {
		Time []string   `json:"time"`
		Code []int      `json:"weather_code"`
		High []float64  `json:"temperature_2m_max"`
		Low  []float64  `json:"temperature_2m_min"`
		Rain []*float64 `json:"precipitation_probability_max"`
	} `json:"daily"`
}

// weatherForecastURL 拼出查询某个坐标的接口地址（坐标用逗号隔开的两位小数，限定范围）。
func weatherForecastURL(lat, lon float64) string {
	query := url.Values{}
	query.Set("latitude", formatCoord(lat))
	query.Set("longitude", formatCoord(lon))
	query.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m,is_day")
	query.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max")
	query.Set("timezone", "auto")
	query.Set("forecast_days", "2")
	return "https://api.open-meteo.com/v1/forecast?" + query.Encode()
}

var weatherCityURL = "https://geocoding-api.open-meteo.com/v1/search"

// weatherGeoURL 拼出按名字查城市的地址（只在默认城市用）。
func weatherGeoURL(name string) string {
	query := url.Values{}
	query.Set("name", name)
	query.Set("count", "1")
	query.Set("language", "zh")
	return weatherCityURL + "?" + query.Encode()
}

func formatCoord(value float64) string {
	return strings.TrimRight(strings.TrimRight(strconvFormatFloat(value, 2), "0"), ".")
}

func strconvFormatFloat(value float64, places int) string {
	text := strings.TrimSpace(strings.TrimRight(strings.TrimRight(formatFloatFixed(value, places), "0"), "."))
	if text == "" || text == "-" {
		return "0"
	}
	return text
}

// formatFloatFixed 是固定的几位小数，四舍五入。
func formatFloatFixed(value float64, places int) string {
	pow := math.Pow10(places)
	scaled := math.Round(value*pow) / pow
	data, _ := json.Marshal(scaled)
	text := string(data)
	if !strings.Contains(text, ".") && places > 0 {
		text += strings.Repeat("0", places)
	}
	return text
}

// parseWeatherForecast 把接口的回应变成 WeatherSnapshot 的时刻、今天、明天。
func parseWeatherForecast(body []byte, city, cityKey string, now time.Time) (WeatherSnapshot, error) {
	var response weatherForecastResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return WeatherSnapshot{}, errWeatherBadResponse
	}
	if response.Current.Temperature == nil && len(response.Daily.Time) == 0 {
		return WeatherSnapshot{}, errWeatherBadResponse
	}
	snapshot := WeatherSnapshot{City: city, CityKey: cityKey, UpdatedAt: now.Format("15:04"), UpdatedSec: now.Unix(), Timezone: response.Timezone}
	location := now.Location()
	if response.Timezone != "" {
		if zone, err := time.LoadLocation(response.Timezone); err == nil {
			location = zone
		}
	}
	snapshot.UpdatedAt = now.In(location).Format("15:04")
	if response.Current.Temperature != nil {
		snapshot.Current.Temperature = *response.Current.Temperature
	}
	if response.Current.Apparent != nil {
		snapshot.Current.Apparent = *response.Current.Apparent
	}
	if response.Current.Humidity != nil {
		snapshot.Current.Humidity = int(math.Round(*response.Current.Humidity))
	}
	if response.Current.Code != nil {
		snapshot.Current.Code = *response.Current.Code
	}
	if response.Current.Wind != nil {
		snapshot.Current.WindSpeed = *response.Current.Wind
	}
	if response.Current.IsDay != nil {
		snapshot.Current.Day = *response.Current.IsDay == 1
	}
	days := make([]weatherDay, 0, len(response.Daily.Time))
	for i, date := range response.Daily.Time {
		day := weatherDay{Date: date}
		if parsed, err := time.ParseInLocation("2006-01-02", date, location); err == nil {
			day.Weekday = weekdayShort[parsed.Weekday()]
		}
		if i < len(response.Daily.Code) {
			day.Code = response.Daily.Code[i]
		}
		if i < len(response.Daily.High) {
			day.High = response.Daily.High[i]
		}
		if i < len(response.Daily.Low) {
			day.Low = response.Daily.Low[i]
		}
		if i < len(response.Daily.Rain) && response.Daily.Rain[i] != nil {
			day.Rain = int(math.Round(*response.Daily.Rain[i]))
		}
		days = append(days, day)
	}
	if len(days) > 0 {
		snapshot.Today = days[0]
	}
	if len(days) > 1 {
		snapshot.Tomorrow = days[1]
	}
	return snapshot, nil
}

var errWeatherBadResponse = weatherError("天气接口返回的内容看不懂")

type weatherError string

func (e weatherError) Error() string { return string(e) }

// weatherCityKey 拼出天气设置里存的城市标识：默认城市是名字（Beijing），其他是「纬度,经度,名字」。
func weatherCityKey(name string, lat, lon float64) string {
	return formatCoord(lat) + "," + formatCoord(lon) + "," + strings.TrimSpace(name)
}

// parseWeatherCityKey 读回城市标识：坐标、名字。
func parseWeatherCityKey(key string) (lat, lon float64, name string, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(key), ",", 3)
	if len(parts) != 3 {
		return 0, 0, "", false
	}
	lat, errLat := parseFloatStrict(parts[0])
	lon, errLon := parseFloatStrict(parts[1])
	name = strings.TrimSpace(parts[2])
	if errLat != nil || errLon != nil || name == "" || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, 0, "", false
	}
	return lat, lon, name, true
}

var floatPattern = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func parseFloatStrict(text string) (float64, error) {
	text = strings.TrimSpace(text)
	if !floatPattern.MatchString(text) {
		return 0, errWeatherBadResponse
	}
	var value float64
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return 0, err
	}
	return value, nil
}

// ---------- 在桌面上找空位 ----------

// FenceWidget 是画在桌面上的一个小组件（像素，和 FenceBox 同一套坐标）。
type FenceWidget struct {
	scalePercent  int
	header, line  int
	date          string
	fixedZone     bool
	offsetMinutes int
	Style         string `json:"style"`
	Template      string `json:"template"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Locked        bool   `json:"locked"`
	X             int    `json:"x"`
	Y             int    `json:"y"`
	W             int    `json:"w"`
	H             int    `json:"h"`
	Col           int    `json:"col"` // 它占的是哪几列（从桌面网格原点算）
	Row           int    `json:"row"`
	Cols          int    `json:"cols"`
	Rows          int    `json:"rows"`
}

// widgetSizeCells 是小组件在 100% 缩放时占几列、几行图标格子。
func widgetCellSize(kind string) (cols, rows int) {
	if kind == monitorKey {
		return 4, 2
	}
	if strings.Contains(kind, ":") {
		return 4, 3
	}
	switch kind {
	case "clock", "bluetooth":
		return 4, 2
	case "calendar", "recent", "pinned", "documents", "images", "media", "archives", "folders":
		return 4, 3
	default:
		return 3, 3
	}
}

var widgetTitles = map[string]string{"clock": "时钟", "calendar": "万年历", "weather": "天气", "bluetooth": "蓝牙电量"}

// placeWidgets 在桌面空着的格子里给小组件找位置：放在指定的角（左下 / 右下），同一行并排，摆不下就往上另起一行。
// 图标占着的格子（icons 现在的位置）和格子框（boxes）都避开：不挪任何图标。
// 返回的位置是图标网格里的列号和行号（左下角的起点）。
func placeWidgets(kinds []string, corner string, grid FenceGrid, icons []DesktopIcon, boxes []FenceBox) []FenceWidget {
	return DesktopPanelSettings{}.placeWidgets(kinds, corner, grid, icons, boxes)
}

func (panels DesktopPanelSettings) placeWidgets(kinds []string, corner string, grid FenceGrid, icons []DesktopIcon, boxes []FenceBox) []FenceWidget {
	if len(kinds) == 0 || grid.SpacingX <= 0 || grid.SpacingY <= 0 || grid.Width <= 0 {
		return nil
	}
	pad := int(math.Round(widgetPad / 2 * fenceScale(grid)))
	cols := gridCols(grid)
	rows := gridRows(grid)
	if cols < 2 || rows < 2 {
		return nil
	}
	// 图标有没有占着 (col,row) 这个格子：按图标的左上角落点算。
	occupied := make([][]bool, rows)
	for r := range occupied {
		occupied[r] = make([]bool, cols)
	}
	for _, icon := range icons {
		c, r := floorDiv(icon.X-grid.OriginX, grid.SpacingX), floorDiv(icon.Y-grid.OriginY, grid.SpacingY)
		if c >= 0 && c < cols && r >= 0 && r < rows {
			occupied[r][c] = true
		}
	}
	// 格子框盖住的也算占着：小组件不能盖到格子上。
	for _, box := range boxes {
		if box.W <= 0 || box.H <= 0 {
			continue
		}
		c0, r0 := floorDiv(box.X-grid.OriginX, grid.SpacingX), floorDiv(box.Y-grid.OriginY, grid.SpacingY)
		c1, r1 := floorDiv(box.X+box.W-1-grid.OriginX, grid.SpacingX), floorDiv(box.Y+box.H-1-grid.OriginY, grid.SpacingY)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				if c >= 0 && c < cols && r >= 0 && r < rows {
					occupied[r][c] = true
				}
			}
		}
	}
	// 从下往上逐行找：每一行从左 / 右端开始按顺序并排摆，摆不下的轮到上一行。
	type placement struct{ col, row, cols, rows int }
	result := map[int]placement{}
	placed := 0
	for bottom := rows - 1; bottom >= 0 && placed < len(kinds); bottom-- {
		i := placed
		// cursor 是这一行里最后摆下的位置：左下从 0 起往右走，右下从 cols 起往左走。
		cursor := 0
		if corner == "bottom-right" {
			cursor = cols
		}
		for i < len(kinds) {
			wc, wr, _, _ := panels.tileSize(kinds[i], grid, pad)
			if wr > rows || wc > cols {
				break
			}
			found := -1
			if corner == "bottom-right" {
				for c := cursor - wc; c >= 0; c-- {
					if widgetBlockFree(occupied, c, wc, bottom, wr) {
						found = c
						break
					}
				}
			} else {
				for c := cursor; c+wc <= cols; c++ {
					if widgetBlockFree(occupied, c, wc, bottom, wr) {
						found = c
						break
					}
				}
			}
			if found < 0 {
				break
			}
			result[i] = placement{col: found, row: bottom - wr + 1, cols: wc, rows: wr}
			// 换行时搜索只上移一格，前一排组件占用的整块区域都要避开。
			for r := bottom - wr + 1; r <= bottom; r++ {
				for c := found; c < found+wc; c++ {
					occupied[r][c] = true
				}
			}
			if corner == "bottom-right" {
				cursor = found
			} else {
				cursor = found + wc
			}
			i++
		}
		placed = i
	}
	widgets := make([]FenceWidget, 0, placed)
	for i := 0; i < placed; i++ {
		p := result[i]
		kind := kinds[i]
		// 像素位置：左上角落在 (col,row) 这个格子，往外留一点边，免得贴着别人。
		x := grid.OriginX + p.col*grid.SpacingX + pad
		y := grid.OriginY + p.row*grid.SpacingY + pad
		_, _, w, h := panels.tileSize(kind, grid, pad)
		y += p.rows*grid.SpacingY - 2*pad - h
		if corner == "bottom-right" {
			x += p.cols*grid.SpacingX - 2*pad - w
		}
		if w < widgetMinSize || h < widgetMinSize {
			continue
		}
		widgets = append(widgets, FenceWidget{Kind: kind, Title: tileTitle(kind), X: x, Y: y, W: w, H: h, Col: p.col, Row: p.row, Cols: p.cols, Rows: p.rows})
	}
	return widgets
}

func widgetBlockFree(occupied [][]bool, col, wc, rowBottom, wr int) bool {
	rows := len(occupied)
	for r := rowBottom - wr + 1; r <= rowBottom; r++ {
		if r < 0 || r >= rows {
			return false
		}
		for c := col; c < col+wc; c++ {
			if c < 0 || c >= len(occupied[r]) || occupied[r][c] {
				return false
			}
		}
	}
	return true
}

func gridCols(grid FenceGrid) int {
	if grid.SpacingX <= 0 || grid.Width <= grid.OriginX {
		return 0
	}
	return (grid.Width - grid.OriginX) / grid.SpacingX
}

func gridRows(grid FenceGrid) int {
	if grid.SpacingY <= 0 || grid.Height <= grid.OriginY {
		return 0
	}
	return (grid.Height - grid.OriginY) / grid.SpacingY
}

// widgetHeight 是小组件画出来的高度（按现在的字体缩放）：给界面画缩略图时知道大致形状。
func widgetPixelSize(kind string, grid FenceGrid) (int, int) {
	cols, rows := widgetCellSize(kind)
	scale := fenceScale(grid)
	pad := int(math.Round(widgetPad / 2 * scale))
	return cols*grid.SpacingX - 2*pad, rows*grid.SpacingY - 2*pad
}

// widgetWeatherAge 判断天气数据要不要重新取：超过 maxAge（分钟）就旧了。
func weatherStale(snapshot WeatherSnapshot, now time.Time, maxAge time.Duration) bool {
	if snapshot.UpdatedSec == 0 {
		return true
	}
	return now.Sub(time.Unix(snapshot.UpdatedSec, 0)) > maxAge
}
