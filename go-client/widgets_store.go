package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 桌面小组件的后端：取天气（Open-Meteo，不需要密钥）、把拿到的数据缓存到 data/widgets-weather.json，
// 并通过桌面格子服务把小组件画进图层。时钟和万年历只用系统时间，不需要网络。

var (
	// widgetsHTTPClient 取天气用的客户端；测试换成指到假服务器的。
	widgetsHTTPClient = &http.Client{Timeout: 8 * time.Second}
	// widgetsForecastEndpoint 和 weatherCityURL 是接口地址；测试换成假的。
	widgetsForecastEndpoint = "https://api.open-meteo.com/v1/forecast"
	widgetsGeocodingURL     = weatherCityURL
)

// weatherCacheDir 是天气缓存文件的目录；测试换成临时目录。
var weatherCacheDir = func() string { return dataDir() }

// widgetWeatherTTL 是天气多久算旧（分钟）：15 分钟就重新取。
const widgetWeatherTTL = 15 * time.Minute

func weatherCachePath() string {
	return filepath.Join(weatherCacheDir(), widgetWeatherCacheFile)
}

// readWeatherCache 读回上次存下来的天气；没有、坏了、或者不是这个城市、或者过期了都返回 false。
func readWeatherCache(cityKey string) (WeatherSnapshot, bool) {
	data, err := os.ReadFile(weatherCachePath())
	if err != nil {
		return WeatherSnapshot{}, false
	}
	var snapshot WeatherSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return WeatherSnapshot{}, false
	}
	if snapshot.CityKey != cityKey {
		return WeatherSnapshot{}, false
	}
	return snapshot, true
}

func writeWeatherCache(snapshot WeatherSnapshot) {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return
	}
	dir := weatherCacheDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, widgetWeatherCacheFile), data, 0644)
}

// weatherSnapshot 是现在的天气数据（内存里的那一份）：缓存里读出来的 + 什么时候取过。
type weatherStore struct {
	mu       sync.Mutex
	snapshot *WeatherSnapshot
	lastTry  time.Time
	lastErr  error
}

// current 取当前这份快照：本地没有就从缓存文件读；都没有返回 nil。
func (w *weatherStore) current(settings DesktopWidgetSettings) *WeatherSnapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snapshot != nil && w.snapshot.CityKey == settings.WeatherAt {
		copy := *w.snapshot
		return &copy
	}
	if snapshot, ok := readWeatherCache(settings.WeatherAt); ok {
		w.snapshot = &snapshot
		copy := snapshot
		return &copy
	}
	return nil
}

// shouldRefresh 报告现在要不要联网取天气：这个城市没有数据，或者数据旧了。
// 限流（哪一次后台触发该跳过）在调用方的定时器里：按钮、换城市要立刻取，定时器到点再试。
func (w *weatherStore) shouldRefresh(settings DesktopWidgetSettings, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snapshot == nil || w.snapshot.CityKey != settings.WeatherAt {
		if cached, ok := readWeatherCache(settings.WeatherAt); ok {
			w.snapshot = &cached
		} else {
			return true
		}
	}
	return weatherStale(*w.snapshot, now, widgetWeatherTTL)
}

// apply 把取回来的新数据存进内存和缓存文件。
func (w *weatherStore) apply(snapshot WeatherSnapshot) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.snapshot = &snapshot
	w.lastErr = nil
	go writeWeatherCache(snapshot)
}

// fail 记下取天气失败；之前有旧数据时把它标成「旧」。旧数据的 UpdatedSec 不动：定时器到点了还会再试。
func (w *weatherStore) fail(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.lastErr = err
	w.lastTry = time.Now()
	if w.snapshot != nil {
		w.snapshot.Stale = true
	}
}

// markStale 把手里这份数据标成「旧」（因为后台去取了一次没取到）：还没到刷新时间但先让界面知道。
func (w *weatherStore) markStale() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.snapshot != nil {
		w.snapshot.Stale = true
	}
}

// weatherStore 是进程里唯一的一份天气数据。
var weatherCache = &weatherStore{}

// pickClient 取天气用的 HTTP 客户端：测试里可以整个换掉。
var weatherPickClient = func() *http.Client { return widgetsHTTPClient }

// weatherCity 是一个能选的城市：名字、省份、国家、坐标，和存进设置里的城市标识。
type weatherCity struct {
	Name    string  `json:"name"`
	Admin   string  `json:"admin,omitempty"`
	Country string  `json:"country,omitempty"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Key     string  `json:"key"`
}

// searchWeatherCities 按名字查城市（界面上的城市搜索）：返回前几个候选，每个带着坐标。
// 名字是默认城市「Beijing」时保持原来的标识，其余是「纬度,经度,名字」。
func searchWeatherCities(name string, count int) ([]weatherCity, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("先写城市名字")
	}
	if count <= 0 || count > 8 {
		count = 6
	}
	client := weatherPickClient()
	query := url.Values{}
	query.Set("name", name)
	query.Set("count", fmt.Sprintf("%d", count))
	query.Set("language", "zh")
	request, err := http.NewRequest(http.MethodGet, widgetsGeocodingURL+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "GGDesk/"+appVersion)
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("连不上天气服务：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("天气服务返回了 %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin     string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, errWeatherBadResponse
	}
	cities := make([]weatherCity, 0, len(parsed.Results))
	for _, item := range parsed.Results {
		if strings.TrimSpace(item.Name) == "" {
			continue
		}
		key := weatherCityKey(item.Name, item.Latitude, item.Longitude)
		if strings.EqualFold(strings.TrimSpace(name), defaultWidgetCity) && strings.EqualFold(item.Name, defaultWidgetLabel(defaultWidgetCity)) {
			key = defaultWidgetCity
		}
		cities = append(cities, weatherCity{Name: item.Name, Admin: item.Admin, Country: item.Country, Lat: item.Latitude, Lon: item.Longitude, Key: key})
	}
	return cities, nil
}

// fetchWeatherFor 按设置里的城市标识取天气。默认城市（Beijing）先按名字查坐标，其他城市标识里已经带着坐标。
func fetchWeatherFor(settings DesktopWidgetSettings, now time.Time) (WeatherSnapshot, error) {
	client := weatherPickClient()
	at := strings.TrimSpace(settings.WeatherAt)
	label := strings.TrimSpace(settings.Label)
	var lat, lon float64
	switch {
	case at == "" || strings.EqualFold(at, defaultWidgetCity):
		name := defaultWidgetCity
		if label != "" && label != defaultWidgetLabel(at) {
			name = label
		}
		geo, err := geocodeCity(client, name)
		if err != nil {
			return WeatherSnapshot{}, err
		}
		lat, lon, label = geo.Latitude, geo.Longitude, geo.Name
	default:
		la, lo, name, ok := parseWeatherCityKey(at)
		if !ok {
			return WeatherSnapshot{}, errors.New("天气城市的设置看不懂，请重新挑一个城市")
		}
		lat, lon = la, lo
		if label == "" {
			label = name
		}
	}
	return fetchWeatherAt(client, lat, lon, label, at, now)
}

type geoCity struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type geoResponse struct {
	Results []geoCity `json:"results"`
}

// geocodeCity 按名字查城市的坐标（Open-Meteo 的 geocoding 接口）。
func geocodeCity(client *http.Client, name string) (geoCity, error) {
	query := url.Values{}
	query.Set("name", name)
	query.Set("count", "1")
	query.Set("language", "zh")
	request, err := http.NewRequest(http.MethodGet, widgetsGeocodingURL+"?"+query.Encode(), nil)
	if err != nil {
		return geoCity{}, err
	}
	request.Header.Set("User-Agent", "GGDesk/"+appVersion)
	response, err := client.Do(request)
	if err != nil {
		return geoCity{}, fmt.Errorf("连不上天气服务：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return geoCity{}, fmt.Errorf("天气服务返回了 %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return geoCity{}, err
	}
	var parsed geoResponse
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Results) == 0 {
		return geoCity{}, fmt.Errorf("找不到叫「%s」的城市", name)
	}
	city := parsed.Results[0]
	if city.Name == "" {
		city.Name = name
	}
	return city, nil
}

// fetchWeatherAt 按坐标取此刻和两天的天气。
func fetchWeatherAt(client *http.Client, lat, lon float64, label, cityKey string, now time.Time) (WeatherSnapshot, error) {
	values := url.Values{}
	values.Set("latitude", formatCoord(lat))
	values.Set("longitude", formatCoord(lon))
	values.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m,is_day")
	values.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max")
	values.Set("timezone", "auto")
	values.Set("forecast_days", "2")
	full := widgetsForecastEndpoint + "?" + values.Encode()
	request, err := http.NewRequest(http.MethodGet, full, nil)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	request.Header.Set("User-Agent", "GGDesk/"+appVersion)
	response, err := client.Do(request)
	if err != nil {
		return WeatherSnapshot{}, fmt.Errorf("连不上天气服务：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return WeatherSnapshot{}, fmt.Errorf("天气服务返回了 %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return WeatherSnapshot{}, err
	}
	snapshot, err := parseWeatherForecast(body, label, cityKey, now)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	return snapshot, nil
}

// setWidgets 存下小组件设置（不依赖桌面的那一部分：写配置 + 换掉内存里的那份）。Windows 上桌面格子服务另有自己的实现。
func (s *desktopFenceService) saveWidgetsSetting(settings DesktopWidgetSettings, save func(string, string)) DesktopWidgetSettings {
	settings = settings.normalize()
	if save != nil {
		save(settingWidgets, encodeWidgetSettings(settings))
		save(settingWidgetsPos, settings.Position)
	}
	s.mu.Lock()
	s.widgets = settings
	s.mu.Unlock()
	return settings
}

// widgetWeather 取天气快照给界面（没开天气、还没取到就 nil）。
func (s *desktopFenceService) widgetWeather(settings DesktopWidgetSettings) *WeatherSnapshot {
	if !settings.Weather {
		return nil
	}
	return weatherCache.current(settings)
}

// refreshWeatherCommon 是「立刻联网取一次天气」的通用部分：取、存、失败时把旧数据标旧。
func (s *desktopFenceService) refreshWeatherCommon(settings DesktopWidgetSettings, now time.Time) (*WeatherSnapshot, error) {
	snapshot, err := fetchWeatherFor(settings, now)
	if err != nil {
		weatherCache.fail(err)
		old := weatherCache.current(settings)
		if old != nil {
			old.Error = err.Error()
		}
		return old, err
	}
	snapshot.Stale = false
	weatherCache.apply(snapshot)
	if s.onWeather != nil {
		s.onWeather(snapshot)
	}
	return &snapshot, nil
}

// widgetsState 按桌面现状算出小组件摆在哪、带上天气：给界面画缩略图用。
func (s *desktopFenceService) widgetsState(grid FenceGrid, icons []DesktopIcon, boxes []FenceBox) DesktopWidgetsState {
	settings := s.widgetsSettings()
	state := DesktopWidgetsState{Settings: settings}
	if grid.SpacingX > 0 && grid.Width > 0 {
		state.Widgets = placeWidgets(settings.enabledKinds(), settings.Position, grid, icons, boxes)
	}
	if settings.Weather {
		state.Weather = weatherCache.current(settings)
		state.WeatherDue = state.Weather == nil || weatherStale(*state.Weather, s.now(), widgetWeatherTTL)
	}
	return state
}

// DesktopWidgetsState 是桌面页要画的小组件：设置 + 现在摆在哪几格 + 天气数据。
type DesktopWidgetsState struct {
	Settings   DesktopWidgetSettings `json:"settings"`
	Widgets    []FenceWidget         `json:"widgets"`
	Weather    *WeatherSnapshot      `json:"weather"`
	WeatherDue bool                  `json:"weatherDue"` // 天气还没取到或者旧了
}
