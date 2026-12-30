// v1.9.0 桌面小组件：界面这一边（时钟 / 万年历 / 天气的预览和设置）。
// 画在桌面上由后端的桌面图层负责；这里只管桌面页上那块「桌面小组件」面板：
// 三张和桌面上一样的小预览、开关、摆在哪一边、天气城市。
// 这个文件不直接碰 #app 里别的东西：要用的函数（esc、render、loadFenceState…）由 main.js 通过 bindWidgets 交进来。

const WIDGET_KINDS = [["clock", "时钟"], ["calendar", "万年历"], ["weather", "天气"]];
const WIDGET_POSITIONS = [["bottom-left", "左下角"], ["bottom-right", "右下角"]];
const WIDGET_WEEK_FULL = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

let widgetHost = null;

// bindWidgets 把 main.js 里的依赖交进来一次。
export function bindWidgets(host) {
  widgetHost = host;
}

function widgetSettingsOf(fence) {
  return fence?.widgetSettings || { clock: false, calendar: false, weather: false, position: "bottom-left", weatherAt: "Beijing", label: "北京" };
}

// widgetWeatherText 是 WMO 天气代码的中文说法，和后端 weatherText 一致。
function widgetWeatherText(code) {
  const table = { 0: "晴", 1: "少云", 2: "多云", 3: "阴", 45: "雾", 48: "雾", 51: "毛毛雨", 53: "毛毛雨", 55: "毛毛雨", 56: "冻毛毛雨", 57: "冻毛毛雨", 61: "小雨", 63: "中雨", 65: "大雨", 66: "冻雨", 67: "冻雨", 71: "雪", 73: "雪", 75: "雪", 77: "米雪", 80: "阵雨", 81: "阵雨", 82: "阵雨", 85: "阵雪", 86: "阵雪", 95: "雷阵雨", 96: "雷阵雨带冰雹", 99: "雷阵雨带冰雹" };
  return table[Number(code)] || "天气";
}

function widgetTemp(value) {
  return `${Math.round(Number(value) || 0)}°`;
}

function widgetClockText(now) {
  return `${String(now.getHours()).padStart(2, "0")}:${String(now.getMinutes()).padStart(2, "0")}`;
}

// widgetWeatherLine 是天气预览里的「今天 / 明天」那一行。
function widgetWeatherLine(label, day) {
  if (!day || !day.weekday) return "";
  return `${label} ${day.weekday} ${widgetWeatherText(day.code)} ${widgetTemp(day.high)}/${widgetTemp(day.low)}°${Number(day.rain) > 0 ? ` ${Number(day.rain)}%` : ""}`;
}

// widgetPreviewBody 是一张预览的内容：小预览按桌面上真正画出来的样子画（同样的排版），字号用容器单位
// （cqi：一行里最长的那张预览 = 100），这样小窗口里也能等比例缩。
function widgetPreviewBody(kind, settings, weather) {
  const { esc } = widgetHost;
  const now = new Date();
  if (kind === "clock") {
    const date = `${WIDGET_WEEK_FULL[now.getDay()]} ${now.getMonth() + 1}月${now.getDate()}日`;
    return `<span class="wgt-clock-time">${widgetClockText(now)}</span><span class="wgt-clock-date">${esc(date)}</span>`;
  }
  if (kind === "calendar") {
    // 万年历：本月，周一开头，今天用强调色的圆点标出来。
    const first = new Date(now.getFullYear(), now.getMonth(), 1);
    const daysInMonth = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
    const startCol = (first.getDay() + 6) % 7;
    const title = `${now.getFullYear()} 年 ${now.getMonth() + 1} 月`;
    const dayCells = [];
    for (let i = 0; i < 42; i += 1) {
      const day = i - startCol + 1;
      if (day < 1 || day > daysInMonth) dayCells.push(`<span class="wgt-cal-day is-blank"></span>`);
      else if (day === now.getDate()) dayCells.push(`<span class="wgt-cal-day is-today">${day}</span>`);
      else dayCells.push(`<span class="wgt-cal-day">${day}</span>`);
    }
    const week = ["一", "二", "三", "四", "五", "六", "日"].map((d) => `<span class="wgt-cal-week">${d}</span>`).join("");
    return `<span class="wgt-cal-title">${esc(title)}</span><span class="wgt-cal-grid">${week}${dayCells.join("")}</span>`;
  }
  if (!weather) {
    return `<span class="wgt-wx-head"><span>天气</span></span><span class="wgt-wx-empty">还没有取到天气</span>`;
  }
  const city = weather.city || settings.label || "天气";
  const current = weather.current || {};
  const footer = `体感 ${widgetTemp(current.apparent)}  湿度 ${Math.round(Number(current.humidity) || 0)}%  风 ${Math.round(Number(current.windSpeed) || 0)} km/h`;
  const today = widgetWeatherLine("今天", weather.today);
  const tomorrow = widgetWeatherLine("明天", weather.tomorrow);
  return `
    <span class="wgt-wx-head"><span>${esc(city)} · ${esc(widgetWeatherText(current.code))}</span>${weather.stale ? `<small class="wgt-wx-stale">旧数据</small>` : ""}</span>
    <span class="wgt-wx-mid"><span class="wgt-wx-temp">${widgetTemp(current.temperature)}</span><span class="wgt-wx-days">${today ? `<span>${esc(today)}</span>` : ""}${tomorrow ? `<span class="is-muted">${esc(tomorrow)}</span>` : ""}</span></span>
    <span class="wgt-wx-foot">${esc(footer)}</span>`;
}

// widgetPreviewMarkup 画三张小预览（时钟 / 万年历 / 天气），和桌面上真正画出来的是一个样子：同样的排版、同样的颜色（跟着系统深浅色）。
// absent 里的种类用一个占位框代替（桌面那个角已经摆不下了）。
export function widgetPreviewMarkup(fence, absent) {
  const { esc } = widgetHost;
  const settings = widgetSettingsOf(fence);
  const weather = settings.weather ? fence?.widgetWeather : null;
  return WIDGET_KINDS.map(([kind, title]) => {
    const cells = kind === "clock" ? "is-clock" : kind === "calendar" ? "is-calendar" : "is-weather";
    const off = !settings[kind];
    const missing = !off && absent?.has(kind);
    const body = missing
      ? `<span class="wgt-absent">摆不下：图标或格子把这个角占住了</span>`
      : widgetPreviewBody(kind, settings, weather);
    return `
      <div class="wgt-cell ${cells}${off ? " is-off" : ""}${missing ? " is-absent" : ""}" data-widget-cell="${kind}">
        <div class="wgt-panel">${body}</div>
        <div class="wgt-caption"><span>${esc(title)}</span><span class="wgt-state">${off ? "未开启" : missing ? "摆不下" : "桌面上显示"}</span></div>
      </div>`;
  }).join("");
}

// widgetsMapMarkup 是缩略图里所有小组件图块（桌面缩略图 desktopMapMarkup 里用）。
export function widgetsMapMarkup(widgets, screen) {
  return (widgets || []).map((widget) => widgetsMapBlock(widget, screen)).join("");
}

function widgetsMapBlock(widget, screen) {
  const { esc } = widgetHost;
  const width = Number(screen?.width) > 0 ? Number(screen.width) : 1920;
  const height = Number(screen?.height) > 0 ? Number(screen.height) : 1080;
  const pct = (value, base) => Math.round((Number(value) / base) * 10000) / 100;
  const kind = ["clock", "calendar", "weather"].includes(widget.kind) ? widget.kind : "clock";
  const icon = kind === "clock" ? "clock" : kind === "calendar" ? "calendar-days" : "cloud-sun";
  const narrow = Number(widget.w) < 220;
  return `<div class="desktop-map-widget kind-${kind}${narrow ? " is-narrow" : ""}" style="--x:${pct(widget.x, width)}%;--y:${pct(widget.y, height)}%;--w:${pct(widget.w, width)}%;--h:${pct(widget.h, height)}%" title="${esc(`${widget.title || kind}：桌面空着的地方`)}"><i data-lucide="${icon}"></i>${narrow ? "" : `<span>${esc(widget.title || "")}</span>`}</div>`;
}

// widgetsPanel 是桌面页最下面的「桌面小组件」一块：三张预览、开关、位置、天气城市。
export function widgetsPanel(fence, ready) {
  const { state, esc } = widgetHost;
  const settings = widgetSettingsOf(fence);
  const widgets = Array.isArray(fence?.widgets) ? fence.widgets : [];
  const enabledKinds = WIDGET_KINDS.filter(([kind]) => settings[kind]);
  // 开着、桌面上量得出图标的位置、却没摆上：那个角被图标或格子占住了。
  const canPlace = Boolean(fence?.supported) && !fence.error && (fence?.iconCount > 0 || widgets.length > 0);
  const absent = new Set();
  if (canPlace) {
    const placedKinds = new Set(widgets.map((w) => w.kind));
    for (const [kind] of enabledKinds) if (!placedKinds.has(kind)) absent.add(kind);
  }
  const weather = settings.weather ? fence?.widgetWeather : null;
  let weatherStatus;
  if (!settings.weather) weatherStatus = "天气还没开：打开后每隔 15 分钟联网取一次（Open-Meteo，不用密钥）。";
  else if (state.weatherBusy) weatherStatus = "正在取天气…";
  else if (state.weatherError) weatherStatus = state.weatherError;
  else if (weather && weather.stale) weatherStatus = `取不到新数据${weather.error ? `（${weather.error}）` : ""}，先显示 ${weather.updatedAt || "上次"} 的旧数据。`;
  else if (weather) weatherStatus = `${weather.city} · ${weather.updatedAt} 更新 · 数据旧了会自动重取`;
  else weatherStatus = "还没有取到天气，点「刷新天气」试试。";
  const busy = Boolean(fence?.widgetsBusy);
  const anyOn = enabledKinds.length > 0;
  const city = settings.label || "北京";
  const cities = state.widgetCityResults || [];
  const systemDark = state.systemTheme === "dark";
  const dim = !fence?.supported || fence.error || busy;
  return `
    <section class="panel widgets-panel" id="widgetsPanel">
      <div class="panel-heading">
        <span class="panel-icon"><i data-lucide="cloud-sun"></i></span>
        <div><h2>桌面小组件</h2><p>时钟、万年历、天气摆在桌面空着的地方（壁纸上、图标底下），不挪任何图标；和格子画在同一层。预览按系统${systemDark ? "深色" : "浅色"}画，和桌面上看到的一样。</p></div>
        <span class="widgets-summary" id="widgetsSummary">${anyOn ? `开着 ${enabledKinds.length} 个 · ${WIDGET_POSITIONS.find(([id]) => id === settings.position)?.[1] || "左下角"}` : "都关着"}</span>
      </div>
      <div class="wgt-previews${systemDark ? " is-dark" : ""}" id="widgetPreviews">
        ${widgetPreviewMarkup(fence, absent)}
      </div>
      <div class="widgets-controls">
        <div class="widgets-toggles">
          ${WIDGET_KINDS.map(([kind, title]) => `
            <label class="checkline rule-toggle setting-toggle" title="在桌面上显示${title}">
              <input type="checkbox" id="settingWidget_${kind}" data-widget-toggle="${kind}" ${settings[kind] ? "checked" : ""} ${dim ? "disabled" : ""}>
              <span>${title}</span>
            </label>`).join("")}
        </div>
        <label class="widgets-field" title="小组件摆在桌面的哪一边：那个角空着就摆在那儿，被图标或格子占住了就往上、往另一边找空位">
          <span>摆在哪</span>
          <select id="settingWidgetPosition" ${dim ? "disabled" : ""}>
            ${WIDGET_POSITIONS.map(([id, name]) => `<option value="${id}" ${id === settings.position ? "selected" : ""}>${name}</option>`).join("")}
          </select>
        </label>
        <div class="widgets-weather-row">
          <span class="widgets-field-label">天气城市</span>
          <span class="widgets-city" id="widgetCityLabel"><i data-lucide="map-pin"></i><b>${esc(city)}</b></span>
          <input id="widgetCityInput" type="search" placeholder="搜城市，比如 上海、Tokyo" autocomplete="off" spellcheck="false" value="${esc(state.widgetCityQuery || "")}" ${dim ? "disabled" : ""}>
          <button type="button" class="ghost compact" id="widgetCitySearch" ${dim || state.widgetCityBusy ? "disabled" : ""}><i data-lucide="search"></i><span>${state.widgetCityBusy ? "查找中…" : "找城市"}</span></button>
          <button type="button" class="ghost compact" id="widgetWeatherRefresh" ${dim || state.weatherBusy ? "disabled" : ""}><i data-lucide="refresh-cw"></i><span>${state.weatherBusy ? "取天气中…" : "刷新天气"}</span></button>
        </div>
        ${state.widgetCityError || cities.length ? `<div class="widgets-city-results" id="widgetCityResults">
          ${state.widgetCityError ? `<span class="widgets-city-note is-error">${esc(state.widgetCityError)}</span>` : `<span class="widgets-city-note">选一个：</span>${cities.map((item) => `<button type="button" class="widgets-city-option" data-city-key="${esc(item.key)}" data-city-label="${esc(item.name)}" title="把天气城市换成 ${esc(item.name)}"><b>${esc(item.name)}</b>${item.admin || item.country ? `<small>${esc([item.admin, item.country].filter(Boolean).join(" · "))}</small>` : ""}</button>`).join("")}`}
        </div>` : ""}
        <p class="field-hint widgets-weather-status${state.weatherError ? " is-error" : ""}" id="widgetWeatherStatus">${esc(weatherStatus)}</p>
      </div>
    </section>`;
}

export async function loadSystemTheme() {
  const { state } = widgetHost;
  try {
    const theme = await widgetHost.GetSystemTheme();
    state.systemTheme = theme === "dark" ? "dark" : "light";
  } catch (_) {
    state.systemTheme = state.theme === "dark" ? "dark" : "light";
  }
}

export function syncSystemTheme() {
  return loadSystemTheme().then(() => {
    const { state, render, DESKTOP_VIEW } = widgetHost;
    // 只在颜色和预览现在画的不一样时才重画（可能还是首屏，面板还没画出来）。
    const panel = document.querySelector("#widgetsPanel .wgt-previews");
    const drawnDark = Boolean(panel?.classList.contains("is-dark"));
    if (state.view === DESKTOP_VIEW && panel && drawnDark !== (state.systemTheme === "dark")) render();
  }).catch(() => {});
}

// saveWidgetSettings 把一组设置交给后端（写配置、马上把桌面重画一遍），再把现状读回来重画这一页。
export async function saveWidgetSettings(partial, { quiet = false, waitWeather = false } = {}) {
  const { state, render, showToast, readableError, loadFenceState, DESKTOP_VIEW, SaveDesktopWidgetSettings } = widgetHost;
  const current = widgetSettingsOf(state.fence);
  const next = { ...current, ...partial };
  if (state.fence) state.fence.widgetsBusy = true;
  try {
    await SaveDesktopWidgetSettings({
      clock: Boolean(next.clock),
      calendar: Boolean(next.calendar),
      weather: Boolean(next.weather),
      position: next.position === "bottom-right" ? "bottom-right" : "bottom-left",
      weatherAt: next.weatherAt || "Beijing",
      label: next.label || "",
    });
    await loadFenceState();
    if (!quiet) {
      const saved = widgetSettingsOf(state.fence);
      const kinds = WIDGET_KINDS.filter(([kind]) => saved[kind]).map(([, title]) => title);
      showToast(kinds.length ? `桌面小组件：${kinds.join("、")} · ${saved.position === "bottom-right" ? "右下角" : "左下角"}` : "桌面小组件已全部关闭");
    }
    if (waitWeather && next.weather) refreshWidgetWeatherAction();
  } catch (error) {
    await loadFenceState();
    showToast(readableError(error), "error");
  } finally {
    if (state.fence) state.fence.widgetsBusy = false;
    if (state.view === DESKTOP_VIEW) render();
  }
}

// refreshWidgetWeatherAction 是「刷新天气」：立刻联网取一次，失败的话把原因说出来。
export async function refreshWidgetWeatherAction() {
  const { state, render, showToast, readableError, loadFenceState, DESKTOP_VIEW, RefreshWidgetWeather } = widgetHost;
  if (state.weatherBusy) return;
  state.weatherBusy = true;
  state.weatherError = "";
  await loadSystemTheme();
  if (state.view === DESKTOP_VIEW) render();
  try {
    const snapshot = await RefreshWidgetWeather();
    if (snapshot) showToast(`${snapshot.city || "天气"}：${widgetWeatherText(snapshot.current?.code)} ${widgetTemp(snapshot.current?.temperature)}（${snapshot.updatedAt || "刚刚"} 更新）`);
    else showToast("已经取到天气");
  } catch (error) {
    state.weatherError = readableError(error);
    showToast(state.weatherError, "error");
  } finally {
    state.weatherBusy = false;
    await loadFenceState();
    if (state.view === DESKTOP_VIEW) render();
  }
}

// searchWidgetCityAction 是「找城市」：按名字查（Open-Meteo geocoding），把候选列出来让用户挑。
export async function searchWidgetCityAction() {
  const { state, render, readableError, DESKTOP_VIEW, SearchWeatherCity } = widgetHost;
  const name = String(document.querySelector("#widgetCityInput")?.value || "").trim();
  state.widgetCityQuery = name;
  state.widgetCityError = "";
  if (!name) {
    state.widgetCityResults = [];
    state.widgetCityError = "先写城市名字。";
    if (state.view === DESKTOP_VIEW) render();
    return;
  }
  state.widgetCityBusy = true;
  if (state.view === DESKTOP_VIEW) render();
  try {
    const cities = await SearchWeatherCity(name);
    state.widgetCityResults = Array.isArray(cities) ? cities : [];
    if (!state.widgetCityResults.length) state.widgetCityError = `找不到叫「${name}」的城市，换个写法试试（英文名往往更容易找到）。`;
  } catch (error) {
    state.widgetCityResults = [];
    state.widgetCityError = readableError(error);
  } finally {
    state.widgetCityBusy = false;
    if (state.view === DESKTOP_VIEW) render();
  }
}

// pickWidgetCity 选了一个城市：存成天气城市（并打开天气），顺手把天气取回来。
export async function pickWidgetCity(key, label) {
  if (!key) return;
  const { state, showToast, loadFenceState, render, DESKTOP_VIEW, RefreshWidgetWeather, readableError } = widgetHost;
  state.widgetCityResults = [];
  state.widgetCityError = "";
  state.widgetCityQuery = "";
  state.weatherError = "";
  await saveWidgetSettings({ weather: true, weatherAt: key, label }, { quiet: true });
  showToast(`天气城市已换成 ${label}`);
  // 换了城市：马上取一次天气（不等后台的 15 分钟），取到了再重画预览。
  state.weatherBusy = true;
  if (state.view === DESKTOP_VIEW) render();
  try {
    const snapshot = await RefreshWidgetWeather();
    if (snapshot && state.fence) state.fence.widgetWeather = snapshot;
    state.weatherError = "";
  } catch (error) {
    state.weatherError = readableError(error);
    showToast(state.weatherError, "error");
  } finally {
    state.weatherBusy = false;
    await loadFenceState();
    if (state.view === DESKTOP_VIEW) render();
  }
}

// handleWidgetWeather 是后端取到（或取失败了）天气时推来的事件：更新预览；桌面页开着就重画这一页。
export function handleWidgetWeather(snapshot) {
  const { state, render, DESKTOP_VIEW } = widgetHost;
  if (!snapshot || typeof snapshot !== "object" || !state.fence) return;
  state.fence.widgetWeather = snapshot;
  if (state.view === DESKTOP_VIEW && document.querySelector("#widgetsPanel")) render();
}

// tickWidgetClocks 把预览里的时间拨到当下（桌面页开着、小组件面板在页面上时每 10 秒一次）：
// 只改时钟那张里的两行字，重画整页会打断正在进行的操作（比如在搜城市）。
export function tickWidgetClocks() {
  const { state, DESKTOP_VIEW } = widgetHost;
  if (state.view !== DESKTOP_VIEW) return;
  const now = new Date();
  const time = widgetClockText(now);
  const date = `${WIDGET_WEEK_FULL[now.getDay()]} ${now.getMonth() + 1}月${now.getDate()}日`;
  const key = `${time}|${date}`;
  if (key === state.widgetClockKey) return;
  state.widgetClockKey = key;
  const cell = document.querySelector('[data-widget-cell="clock"]');
  const timeEl = cell?.querySelector(".wgt-clock-time");
  const dateEl = cell?.querySelector(".wgt-clock-date");
  if (timeEl) timeEl.textContent = time;
  if (dateEl) dateEl.textContent = date;
}
