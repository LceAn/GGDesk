import { materialChoice, tileMaterial, tileColorVars, isTileColor } from "./plugins.js";

// 桌面小组件：时钟、万年历、天气和蓝牙电量的预览和设置。
// 画在桌面上由后端的桌面图层负责；这里只管桌面页上那块「桌面小组件」面板：
// 每个组件有各自的显示开关、锁定和位置。
// 这个文件不直接碰 #app 里别的东西：要用的函数（esc、render、loadFenceState…）由 main.js 通过 bindWidgets 交进来。

const WIDGET_KINDS = [["clock", "时钟"], ["calendar", "万年历"], ["weather", "天气"], ["bluetooth", "蓝牙电量"]];
export const SMART_PANELS = {
  recent: ["最近使用", "history"],
  pinned: ["已置顶", "pin"],
  documents: ["文档", "file-text"],
  images: ["图片", "images"],
  media: ["影音", "film"],
  archives: ["压缩包", "archive"],
  folders: ["文件夹", "folder"],
};
const WIDGET_WEEK_FULL = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];

let widgetHost = null;

// bindWidgets 把 main.js 里的依赖交进来一次。
export function bindWidgets(host) {
  widgetHost = host;
}

function widgetSettingsOf(fence) {
  return fence?.widgetSettings || { clock: false, calendar: false, weather: false, bluetooth: false, position: "bottom-left", weatherAt: "Beijing", label: "北京" };
}

// widgetWeatherText 是 WMO 天气代码的中文说法，和后端 weatherText 一致。
function widgetWeatherText(code) {
  const table = { 0: "晴", 1: "少云", 2: "多云", 3: "阴", 45: "雾", 48: "雾", 51: "毛毛雨", 53: "毛毛雨", 55: "毛毛雨", 56: "冻毛毛雨", 57: "冻毛毛雨", 61: "小雨", 63: "中雨", 65: "大雨", 66: "冻雨", 67: "冻雨", 71: "雪", 73: "雪", 75: "雪", 77: "米雪", 80: "阵雨", 81: "阵雨", 82: "阵雨", 85: "阵雪", 86: "阵雪", 95: "雷阵雨", 96: "雷雨冰雹", 99: "雷雨冰雹" };
  return table[Number(code)] || "未知";
}

function widgetTemp(value) {
  const number = Number(value);
  return Number.isFinite(number) ? `${Math.sign(number) * Math.round(Math.abs(number))}°` : "--";
}

function weatherIcon(current) {
  const code = current?.code;
  if (code === 0) return current.day ? "sun" : "moon";
  if (code >= 95) return "cloud-lightning";
  if ((code >= 71 && code <= 77) || code === 85 || code === 86) return "cloud-snow";
  if (code >= 51) return "cloud-rain";
  if (code === 45 || code === 48) return "cloud-fog";
  return code === 3 ? "cloud" : "cloud-sun";
}

function lunarLabels(now) {
  try {
    const parts = new Intl.DateTimeFormat("zh-CN-u-ca-chinese", {year: "numeric", month: "long", day: "numeric"}).formatToParts(now);
    const part = (name) => parts.find((item) => item.type === name)?.value;
    const day = Number(part("day"));
    if (!part("yearName") || !day) return {};
    const digits = "十一二三四五六七八九";
    const number = day === 20 ? "二十" : day === 30 ? "三十" : `${day <= 10 ? "初" : day < 20 ? "十" : "廿"}${digits[day % 10]}`;
    return { year: `${part("yearName")}年`, date: `农历${part("month")}${number}` };
  } catch {
    return {};
  }
}

const BLUETOOTH_ICONS = { headphones: "headphones", mouse: "mouse", keyboard: "keyboard", speaker: "speaker", phone: "smartphone" };

function bluetoothPreview(enabled, snapshot, page = 0) {
  const { esc } = widgetHost;
  const devices = enabled && Array.isArray(snapshot?.devices) ? snapshot.devices : [];
  if (!devices.length || snapshot?.unavailable) {
    const label = !enabled ? "蓝牙电量未开启" : !snapshot ? "正在读取蓝牙设备…" :
      snapshot.unavailable ? "暂时无法读取蓝牙设备" : "暂无已连接设备";
    return `<div class="wgt-bt-empty"><i data-lucide="bluetooth"></i><span>${label}</span></div>`;
  }

  const pages = Math.ceil(devices.length / 4);
  page = Math.min(page, pages - 1);
  const group = devices.slice(page * 4, page * 4 + 4);
  const pager = pages > 1 ? `<button type="button" data-bt-page="${(page + 1) % pages}" aria-label="查看下一页蓝牙设备" title="下一页 · 桌面上可用滚轮翻页">${page + 1}/${pages}<i data-lucide="chevron-right"></i></button>` : "";
  return `<div class="wgt-bt-head"><i data-lucide="bluetooth"></i>蓝牙电量<small>已连接 ${devices.length} 台</small>${pager}</div>
    <div class="wgt-bt-devices${group.length === 1 ? " is-single" : ""}">
    ${group.map(({ name, kind, battery }) => {
      const icon = Object.hasOwn(BLUETOOTH_ICONS, kind) ? BLUETOOTH_ICONS[kind] : "bluetooth";
      const valid = Number.isInteger(battery) && battery >= 0 && battery <= 100;
      const level = !valid ? "unknown" : battery <= 10 ? "critical" : battery <= 20 ? "low" : "normal";
      const value = valid ? `${battery}%` : "未上报";
      return `<div class="wgt-bt-device" data-level="${level}" title="${esc(name)} · ${valid ? value : "设备未上报电量"}">
        <div class="wgt-bt-ring" aria-hidden="true">
          <svg viewBox="0 0 48 48" fill="none" stroke-width="4">
            <circle cx="24" cy="24" r="22" class="wgt-bt-track"/>
            ${valid && battery > 0 ? `<circle cx="24" cy="24" r="22" pathLength="100" stroke="currentColor" stroke-linecap="round" stroke-dasharray="${battery} 100" transform="rotate(-90 24 24)"/>` : ""}
          </svg>
          <i data-lucide="${icon}"></i>
        </div>
        <bdi>${esc(name)}</bdi><strong>${value}</strong>
      </div>`;
    }).join("")}
    </div>`;
}

// 蓝牙变化不重建整页，以保留搜索框内容和开关焦点。
export function handleWidgetBluetooth(snapshot) {
  const { state, WIDGET_VIEW, drawActionIcons } = widgetHost;
  if (!state.fence?.widgetSettings?.bluetooth || !snapshot) return;
  state.fence.widgetBluetooth = snapshot;
  if (state.view !== WIDGET_VIEW) return;
  const panel = document.querySelector(".is-bluetooth .wgt-panel");
  if (!panel) return;
  panel.innerHTML = bluetoothPreview(true, snapshot);
  drawActionIcons();
}

export function nextBluetoothPage(button) {
  const { state, drawActionIcons } = widgetHost;
  const panel = button.closest(".wgt-panel");
  panel.innerHTML = bluetoothPreview(true, state.fence.widgetBluetooth, Number(button.dataset.btPage));
  drawActionIcons();
  panel.querySelector("[data-bt-page]")?.focus({ preventScroll: true });
}

function widgetPreviewBody(kind, settings, weather, now = new Date()) {
  const { esc } = widgetHost;
  if (kind === "clock") {
    const hour = now.getHours();
    const minute = now.getMinutes();
    const date = `${now.getMonth() + 1}月${now.getDate()}日　${WIDGET_WEEK_FULL[now.getDay()]}`;
    return `<div class="wgt-clock-copy">
      <time class="wgt-clock-time">${String(hour).padStart(2, "0")}:${String(minute).padStart(2, "0")}</time>
      <span class="wgt-clock-date">${date}</span>
      <span class="wgt-lunar">${esc(lunarLabels(now).date || "")}</span>
    </div>
    <div class="wgt-dial" aria-hidden="true" style="--hours:${hour * 30 + minute / 2}deg;--minutes:${minute * 6}deg">
      ${Array.from({ length: 12 }, (_, i) => `<i style="--angle:${30*i}deg"></i>`).join("")}
      <b></b>
    </div>`;
  }
  if (kind === "calendar") {
    const first = new Date(now.getFullYear(), now.getMonth(), 1);
    const count = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
    const start = (first.getDay() + 6) % 7;
    const days = Array.from({length: start + count}, (_, i) => {
      const day = i - start + 1;
      return `<span${day === now.getDate() ? ' class="is-today" aria-current="date"' : ""}>${day > 0 ? day : ""}</span>`;
    });
    const week = Array.from("一二三四五六日", (d) => `<span class="wgt-cal-week">${d}</span>`);
    return `<div class="wgt-cal-title">${now.getFullYear()}年${now.getMonth() + 1}月<small>${esc(lunarLabels(now).year || "")}</small></div>
      <div class="wgt-cal-grid">${week.join("")}${days.join("")}</div>`;
  }
  const city = weather?.city || settings.label || "天气";
  const current = weather?.current;
  const symbol = `<i class="wgt-condition" data-lucide="${weatherIcon(current)}"></i>`;
  if (!current) {
    return `<div class="wgt-wx-empty">${symbol}<strong>${esc(city)}</strong><span>${!settings.weather ? "天气未开启" : widgetHost.state.weatherBusy ? "正在更新…" : "暂无天气数据"}</span></div>`;
  }
  const forecast = (label, day) => {
    if (!day?.date && !day?.weekday) return "";
    return `<div class="wgt-forecast"><b>${label}</b><span>${widgetWeatherText(day.code)}${day.rain > 0 ? ` · ${Number(day.rain)}%` : ""}</span><b>${widgetTemp(day.high)} / ${widgetTemp(day.low)}</b></div>`;
  };
  return `<div class="wgt-wx-head"><strong title="${esc(city)}">${esc(city)}</strong><small>${weather.stale ? "旧数据" : esc(weather.updatedAt || "")}</small></div>
    <div class="wgt-wx-mid"><span>${widgetTemp(current.temperature)}</span>${widgetWeatherText(current.code)}${symbol}</div>
    ${forecast("今天", weather.today)}${forecast("明天", weather.tomorrow)}
    <div class="wgt-wx-foot">体感 ${widgetTemp(current.apparent)}　湿度 ${Number(current.humidity)}%　风 ${Math.round(current.windSpeed)} km/h</div>`;
}

export function tilePositionButtons(fence, kind, title, disabled = false) {
  const { esc } = widgetHost;
  const { locked, placed } = fence?.panels?.tiles?.[kind] || {};
  const scale = fence?.panels?.tiles?.[kind]?.scale || 100;
  const sizing = widgetHost.state.lang === "en-US" ? "Tile size" : "图块尺寸";
  const action = locked ? "解锁位置" : "锁定位置";
  return `<div class="position-actions">
    ${materialChoice(fence,kind,title,esc)}
    <label class="tile-sizing" title="${sizing} · ${scale}%"><i data-lucide="scaling"></i>
      <select data-tile-scale="${esc(kind)}" aria-label="${esc(title)} · ${sizing}">
        ${[75,100,125].map(n=>`<option value="${n}" ${n===scale?"selected":""}>${n}%</option>`).join("")}
      </select>
    </label>
    <button type="button" data-position-action="locked" data-tile="${kind}" aria-pressed="${Boolean(locked)}" title="${action}" aria-label="${esc(title)}：${action}" ${disabled ? "disabled" : ""}><i data-lucide="${locked ? "lock-keyhole" : "lock-keyhole-open"}"></i></button>
    <button type="button" data-position-action="reset" data-tile="${kind}" title="恢复自动位置" aria-label="${esc(title)}：恢复自动位置" ${disabled || !placed ? "disabled" : ""}><i data-lucide="rotate-ccw"></i></button>
  </div>`;
}

export function widgetPreviewMarkup(fence, absent, disabled = false) {
  const { esc } = widgetHost;
  const settings = widgetSettingsOf(fence);
  return WIDGET_KINDS.map(([kind, title]) => {
    const off = !settings[kind];
    const finish = tileMaterial(fence,kind);
    const missing = !off && absent?.has(kind);
    return `
      <div class="wgt-cell is-${kind}${off ? " is-off" : ""}" data-widget-cell="${kind}">
        <div class="wgt-caption">
          <label class="checkline rule-toggle">
            <input type="checkbox" id="settingWidget_${kind}" data-widget-toggle="${kind}" aria-label="${esc(title)}：显示在桌面" ${off ? "" : "checked"} ${disabled ? "disabled" : ""}>
            <i data-lucide="${{clock:"clock", calendar:"calendar-days", weather:"cloud-sun", bluetooth:"bluetooth"}[kind]}"></i>
            <span>${title}</span>
          </label>
          <div class="wgt-adjust">
            ${missing ? `<button class="place-tile" data-place-tile="${kind}" aria-pressed="false" title="桌面空间不足，选择预览中的位置">手动放置</button>` : ""}
            ${tilePositionButtons(fence, kind, title, disabled || off)}
          </div>
        </div>
        <div class="wgt-scene"><div class="wgt-panel" data-finish="${isTileColor(finish) ? "custom" : finish}" style="${tileColorVars(finish)}">${kind === "bluetooth" ? bluetoothPreview(!off, fence?.widgetBluetooth) : widgetPreviewBody(kind, settings, !off && fence?.widgetWeather)}</div></div>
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
  const kind = Object.hasOwn(SMART_PANELS, widget.kind) || WIDGET_KINDS.some(([k]) => k === widget.kind) ? widget.kind : "clock";
  const icon = ({metrics:"activity",notes:"notebook-pen",tasks:"list-checks"})[widget.template] ||
    (widget.kind.includes(":") ? "puzzle" : SMART_PANELS[kind]?.[1] || ({ clock: "clock", calendar: "calendar-days", weather: "cloud-sun", bluetooth: "bluetooth" })[kind]);
  const narrow = Number(widget.w) < 220;
  const finish = tileMaterial(widgetHost.state.fence,widget.kind);
  return `<div class="desktop-map-widget kind-${kind}${narrow ? " is-narrow" : ""}" data-map-tile="${esc(widget.kind)}" data-locked="${Boolean(widget.locked)}" data-finish="${isTileColor(finish) ? "custom" : finish}" style="${tileColorVars(finish)}--x:${pct(widget.x, width)}%;--y:${pct(widget.y, height)}%;--w:${pct(widget.w, width)}%;--h:${pct(widget.h, height)}%" title="${esc(`${widget.title || kind}：${widget.locked ? "位置已锁定" : "可拖动"}`)}"><i data-lucide="${icon}"></i>${narrow ? "" : `<span>${esc(widget.title || "")}</span>`}</div>`;
}

// widgetsPanel 是桌面页最下面的「桌面小组件」一块：预览、开关、位置、天气城市。
export function widgetsPanel(fence, ready, widgets) {
  const { state, esc } = widgetHost;
  const settings = widgetSettingsOf(fence);
  const absent = ready && fence.grid?.width > 0
    ? new Set(WIDGET_KINDS.map(([kind]) => kind).filter(kind => !widgets.some(w => w.kind === kind)))
    : null;
  const weather = settings.weather ? fence?.widgetWeather : null;
  let weatherStatus = "";
  if (state.weatherBusy) weatherStatus = "正在更新天气…";
  else if (state.weatherError) weatherStatus = state.weatherError;
  else if (weather?.stale) weatherStatus = `天气更新失败，显示上次数据（${weather.updatedAt || "时间未知"}）`;
  else if (settings.weather && !weather) weatherStatus = "暂无天气数据";
  else if (settings.weather) weatherStatus = "Open-Meteo · 每 15 分钟更新";
  const city = settings.label || "北京";
  const cities = state.widgetCityResults || [];
  const systemDark = state.systemTheme === "dark";
  const dim = !ready || fence?.widgetsBusy || state.fenceBusy;
  return `
    <section class="widgets-panel" id="widgetsPanel">
      <div class="wgt-previews${systemDark ? " is-dark" : ""}" id="widgetPreviews">
        ${widgetPreviewMarkup(fence, absent, dim)}
      </div>
      <div class="widgets-controls">
        <div class="widgets-weather-row">
          <span class="widgets-city" id="widgetCityLabel"><i data-lucide="map-pin"></i><b title="${esc(city)}">${esc(city)}</b></span>
          <input id="widgetCityInput" type="search" aria-label="搜索天气城市" placeholder="搜索城市" autocomplete="off" spellcheck="false" value="${esc(state.widgetCityQuery || "")}" ${dim ? "disabled" : ""}>
          <button type="button" id="widgetCitySearch" title="搜索城市" aria-label="搜索城市" ${dim || state.widgetCityBusy ? "disabled" : ""}><i data-lucide="${state.widgetCityBusy ? "refresh-cw" : "search"}"></i></button>
          <button type="button" id="widgetWeatherRefresh" title="刷新天气" aria-label="刷新天气" ${dim || state.weatherBusy || !settings.weather ? "disabled" : ""}><i data-lucide="refresh-cw"></i></button>
          <span class="widgets-weather-status${state.weatherError ? " is-error" : ""}" role="status" id="widgetWeatherStatus">${esc(weatherStatus)}</span>
        </div>
        ${state.widgetCityError || cities.length ? `<div class="widgets-city-results" id="widgetCityResults">
          ${state.widgetCityError ? `<span class="widgets-city-note is-error">${esc(state.widgetCityError)}</span>` : `<span class="widgets-city-note">选一个：</span>${cities.map((item) => `<button type="button" class="widgets-city-option" data-city-key="${esc(item.key)}" data-city-label="${esc(item.name)}" title="把天气城市换成 ${esc(item.name)}"><b>${esc(item.name)}</b>${item.admin || item.country ? `<small>${esc([item.admin, item.country].filter(Boolean).join(" · "))}</small>` : ""}</button>`).join("")}`}
        </div>` : ""}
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
    const { state, render, WIDGET_VIEW } = widgetHost;
    // 只在颜色和预览现在画的不一样时才重画（可能还是首屏，面板还没画出来）。
    const panel = document.querySelector("#widgetsPanel .wgt-previews");
    const drawnDark = Boolean(panel?.classList.contains("is-dark"));
    if (state.view === WIDGET_VIEW && panel && drawnDark !== (state.systemTheme === "dark")) render();
  }).catch(() => {});
}

// saveWidgetSettings 把一组设置交给后端（写配置、马上把桌面重画一遍），再把现状读回来重画这一页。
export async function saveWidgetSettings(partial, { quiet = false, waitWeather = false } = {}) {
  const { state, render, showToast, readableError, loadFenceState, WIDGET_VIEW, SaveDesktopWidgetSettings } = widgetHost;
  const current = widgetSettingsOf(state.fence);
  const next = { ...current, ...partial };
  if (state.fence?.widgetsBusy) return false;
  if (state.fence) state.fence.widgetsBusy = true;
  if (state.view === WIDGET_VIEW) document.querySelectorAll("#widgetsPanel input, #widgetsPanel select, #widgetsPanel button").forEach((control) => { control.disabled = true; });
  if (partial.weather === false) state.weatherError = "";
  try {
    await SaveDesktopWidgetSettings({
      clock: Boolean(next.clock),
      calendar: Boolean(next.calendar),
      weather: Boolean(next.weather),
      bluetooth: Boolean(next.bluetooth),
      position: next.position === "bottom-right" ? "bottom-right" : "bottom-left",
      weatherAt: next.weatherAt || "Beijing",
      label: next.label || "",
    });
    await loadFenceState();
    if (!quiet) {
      const saved = widgetSettingsOf(state.fence);
      const kinds = WIDGET_KINDS.filter(([kind]) => saved[kind]).map(([, title]) => title);
      showToast(kinds.length ? `桌面小组件：${kinds.join("、")}` : "桌面小组件已全部关闭");
    }
    if (waitWeather && next.weather) refreshWidgetWeatherAction();
    return true;
  } catch (error) {
    await loadFenceState();
    showToast(readableError(error), "error");
    return false;
  } finally {
    if (state.fence) state.fence.widgetsBusy = false;
    if (state.view === WIDGET_VIEW) render();
  }
}

// refreshWidgetWeatherAction 是「刷新天气」：立刻联网取一次，失败的话把原因说出来。
export async function refreshWidgetWeatherAction() {
  const { state, render, showToast, readableError, loadFenceState, WIDGET_VIEW, RefreshWidgetWeather } = widgetHost;
  if (state.weatherBusy) return;
  state.weatherBusy = true;
  state.weatherError = "";
  await loadSystemTheme();
  if (state.view === WIDGET_VIEW) render();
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
    if (state.view === WIDGET_VIEW) render();
  }
}

// searchWidgetCityAction 是「找城市」：按名字查（Open-Meteo geocoding），把候选列出来让用户挑。
export async function searchWidgetCityAction() {
  const { state, render, readableError, WIDGET_VIEW, SearchWeatherCity } = widgetHost;
  const name = String(document.querySelector("#widgetCityInput")?.value || "").trim();
  state.widgetCityQuery = name;
  state.widgetCityError = "";
  if (!name) {
    state.widgetCityResults = [];
    state.widgetCityError = "先写城市名字。";
    if (state.view === WIDGET_VIEW) render();
    return;
  }
  state.widgetCityBusy = true;
  if (state.view === WIDGET_VIEW) render();
  try {
    const cities = await SearchWeatherCity(name);
    state.widgetCityResults = Array.isArray(cities) ? cities : [];
    if (!state.widgetCityResults.length) state.widgetCityError = `找不到叫「${name}」的城市，换个写法试试（英文名往往更容易找到）。`;
  } catch (error) {
    state.widgetCityResults = [];
    state.widgetCityError = readableError(error);
  } finally {
    state.widgetCityBusy = false;
    if (state.view === WIDGET_VIEW) render();
  }
}

// pickWidgetCity 选了一个城市：存成天气城市（并打开天气），顺手把天气取回来。
export async function pickWidgetCity(key, label) {
  if (!key) return;
  const { state, showToast, loadFenceState, render, WIDGET_VIEW, RefreshWidgetWeather, readableError } = widgetHost;
  state.widgetCityResults = [];
  state.widgetCityError = "";
  state.widgetCityQuery = "";
  state.weatherError = "";
  if (!await saveWidgetSettings({ weather: true, weatherAt: key, label }, { quiet: true })) return;
  showToast(`天气城市已换成 ${label}`);
  // 换了城市：马上取一次天气（不等后台的 15 分钟），取到了再重画预览。
  state.weatherBusy = true;
  if (state.view === WIDGET_VIEW) render();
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
    if (state.view === WIDGET_VIEW) render();
  }
}

// 后台天气推送只更新预览和状态，避免打断城市输入。
export function handleWidgetWeather(snapshot) {
  const { state, drawActionIcons, WIDGET_VIEW } = widgetHost;
  if (!snapshot || typeof snapshot !== "object" || !state.fence) return;
  const settings = widgetSettingsOf(state.fence);
  if (!settings.weather || (snapshot.cityKey && settings.weatherAt !== snapshot.cityKey)) return;
  state.fence.widgetWeather = snapshot;
  if (state.view !== WIDGET_VIEW) return;
  const panel = document.querySelector(".is-weather .wgt-panel");
  if (!panel) return;
  panel.innerHTML = widgetPreviewBody("weather", settings, snapshot);
  const status = document.querySelector("#widgetWeatherStatus");
  if (status) {
    status.textContent = snapshot.stale ? "天气更新失败，显示上次数据" : "Open-Meteo · 每 15 分钟更新";
    status.classList.toggle("is-error", !!snapshot.stale);
  }
  if (!snapshot.stale) state.weatherError = "";
  drawActionIcons();
}

// 只替换表盘和日期，保留输入、开关焦点与滚动位置。
export function tickWidgetClocks() {
  const { state, WIDGET_VIEW } = widgetHost;
  if (state.view !== WIDGET_VIEW) return;
  const now = new Date();
  const key = now.toDateString() + "|" + now.getHours() + ":" + now.getMinutes();
  if (key === state.widgetClockKey) return;
  const changedDate = state.widgetClockKey.split("|")[0] !== now.toDateString();
  state.widgetClockKey = key;
  for (const kind of changedDate ? ["clock", "calendar"] : ["clock"]) {
    const panel = document.querySelector(`[data-widget-cell="${kind}"] .wgt-panel`);
    if (panel) panel.innerHTML = widgetPreviewBody(kind, null, null, now);
  }
}
