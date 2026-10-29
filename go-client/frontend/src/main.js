import "./style.css";
import {
  AlertTriangle,
  ArrowDownUp,
  ArrowLeft,
  CheckCircle2,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  CopyCheck,
  Database,
  FileOutput,
  FolderInput,
  FolderOpen,
  HardDrive,
  Info,
  LayoutGrid,
  Maximize2,
  Monitor,
  Minus,
  Palette,
  Plus,
  Pencil,
  RefreshCw,
  Play,
  ScanSearch,
  Search,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Moon,
  Pin,
  PinOff,
  Layers,
  Tag,
  Trash2,
  X,
  createIcons,
} from "lucide";
import { ClipboardSetText, EventsOn, OnFileDrop, WindowHide, WindowMinimise, WindowToggleMaximise, Quit } from "../wailsjs/runtime/runtime";
import {
  AddScanResults,
  AnalyzeDuplicates,
  AppendListValue,
  AutoClassify,
  BackupDatabase,
  CancelScan,
  CleanOldBackups,
  CreateCategory,
  DeleteCategory,
  DeleteShortcut,
  ExportData,
  GenerateShortcutsFromScan,
  AddManualShortcut,
  GetAutoStart,
  GetBrokenShortcuts,
  GetCategories,
  GetCategoryCounts,
  GetIconBase64,
  GetOverview,
  GetSettingsBundle,
  GetShortcutTarget,
  ImportData,
  ImportDroppedFiles,
  LaunchShortcut,
  LaunchShortcutAsAdmin,
  ListBackups,
  ListShortcuts,
  LogFrontend,
  MoveCategory,
  OpenBackupsDir,
  OpenFileLocation,
  OpenLogsDir,
  PreviewOutputShortcuts,
  RemoveDuplicateShortcuts,
  RenameCategory,
  ResetDatabase,
  ResetWindowPosition,
  ResolveOutputPath,
  ReorderShortcuts,
  RestoreBackup,
  SaveOutputPath,
  SaveSettingsBundle,
  ScanPrograms,
  SetAlwaysOnTop,
  SetAutoStart,
  UndoDeleteShortcut,
  SetShortcutPinned,
  TargetExists,
  UpdateShortcutCategory,
  UpdateShortcutName,
  UpdateShortcutTarget,
  VacuumDatabase,
} from "../wailsjs/go/main/App";

const ACTION_ICONS = {
  AlertTriangle,
  ArrowDownUp,
  ArrowLeft,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  CopyCheck,
  Database,
  FileOutput,
  FolderInput,
  FolderOpen,
  HardDrive,
  Info,
  LayoutGrid,
  Maximize2,
  Monitor,
  Minus,
  Palette,
  Plus,
  Pencil,
  RefreshCw,
  Play,
  ScanSearch,
  Search,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Moon,
  Pin,
  PinOff,
  Layers,
  Tag,
  Trash2,
  X,
};

const SETTINGS_VIEWS = [
  ["settings", "快捷页", "layout-grid"],
  ["scan", "扫描程序", "scan-search"],
  ["output", "生成路径", "file-output"],
  ["dedup", "清理去重", "copy-check"],
  ["rules", "扫描规则", "sliders-horizontal"],
  ["data", "数据管理", "database"],
  ["about", "关于", "info"],
];

const state = {
  view: "quick",
  shortcuts: [],
  categories: ["全部", "默认"],
  categoryCounts: {},
  overview: null,
  settings: null,
  scanResults: [],
  outputPreview: [],
  dedupGroups: [],
  selectedCategory: "全部",
  query: "",
  sortBy: "name",
  outputPath: "",
  dedupThreshold: 0.6,
  busy: false,
  toast: "",
  toastType: "success",
  error: "",
  activeIndex: -1,
  loading: false,
  scanProgress: null,
  scanStopping: false,
  iconCache: {},
  shortcutRequest: 0,
  iconSize: 48,
  theme: "light",
  themeSetting: "light",
  hideOnBlur: false,
  closeAction: "exit",
  tableQuery: "",
  dedupBusy: false,
  autostart: false,
  alwaysOnTop: false,
  broken: null,
  backups: [],
  searchHistory: [],
  rowSelection: new Set(),
  dragId: null,
  includeStartMenu: true,
  includeUWP: false,
  // 运行期集合：折叠的去重组、正在启动的条目。
  dedupCollapsed: new Set(),
  launching: new Set(),
  toastAction: null,
};

// 搜索历史存 localStorage，换数据库也不丢。
const searchHistoryKey = "ggdesk_search_history";
try {
  state.searchHistory = JSON.parse(localStorage.getItem(searchHistoryKey) || "[]");
  if (!Array.isArray(state.searchHistory)) state.searchHistory = [];
} catch (_) {
  state.searchHistory = [];
}

function pushSearchHistory(query) {
  const word = String(query || "").trim();
  if (!word) return;
  state.searchHistory = [word, ...state.searchHistory.filter((item) => item !== word)].slice(0, 6);
  try {
    localStorage.setItem(searchHistoryKey, JSON.stringify(state.searchHistory));
  } catch (_) {
    // 隐私模式等场景写不进去就算了。
  }
}

// 主题跟随系统：仅在设置项为 system 时生效。
const systemDarkQuery = typeof matchMedia === "function" ? matchMedia("(prefers-color-scheme: dark)") : null;
if (systemDarkQuery?.addEventListener) {
  systemDarkQuery.addEventListener("change", () => {
    if (state.themeSetting !== "system") return;
    applyTheme(resolveTheme("system"));
    renderShell();
  });
}

function resolveTheme(setting) {
  if (setting === "system") {
    return systemDarkQuery?.matches ? "dark" : "light";
  }
  return setting === "dark" ? "dark" : "light";
}

function applyTheme(resolved) {
  state.theme = resolved;
  document.documentElement.dataset.theme = resolved;
}

let iconObserver = null;
let iconQueue = [];
const iconQueued = new Set();
const iconLoading = new Set();
let iconPumpRunning = false;

const app = document.querySelector("#app");
document.documentElement.dataset.theme = "light";
applyLauncherSize();

boot();

// 前端异常上报到后端 stderr：打包后没有 devtools，这是唯一的诊断通道。
let lastReportedError = "";
function reportFrontendError(error) {
  try {
    const text = error?.stack || error?.message || String(error);
    if (!text || text === lastReportedError) return;
    lastReportedError = text;
    LogFrontend(text);
  } catch (_) {
    // 上报本身失败就算了，别再抛。
  }
}
window.addEventListener("error", (event) => reportFrontendError(event.error || event.message));
window.addEventListener("unhandledrejection", (event) => reportFrontendError(event.reason));

async function boot() {
  renderShell();
  await refreshAll();
}

function renderShell() {
  app.innerHTML = `
    <header class="titlebar">
      <div class="titlebar-left">
        <button class="titlebar-brand" data-view="quick" title="返回主页">
          <span class="brand-glyph">G</span>
          <span class="brand-name">GGDesk</span>
        </button>
      </div>
      <div class="titlebar-right">
        <button class="titlebar-btn titlebar-settings" id="toggleTheme" title="切换深浅色" aria-label="切换深浅色"><i data-lucide="${state.theme === "dark" ? "sun" : "moon"}"></i></button>
        ${state.view === "quick"
          ? `<button class="titlebar-btn titlebar-settings" data-view="settings" title="设置" aria-label="设置"><i data-lucide="settings"></i></button>`
          : `<button class="titlebar-btn titlebar-settings" data-view="quick" title="返回主页" aria-label="返回主页"><i data-lucide="arrow-left"></i></button>`}
        <span class="titlebar-divider"></span>
        <button class="titlebar-btn win-ctrl" data-window="min" title="最小化" aria-label="最小化"><i data-lucide="minus"></i></button>
        <button class="titlebar-btn win-ctrl" data-window="max" title="最大化" aria-label="最大化"><i data-lucide="maximize-2"></i></button>
        <button class="titlebar-btn win-ctrl close" data-window="close" title="关闭" aria-label="关闭"><i data-lucide="x"></i></button>
      </div>
    </header>
    <div class="body">
      <main class="main ${state.view === "quick" ? "main-quick" : "main-settings"}">
        <div id="view"></div>
      </main>
    </div>
    <div id="shortcutMenu" class="shortcut-menu" role="menu" hidden></div>
    <div id="shortcutDialog" class="shortcut-dialog" hidden></div>
    <div id="toast" class="toast"></div>
  `;
  if (!renderShell.bound) {
    app.addEventListener("click", handleClick);
    app.addEventListener("change", handleChange);
    app.addEventListener("input", debounce(handleInput, 180));
    app.addEventListener("contextmenu", handleContextMenu);
    app.addEventListener("dblclick", handleTitlebarDoubleClick);
    app.addEventListener("keydown", handleKeyDown);
    app.addEventListener("error", handleImageError, true);
    app.addEventListener("scroll", closeShortcutMenu, true);
    // 分类条上滚动鼠标滚轮 = 横向滚动（分类多时不用去找滚动条）。
    app.addEventListener("wheel", handleCategoryWheel, { passive: false });
    window.addEventListener("blur", handleWindowBlur);
    window.addEventListener("resize", handleWindowResize);
    // 扫描进度由后端事件推送，只订阅一次，避免重复绑定导致重复刷新。
    if (typeof EventsOn === "function") {
      EventsOn("scan:progress", handleScanProgress);
      EventsOn("scan:results", handleScanResults);
    }
    // 拖 exe/lnk 进窗口直接入库；useDropTarget=false 表示整窗都可接。
    if (typeof OnFileDrop === "function") {
      OnFileDrop(handleFileDrop, false);
    }
    // 网格内拖拽排序 / 拖到分类芯片移动，全部走事件委托。
    app.addEventListener("dragstart", handleDragStart);
    app.addEventListener("dragover", handleDragOver);
    app.addEventListener("dragleave", handleDragLeave);
    app.addEventListener("drop", handleDrop);
    app.addEventListener("dragend", handleDragEnd);
    renderShell.bound = true;
  }
  render();
  drawActionIcons();
}

async function refreshAll() {
  state.error = "";
  // 数据可能已变，批量选择里的旧 ID 直接作废。
  state.rowSelection.clear();
  try {
    await Promise.all([loadOverview(), loadCategories(), loadSettings(), loadAutoStart()]);
    await loadShortcuts();
    state.outputPath ||= state.settings?.settings?.output_path || "";
  } catch (error) {
    state.error = readableError(error);
  }
  render();
}

async function loadAutoStart() {
  try {
    state.autostart = await GetAutoStart();
  } catch (_) {
    state.autostart = false; // 读取失败按未启用处理，开关仍可尝试重新开启。
  }
}

async function loadOverview() {
  state.overview = await GetOverview();
}

async function loadCategories() {
  state.categories = await GetCategories(true);
  try {
    state.categoryCounts = (await GetCategoryCounts()) || {};
  } catch (_) {
    // 计数只是辅助展示，失败时静默降级为不显示徽标。
    state.categoryCounts = {};
  }
  if (!state.categories.includes(state.selectedCategory)) {
    state.selectedCategory = "全部";
  }
}

async function loadSettings() {
  state.settings = await GetSettingsBundle();
  const savedSort = state.settings?.settings?.launcher_sort_by;
  if (["name", "count", "added", "custom"].includes(savedSort)) {
    state.sortBy = savedSort;
  }
  state.themeSetting = ["light", "dark", "system"].includes(state.settings?.settings?.theme)
    ? state.settings.settings.theme : "light";
  applyTheme(resolveTheme(state.themeSetting));
  state.hideOnBlur = state.settings?.settings?.hide_on_blur === "true";
  state.closeAction = state.settings?.settings?.close_action === "hide" ? "hide" : "exit";
  state.alwaysOnTop = state.settings?.settings?.always_on_top === "true";
  const savedIconSize = Number(state.settings?.settings?.launcher_icon_size);
  if (Number.isFinite(savedIconSize)) {
    state.iconSize = Math.max(36, Math.min(64, savedIconSize));
  }
  applyLauncherSize();
}

async function loadShortcuts({ preserveLayout = false } = {}) {
  const request = ++state.shortcutRequest;
  state.loading = true;
  resetIconWork();
  if (preserveLayout && state.view === "quick") renderLauncherResults();
  else render();
  try {
    const shortcuts = await ListShortcuts({
      category: state.selectedCategory,
      query: state.query,
      sortBy: state.sortBy,
    });
    if (request !== state.shortcutRequest) return;
    state.shortcuts = shortcuts || [];
    state.activeIndex = state.shortcuts.length
      ? Math.max(0, Math.min(state.activeIndex, state.shortcuts.length - 1))
      : -1;
    state.loading = false;
    if (preserveLayout && state.view === "quick") renderLauncherResults();
    else render();
    observeShortcutIcons(request);
  } catch (error) {
    if (request === state.shortcutRequest) {
      state.loading = false;
      state.error = readableError(error);
      if (preserveLayout && state.view === "quick") renderLauncherResults();
      else render();
    }
    throw error;
  }
}

function render() {
  const view = document.querySelector("#view");
  if (!view) return;

  disconnectIconObserver();
  if (state.error) {
    view.innerHTML = errorView(state.error);
  } else if (state.view === "quick") {
    view.innerHTML = quickView();
  } else {
    view.innerHTML = settingsHub();
  }
  renderToast();
  drawActionIcons();
  if (state.view === "quick" && !state.error) observeShortcutIcons(state.shortcutRequest);
}

function settingsHub() {
  return `
    <div class="settings-hub">
      <aside class="settings-nav">
        <div class="settings-nav-heading">
          <span class="settings-nav-mark"><i data-lucide="settings"></i></span>
          <strong>设置</strong>
        </div>
        ${SETTINGS_VIEWS.map(([id, label, icon]) => `
          <button class="settings-tab ${state.view === id ? "active" : ""}" data-settings-view="${id}" aria-current="${state.view === id ? "page" : "false"}">
            <span class="settings-tab-icon"><i data-lucide="${icon}"></i></span>
            <span>${label}</span>
          </button>
        `).join("")}
        <div class="settings-nav-footer">
          <button class="settings-tab settings-back" data-view="quick" title="返回主页">
            <span class="settings-tab-icon"><i data-lucide="arrow-left"></i></span>
            <span>返回主页</span>
          </button>
        </div>
      </aside>
      <section class="settings-content">
        ${settingsContent()}
      </section>
    </div>
  `;
}

function settingsContent() {
  if (state.view === "scan") return scanView();
  if (state.view === "output") return outputView();
  if (state.view === "dedup") return dedupView();
  if (state.view === "rules") return rulesView();
  if (state.view === "data") return dataView();
  if (state.view === "about") return aboutView();
  return shortcutSettingsView();
}

function header(title, subtitle = "") {
  return `
    <header class="page-header">
      <div>
        <h1>${esc(title)}</h1>
        ${subtitle ? `<p>${esc(subtitle)}</p>` : ""}
      </div>
    </header>
  `;
}

function quickView() {
  const visibleCategories = state.categories;
  return `
    <section class="launcher-shell">
      <div class="launcher-hero" role="region" aria-label="快捷方式工具栏">
        <div class="launcher-toolbar">
          <div class="category-scroll-shell">
            <div class="category-scroll" aria-label="应用分类" role="tablist">
            ${visibleCategories.map((category) => {
              const count = category === "全部"
                ? (state.overview?.total ?? 0)
                : (state.categoryCounts?.[category] ?? 0);
              return `
              <button class="filter-chip ${category === state.selectedCategory ? "active" : ""}" data-category-filter="${esc(category)}" role="tab" aria-selected="${category === state.selectedCategory}" title="${esc(category)} · ${count} 个快捷方式">${category !== "全部" ? `<span class="chip-dot" style="--dot:${categoryColor(category)}"></span>` : ""}${esc(category)}</button>
            `;}).join("")}
            </div>
          </div>
          <div class="launcher-actions">
            <div class="launcher-search ${state.query ? "has-value" : ""}" role="search">
              <i class="launcher-search-icon" data-lucide="search"></i>
              <input id="searchBox" autocomplete="off" spellcheck="false" value="${esc(state.query)}" placeholder="搜索应用" aria-label="搜索快捷方式">
              ${state.query ? `<button id="clearSearch" class="search-clear" title="清空搜索" aria-label="清空搜索"><i data-lucide="x"></i></button>` : ""}
              ${state.searchHistory.length ? `<div class="search-history-panel" aria-label="搜索历史">
                <div class="search-history-head">
                  <span class="search-history-label">最近搜索</span>
                  <button type="button" class="search-history-clear" id="clearSearchHistory" title="清空搜索历史" aria-label="清空搜索历史"><i data-lucide="trash-2"></i></button>
                </div>
                <div class="search-history-list">
                  ${state.searchHistory.map((word) => `<button type="button" class="search-history-item" data-search-history="${esc(word)}">${esc(word)}</button>`).join("")}
                </div>
              </div>` : ""}
            </div>
            <label class="launcher-sort-control" title="排序方式">
              <i data-lucide="arrow-down-up"></i>
              <select id="sortBy" class="launcher-sort" aria-label="快捷方式排序">
                <option value="name" ${state.sortBy === "name" ? "selected" : ""}>名称</option>
                <option value="count" ${state.sortBy === "count" ? "selected" : ""}>热度</option>
                <option value="added" ${state.sortBy === "added" ? "selected" : ""}>添加时间</option>
                <option value="custom" ${state.sortBy === "custom" ? "selected" : ""}>自定义</option>
              </select>
              <i class="sort-chevron" data-lucide="chevron-down"></i>
            </label>
          </div>
        </div>
      </div>
      <div class="launcher-results" role="listbox" aria-label="快捷方式结果" aria-busy="${state.loading}">
        ${shortcutResultsMarkup()}
      </div>
    </section>
  `;
}

function shortcutRow(item, index) {
  const cacheKey = iconKey(item);
  const icon = state.iconCache[cacheKey];
  return `
    <article class="launcher-result ${index === state.activeIndex ? "active" : ""}" data-id="${item.id}" data-index="${index}" title="${esc(item.name)}" role="option" aria-label="${esc(item.name)}" aria-selected="${index === state.activeIndex}" tabindex="0" draggable="true">
      ${item.pinned ? `<span class="launcher-pin" title="已固定"><i data-lucide="pin"></i></span>` : ""}
      ${appIcon(item.name, item.category, icon, item.id)}
      <span class="launcher-name">${state.query ? highlight(item.name, state.query) : esc(item.name)}</span>
    </article>
  `;
}

// 分类颜色：同名固定同一色相，任意自定义分类都有稳定的识别色。
function categoryColor(category) {
  let hash = 0;
  const text = String(category || "");
  for (let i = 0; i < text.length; i++) {
    hash = (hash * 31 + text.charCodeAt(i)) >>> 0;
  }
  return `hsl(${hash % 360} 58% 52%)`;
}

function shortcutResultsMarkup() {
  if (state.loading) return loadingRows();
  // 搜索或筛选时给出计数反馈，空态提示里不再重复。
  const counting = (state.query || state.selectedCategory !== "全部")
    && state.shortcuts.length ? `<div class="results-count" role="status">${state.query ? `“${esc(state.query)}” · ` : ""}${state.selectedCategory === "全部" ? "" : `${esc(state.selectedCategory)} · `}${state.shortcuts.length} 个结果</div>` : "";
  const rows = state.shortcuts.map(shortcutRow);
  // 置顶组单独成段：组前标「已固定」，其余部分标「全部」。
  // 之前把分隔插在置顶组之后，等于给普通应用打上了「已固定」的标签。
  const pinnedCount = state.shortcuts.filter((item) => item.pinned).length;
  if (pinnedCount && pinnedCount < state.shortcuts.length) {
    rows.splice(pinnedCount, 0, `<div class="grid-separator"><span>其他</span></div>`);
    rows.unshift(`<div class="grid-separator"><span>已固定</span></div>`);
  }
  return counting + (rows.join("") || noResults());
}

function loadingRows() {
  return Array.from({ length: 12 }, (_, index) => `<div class="loading-row" style="--delay:${index * 60}ms"><span></span></div>`).join("");
}

function noResults() {
  if (!state.shortcuts.length && !state.query && state.selectedCategory === "全部") {
    return `<div class="empty empty-welcome"><div class="empty-symbol"><i data-lucide="layout-grid"></i></div><strong>还没有快捷方式</strong><span>从设置中的扫描程序添加应用</span><button class="ghost" data-settings-view="scan"><i data-lucide="scan-search"></i><span>开始扫描</span></button></div>`;
  }
  return `<div class="empty empty-search"><div class="empty-symbol"><i data-lucide="search"></i></div><strong>没有找到匹配项</strong><span>试试其他名称，或清空筛选条件</span><button class="ghost" id="resetFilters"><i data-lucide="refresh-cw"></i><span>清除筛选</span></button></div>`;
}

function shortcutSettingsView() {
  const categories = state.categories.filter((item) => item !== "全部");
  return `
    ${header("快捷页设置", "把启动页留给应用，把整理动作放在这里。")}
    <section class="settings-grid">
      <div class="panel">
        <div class="panel-heading"><span class="panel-icon"><i data-lucide="layout-grid"></i></span><div><h2>显示与行为</h2><p>调整首页的密度和默认顺序。</p></div></div>
        <div class="stack">
          <label>默认排序
            <select id="settingSort">
              <option value="name" ${state.sortBy === "name" ? "selected" : ""}>名称</option>
              <option value="count" ${state.sortBy === "count" ? "selected" : ""}>热度</option>
              <option value="added" ${state.sortBy === "added" ? "selected" : ""}>添加时间</option>
              <option value="custom" ${state.sortBy === "custom" ? "selected" : ""}>自定义</option>
            </select>
          </label>
          <label>启动
            <select id="settingStartMode">
              <option value="normal" ${state.settings?.settings?.start_minimized !== "true" ? "selected" : ""}>显示主窗口</option>
              <option value="minimized" ${state.settings?.settings?.start_minimized === "true" ? "selected" : ""}>后台待命（热键唤出）</option>
            </select>
          </label>
          <label class="checkline rule-toggle setting-toggle" title="登录 Windows 后自动运行 GGDesk">
            <input id="settingAutostart" type="checkbox" ${state.autostart ? "checked" : ""}> <span>开机自动启动</span>
          </label>
          <label>图标大小
            <span class="range-line"><input id="settingIconSize" type="range" min="36" max="64" step="2" value="${state.iconSize}"><output id="iconSizeValue">${state.iconSize}px</output></span>
          </label>
          <label>外观
            <select id="settingTheme">
              <option value="light" ${state.themeSetting === "light" ? "selected" : ""}>浅色玻璃</option>
              <option value="dark" ${state.themeSetting === "dark" ? "selected" : ""}>深色玻璃</option>
              <option value="system" ${state.themeSetting === "system" ? "selected" : ""}>跟随系统</option>
            </select>
          </label>
          <label class="checkline rule-toggle setting-toggle" title="切到其他窗口时自动收起，热键唤回">
            <input id="settingHideOnBlur" type="checkbox" ${state.hideOnBlur ? "checked" : ""}> <span>失焦时自动隐藏窗口</span>
          </label>
          <label class="checkline rule-toggle setting-toggle" title="GGDesk 始终显示在其他窗口之上">
            <input id="settingAlwaysOnTop" type="checkbox" ${state.alwaysOnTop ? "checked" : ""}> <span>窗口置顶</span>
          </label>
          <label>关闭按钮行为
            <select id="settingCloseAction">
              <option value="exit" ${state.closeAction === "exit" ? "selected" : ""}>退出程序</option>
              <option value="hide" ${state.closeAction === "hide" ? "selected" : ""}>隐藏到后台（热键唤回）</option>
            </select>
          </label>
          <label>全局热键
            <input id="settingHotkey" value="${esc(state.settings?.settings?.hotkey || "Ctrl+Alt+G")}" placeholder="Ctrl+Alt+G" autocomplete="off" spellcheck="false">
            <small class="field-hint">在任何程序里按下即可唤出 GGDesk。格式如 Ctrl+Alt+G、Ctrl+Shift+F1，改完回车生效。</small>
          </label>
        </div>
      </div>
      <div class="panel">
        <div class="panel-heading"><span class="panel-icon"><i data-lucide="tag"></i></span><div><h2>分类管理</h2><p>用分类把常用工具分成清晰的工作区。</p></div></div>
        <div class="stack">
          <label>选择分类
            <select id="categoryManage">${options(categories, categories[0] || "默认")}</select>
          </label>
          <div class="button-row">
            <button class="ghost compact" data-category-move="-1" title="上移"><i data-lucide="chevron-up"></i><span>上移</span></button>
            <button class="ghost compact" data-category-move="1" title="下移"><i data-lucide="chevron-down"></i><span>下移</span></button>
          </div>
          <input id="categoryName" maxlength="40" placeholder="输入分类名称">
          <div class="button-row">
            <button class="primary" id="createCategory"><i data-lucide="plus"></i><span>新增</span></button>
            <button class="ghost" id="renameCategory"><i data-lucide="pencil"></i><span>重命名</span></button>
            <button class="danger" id="deleteCategory"><i data-lucide="trash-2"></i><span>删除</span></button>
          </div>
        </div>
      </div>
    </section>
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="sparkles"></i></span><div><h2>智能整理</h2><p>根据名称和目标路径为快捷方式匹配合适的分类。</p></div><button class="primary" id="autoClassify"><i data-lucide="sparkles"></i><span>一键智能分类</span></button></div>
      <input id="tableFilter" class="table-filter" value="${esc(state.tableQuery)}" placeholder="过滤：名称 / 分类 / 路径" autocomplete="off" spellcheck="false">
      <div id="shortcutTableBody">${shortcutTable(categories)}</div>
    </section>
  `;
}

function shortcutTable(categories) {
  const keyword = state.tableQuery.trim().toLowerCase();
  const visible = keyword
    ? state.shortcuts.filter((item) =>
        `${item.name}\n${item.category || ""}\n${item.exePath || ""}\n${item.lnkPath || ""}`.toLowerCase().includes(keyword))
    : state.shortcuts;
  const rows = visible.map((item) => `
    <tr class="${state.rowSelection.has(Number(item.id)) ? "is-selected" : ""}">
      <td class="cell-select"><input type="checkbox" class="row-select" data-id="${item.id}" ${state.rowSelection.has(Number(item.id)) ? "checked" : ""} aria-label="选择 ${esc(item.name)}"></td>
      <td>${esc(item.name)}</td>
      <td><select class="row-category" data-id="${item.id}">${options(categories, item.category || "默认")}</select></td>
      <td>${esc(sourceLabel(item.sourceType))}</td>
      <td>${item.runCount}</td>
      <td class="path-cell" title="${esc(item.exePath || item.lnkPath)}">${esc(item.exePath || item.lnkPath)}</td>
      <td class="cell-action"><button class="danger compact" data-action="delete" data-id="${item.id}">移除</button></td>
    </tr>
  `).join("");
  const selectedCount = state.rowSelection.size;
  return `
    <div class="batch-bar" ${visible.length ? "" : "hidden"}>
      <label class="checkline"><input type="checkbox" id="selectAllRows" ${visible.length && visible.every((item) => state.rowSelection.has(Number(item.id))) ? "checked" : ""}> <span>全选</span></label>
      <span class="batch-count">已选 ${selectedCount} 项</span>
      <select id="batchCategory" ${selectedCount ? "" : "disabled"}><option value="">移动到分类…</option>${options(categories, "")}</select>
      <button class="ghost compact" id="batchMove" ${selectedCount ? "" : "disabled"}><i data-lucide="folder-input"></i><span>应用移动</span></button>
      <button class="danger compact" id="batchDelete" ${selectedCount ? "" : "disabled"}><i data-lucide="trash-2"></i><span>批量移除</span></button>
    </div>
    ${table(["", "名称", "分类", "来源", "次数", "路径", "操作"], rows || `<tr><td colspan="7" class="table-empty">${keyword ? "没有匹配的快捷方式" : "暂无快捷方式"}</td></tr>`)}
  `;
}

function scanView() {
  const selected = selectedScanCount();
  return `
    ${header("扫描程序", "发现应用后，选择要放入快捷页的项目。")}
    <section class="panel scan-panel">
      <div class="scan-toolbar">
        <label class="field-grow">扫描目录
          <input id="scanPath" value="${esc(state.settings?.settings?.last_scan_path || "")}" placeholder="例如 D:\\Win\\JetBrains">
        </label>
        <label class="checkline scan-option"><input id="scanStartMenu" type="checkbox" ${state.includeStartMenu ? "checked" : ""}> <span>开始菜单</span></label>
        <label class="checkline scan-option"><input id="scanUWP" type="checkbox" ${state.includeUWP ? "checked" : ""}> <span>应用商店</span></label>
        <button class="primary" id="scanButton" ${state.busy ? "disabled" : ""}><i data-lucide="scan-search"></i><span>${state.busy ? "扫描中" : "开始扫描"}</span></button>
      </div>
      ${state.busy ? `<div class="scan-progress" id="scanProgress">
        <span class="scan-progress-text" id="scanProgressText">${esc(scanProgressLabel(state.scanProgress))}</span>
        <button class="ghost compact" id="stopScan" ${state.scanStopping ? "disabled" : ""}>${state.scanStopping ? "停止中" : "停止"}</button>
      </div>` : ""}
      <div class="scan-results-heading">
        <div><h2>发现结果</h2><span id="scanResultCount" aria-live="polite">${state.scanResults.length ? `已选择 ${selected} / ${state.scanResults.length}` : "扫描结果会显示在这里"}</span></div>
        <div class="scan-result-actions">
          <button class="ghost compact" data-scan-select-all ${state.scanResults.length ? "" : "disabled"}><i data-lucide="check-circle-2"></i><span>全选新增</span></button>
          <button class="ghost compact" data-scan-clear ${state.scanResults.length ? "" : "disabled"}><i data-lucide="x"></i><span>清空</span></button>
        </div>
      </div>
      <div id="scanResultsBody">${scanTable()}</div>
      <div class="scan-footer-actions">
        <button class="ghost" id="addScanButton" ${selected ? "" : "disabled"}><i data-lucide="layout-grid"></i><span>加入快捷页</span></button>
        <button class="primary" id="generateButton" ${selected ? "" : "disabled"}><i data-lucide="file-output"></i><span>生成快捷方式</span></button>
      </div>
    </section>
  `;
}

function scanTable() {
  if (!state.scanResults.length) {
    if (state.busy) {
      return `<div class="scan-list scan-list-empty">
        <div class="empty empty-scan">
          <div class="empty-symbol"><i data-lucide="scan-search"></i></div>
          <strong>正在扫描…</strong>
          <span>大目录需要一点时间，扫描完成后结果会一次性列出，随时可以点「停止」。</span>
        </div>
      </div>`;
    }
    return `<div class="scan-list scan-list-empty">
      <div class="empty empty-scan">
        <div class="empty-symbol"><i data-lucide="scan-search"></i></div>
        <strong>还没有扫描结果</strong>
        <span>勾选「开始菜单」或「应用商店」，或填写一个目录，再点右上角「开始扫描」。</span>
      </div>
    </div>`;
  }
  return `<div class="scan-list" role="list" aria-label="扫描发现结果">
    ${state.scanResults.map((item, index) => `
      <article class="scan-result-item ${item.selected ? "is-selected" : ""}" role="listitem">
        <label class="scan-check" title="选择 ${esc(item.name)}">
          <input type="checkbox" data-scan-index="${index}" ${item.selected ? "checked" : ""} aria-label="选择 ${esc(item.name)}">
          <span class="checkmark"><i data-lucide="check"></i></span>
        </label>
        <div class="scan-result-icon ${toneFor(item.category)}">${initials(item.name)}</div>
        <div class="scan-result-copy">
          <strong>${esc(item.name)}</strong>
          <div class="scan-result-meta">
            <span class="scan-result-path" title="${esc(scanPathLabel(item))}">${esc(scanPathLabel(item))}</span>
            ${(item.allExes?.length || 0) > 1 ? `<button type="button" class="scan-candidate-trigger" data-scan-candidates="${index}" title="共 ${item.allExes.length} 个候选，点击切换主程序">${item.allExes.length} 个候选</button>` : ""}
          </div>
        </div>
        <span class="scan-result-category">${esc(item.category || "默认")}</span>
        <span class="scan-result-source">${esc(sourceLabel(item.sourceType))}</span>
        ${status(item.status)}
      </article>
    `).join("")}
  </div>`;
}

function outputView() {
  return `
    ${header("生成路径", "设置 .lnk 输出目录，并预览当前目录已有快捷方式。")}
    <section class="panel">
      <div class="scan-controls">
        <label class="search">输出目录
          <input id="outputPathInput" value="${esc(state.outputPath)}" placeholder="留空则使用桌面 MyTestShortcuts">
        </label>
        <button class="ghost" id="outputResolve"><i data-lucide="folder-open"></i><span>使用默认路径</span></button>
        <button class="ghost" id="outputPreviewBtn"><i data-lucide="refresh-cw"></i><span>刷新预览</span></button>
        <button class="primary" id="outputSave"><i data-lucide="check"></i><span>保存</span></button>
      </div>
      ${outputPreviewMarkup()}
    </section>
  `;
}

function outputPreviewMarkup() {
  if (!state.outputPreview.length) {
    return `<div class="empty empty-scan">
      <div class="empty-symbol"><i data-lucide="file-output"></i></div>
      <strong>暂无预览</strong>
      <span>设置输出目录后点「刷新预览」，当前目录已有的 .lnk 会列在这里。</span>
    </div>`;
  }
  return `
    <div class="output-list-heading"><h2>已有快捷方式</h2><span>共 ${state.outputPreview.length} 个</span></div>
    <div class="output-list" role="list" aria-label="输出目录预览">
      ${state.outputPreview.map((item) => `
        <article class="output-item" role="listitem">
          <div class="scan-result-icon tone-default"><i data-lucide="file-output"></i></div>
          <div class="scan-result-copy">
            <strong>${esc(item.name)}</strong>
            <span class="scan-result-path" title="${esc(item.target)}">${esc(item.target)}</span>
          </div>
          <button class="ghost compact" data-copy="${esc(item.path)}" title="复制文件路径"><i data-lucide="copy"></i><span>复制路径</span></button>
        </article>
      `).join("")}
    </div>
  `;
}

function dedupView() {
  return `
    ${header("清理去重", "分析重复快捷方式，默认保留得分最高的一项。")}
    <section class="panel">
      <div class="scan-controls">
        <label class="field-grow">相似度阈值
          <span class="range-line"><input id="dedupThreshold" type="range" min="0.1" max="1" step="0.05" value="${state.dedupThreshold}"><output id="dedupThresholdValue">${state.dedupThreshold}</output></span>
        </label>
        <button class="primary" id="dedupAnalyze" ${state.dedupBusy ? "disabled" : ""}><i data-lucide="copy-check"></i><span>${state.dedupBusy ? "分析中…" : "开始分析"}</span></button>
        <button class="danger" id="dedupClean" disabled><i data-lucide="trash-2"></i><span>清理勾选项</span></button>
      </div>
      ${state.dedupGroups.length ? dedupGroupsMarkup() : dedupEmpty()}
    </section>
  `;
}

function dedupGroupsMarkup() {
  const suggested = dedupSuggestedCount();
  const groups = state.dedupGroups.map((group) => {
    const collapseKey = `${group.reason}|${group.key}`;
    const collapsed = state.dedupCollapsed.has(collapseKey);
    return `
    <section class="dedup-group ${collapsed ? "is-collapsed" : ""}">
      <button type="button" class="dedup-group-head" data-dedup-collapse="${esc(collapseKey)}" aria-expanded="${!collapsed}" title="${collapsed ? "展开" : "折叠"}该组">
        <span class="dedup-group-chevron"><i data-lucide="${collapsed ? "chevron-right" : "chevron-down"}"></i></span>
        <span class="dedup-group-title">
          <strong>${esc(group.reason)}</strong>
          <span title="${esc(group.key)}">${esc(group.key)}</span>
        </span>
        <span class="dedup-group-count">${group.items.length} 项 · 建议清理 ${group.items.filter((item) => !item.keep).length} 项</span>
      </button>
      <div class="dedup-items">
        ${group.items.map((item) => `
          <div class="dedup-item ${item.keep ? "is-keep" : "is-remove"}">
            <label class="scan-check" title="勾选后点击「清理勾选项」移除">
              <input class="dedup-del" data-id="${item.id}" type="checkbox" ${item.keep ? "" : "checked"} aria-label="清理 ${esc(item.name)}">
              <span class="checkmark"><i data-lucide="check"></i></span>
            </label>
            <div class="dedup-item-copy">
              <strong>${esc(item.name)}</strong>
              <span class="dedup-item-path" title="${esc(item.exePath || item.lnkPath)}">${esc(item.exePath || item.lnkPath)}</span>
            </div>
            <span class="dedup-item-meta">${esc(sourceLabel(item.sourceType))} · ${item.runCount} 次</span>
            <span class="dedup-suggest ${item.keep ? "keep" : "remove"}">${item.keep ? "建议保留" : "建议清理"}</span>
          </div>
        `).join("")}
      </div>
    </section>
  `;}).join("");
  return `
    <div class="dedup-summary" aria-live="polite">
      <span>发现 <strong>${state.dedupGroups.length}</strong> 组重复，建议清理 <strong>${suggested}</strong> 项，已勾选 <strong id="dedupCheckedCount">0</strong> 项</span>
      <span class="dedup-preset-actions">
        <button class="ghost compact" data-dedup-preset="suggested"><i data-lucide="copy-check"></i><span>按建议勾选</span></button>
        <button class="ghost compact" data-dedup-preset="none"><i data-lucide="x"></i><span>全不选</span></button>
      </span>
    </div>
    ${groups}
  `;
}

function dedupEmpty() {
  return `<div class="empty empty-scan">
    <div class="empty-symbol"><i data-lucide="copy-check"></i></div>
    <strong>尚未分析</strong>
    <span>调整相似度阈值后点「开始分析」，重复项会按组分块列出。</span>
  </div>`;
}

function dedupSuggestedCount() {
  return state.dedupGroups.reduce((total, group) => total + group.items.filter((item) => !item.keep).length, 0);
}

function findDedupItem(id) {
  return state.dedupGroups.flatMap((group) => group.items).find((item) => Number(item.id) === id);
}

// 勾选状态只落在 DOM 上，这里同步行高亮和底部计数，不整页重绘。
function syncDedupRow(row) {
  const box = row?.querySelector(".dedup-del");
  if (!row || !box) return;
  row.classList.toggle("is-remove", box.checked);
  row.classList.toggle("is-keep", !box.checked);
  const count = document.querySelector("#dedupCheckedCount");
  if (count) count.textContent = String(document.querySelectorAll(".dedup-del:checked").length);
  const clean = document.querySelector("#dedupClean");
  if (clean) clean.disabled = !document.querySelectorAll(".dedup-del:checked").length;
}

function rulesView() {
  const bundle = state.settings || { rules: {}, lists: {} };
  return `
    ${header("扫描规则", "配置扫描过滤项和规则列表。")}
    <section class="settings-grid">
      ${ruleSwitch("enable_blacklist", "启用黑名单", "扫描时跳过黑名单中的文件名。", "shield-check")}
      ${ruleSwitch("enable_ignored_dirs", "忽略目录", "跳过依赖、缓存等干扰目录。", "folder-open")}
      ${ruleSwitch("enable_size_filter", "文件大小过滤", "跳过体积异常的可执行文件。", "hard-drive")}
      ${ruleSwitch("enable_deduplication", "扫描时去重", "同一程序只保留一个入口。", "copy-check")}
      ${ruleSwitch("enable_bad_path", "排除低质量路径", "过滤卸载器、临时目录等低价值目标。", "alert-triangle")}
      ${ruleSwitch("enable_smart_root", "智能根目录识别", "从深层路径中识别程序真正的主程序。", "scan-search")}
      ${ruleSwitch("enable_prog_filter", "过滤编程运行时", "跳过 python、node、java 等解释器本体。", "monitor")}
    </section>
    <section class="settings-grid">
      ${listEditor("blocklist", "文件黑名单", "shield-check", bundle.lists?.blocklist)}
      ${listEditor("ignored_dirs", "忽略目录", "folder-open", bundle.lists?.ignored_dirs)}
      ${listEditor("prog_runtimes", "运行时程序", "monitor", bundle.lists?.prog_runtimes)}
      ${listEditor("bad_path_keywords", "低质量路径关键词", "alert-triangle", bundle.lists?.bad_path_keywords)}
    </section>
    <button class="primary" id="saveRules"><i data-lucide="check"></i><span>保存规则</span></button>
  `;
}

function dataView() {
  const total = state.overview?.total ?? 0;
  const categoryCount = Math.max(0, (state.overview?.categories?.length ?? 1) - 1);
  return `
    ${header("数据管理", "备份、维护、迁移和查看当前数据位置。")}
    <section class="panel data-panel">
      <dl>
        <dt>快捷方式</dt><dd class="data-strong">${total} 项 · ${categoryCount} 个分类</dd>
        <dt>项目目录</dt><dd class="data-path">${esc(state.settings?.paths?.projectRoot || "")}${copyButton(state.settings?.paths?.projectRoot)}</dd>
        <dt>数据库</dt><dd class="data-path">${esc(state.overview?.dbPath || state.settings?.paths?.userDB || "")}${copyButton(state.overview?.dbPath || state.settings?.paths?.userDB || "")}</dd>
        <dt>配置文件</dt><dd class="data-path">${esc(state.settings?.paths?.configFile || "")}${copyButton(state.settings?.paths?.configFile)}</dd>
        <dt>输出目录</dt><dd class="data-path">${esc(state.settings?.settings?.output_path || "桌面 MyTestShortcuts")}${copyButton(state.settings?.settings?.output_path)}</dd>
      </dl>
      <div class="button-row">
        <button class="ghost" id="refreshData"><i data-lucide="refresh-cw"></i><span>刷新数据</span></button>
        <button class="primary" id="backupData"><i data-lucide="hard-drive"></i><span>备份数据库</span></button>
        <button class="ghost" id="exportData"><i data-lucide="file-output"></i><span>导出数据</span></button>
        <button class="ghost" id="importData"><i data-lucide="folder-input"></i><span>导入数据</span></button>
        <button class="danger" id="resetData"><i data-lucide="trash-2"></i><span>重置数据库</span></button>
      </div>
    </section>
    ${brokenSection()}
    ${backupSection()}
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="shield-check"></i></span><div><h2>维护</h2><p>整理数据库文件、检测失效条目、找回跑丢的窗口。</p></div></div>
      <div class="button-row">
        <button class="ghost" id="vacuumDB"><i data-lucide="database"></i><span>整理数据库</span></button>
        <button class="ghost" id="checkBroken"><i data-lucide="scan-search"></i><span>检测失效条目</span></button>
        <button class="ghost" id="resetWindowPos"><i data-lucide="maximize-2"></i><span>重置窗口位置</span></button>
        <button class="ghost" id="openLogsDir"><i data-lucide="folder-open"></i><span>打开日志目录</span></button>
      </div>
    </section>
  `;
}

function brokenSection() {
  const broken = state.broken;
  return `
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="alert-triangle"></i></span><div><h2>失效条目</h2><p>${broken ? `检测完成：${broken.total} 项的目标文件已不存在。` : "目标文件被移动或卸载后，条目会启动失败。检测后可一键清理（可撤销）。"}</p></div>
      ${broken && broken.total
        ? `<button class="danger compact" id="cleanBroken"><i data-lucide="trash-2"></i><span>清理 ${broken.total} 项</span></button>`
        : broken ? "" : `<button class="ghost compact" id="checkBroken"><i data-lucide="scan-search"></i><span>开始检测</span></button>`}
    </div>
      ${broken && broken.total ? `<div class="backup-list" role="list">
        ${broken.items.map((item) => `
          <div class="backup-item" role="listitem">
            <span class="backup-name" title="${esc(item.name)}">${esc(item.name)}</span>
            <span class="backup-meta" title="${esc(item.exePath || item.lnkPath)}">${esc(item.exePath || item.lnkPath || "无目标")}</span>
          </div>
        `).join("")}
      </div>` : ""}
    </section>
  `;
}

function backupSection() {
  const backups = state.backups || [];
  return `
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="hard-drive"></i></span><div><h2>备份管理</h2><p>${backups.length ? `共 ${backups.length} 份备份，自动清理只保留最近 10 份。` : "还没有备份文件。"}</p></div>
      <button class="ghost compact" id="openBackupsDir"><i data-lucide="folder-open"></i><span>打开目录</span></button>
      <button class="ghost compact" id="cleanBackups" ${backups.length > 10 ? "" : "disabled"}><i data-lucide="trash-2"></i><span>清理旧备份</span></button>
    </div>
      ${backups.length ? `<div class="backup-list" role="list">
        ${backups.map((file, index) => `
          <div class="backup-item" role="listitem">
            <span class="backup-name" title="${esc(file.path)}">${esc(file.name)}</span>
            <span class="backup-meta">${formatSize(file.size)} · ${esc(file.modified)}</span>
            ${index === 0 ? `<span class="backup-latest">最新</span>` : `<button type="button" class="ghost compact" data-restore-backup="${esc(file.path)}" title="用这份备份覆盖当前数据库">恢复</button>`}
          </div>
        `).join("")}
      </div>` : ""}
    </section>
  `;
}

function aboutView() {
  const total = state.overview?.total ?? 0;
  return `
    ${header("关于", "GGDesk Go 长期维护版。")}
    <section class="panel about-panel">
      <div class="about-hero">
        <div class="about-logo">G</div>
        <div class="about-hero-copy">
          <div class="about-name">GGDesk Go</div>
          <div class="about-tag">以快捷启动为中心的 Windows 工具</div>
        </div>
        <span class="about-version">v${esc(state.overview?.version || "1.0.0")}</span>
      </div>
      <div class="about-grid">
        <div class="about-item"><div class="about-key">运行时</div><div class="about-val">Go + Wails v2 · WebView2</div></div>
        <div class="about-item"><div class="about-key">数据规模</div><div class="about-val">${total} 个快捷方式 · ${Math.max(0, (state.overview?.categories?.length ?? 1) - 1)} 个分类</div></div>
        <div class="about-item"><div class="about-key">数据库</div><div class="about-val about-path">${esc(state.overview?.dbPath || "")}</div></div>
        <div class="about-item"><div class="about-key">配置文件</div><div class="about-val about-path">${esc(state.settings?.paths?.configFile || "")}</div></div>
      </div>
      <div class="button-row about-actions">
        <button class="ghost" id="quitApp"><i data-lucide="power"></i><span>退出程序</span></button>
      </div>
    </section>
  `;
}

function errorView(message) {
  return `
    ${header("启动失败", "前端已渲染，但后端数据加载失败。")}
    <section class="panel">
      <h2>错误信息</h2>
      <pre class="error-box">${esc(message)}</pre>
      <button class="primary" id="refreshData">重试</button>
    </section>
  `;
}

async function handleClick(event) {
  if (event.button !== 0) return;

  const contextCategory = event.target.closest("[data-context-category]");
  if (contextCategory) {
    const menu = document.querySelector("#shortcutMenu");
    const id = Number(menu?.dataset.id);
    const category = contextCategory.dataset.contextCategory;
    closeShortcutMenu();
    if (id && category) {
      try {
        await runShortcutAction("move", id, category);
      } catch (error) {
        showToast(readableError(error), "error");
      }
    }
    return;
  }

  const contextAction = event.target.closest("[data-context-action]");
  if (contextAction) {
    const menu = document.querySelector("#shortcutMenu");
    const id = Number(menu?.dataset.id);
    const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === id);
    const action = contextAction.dataset.contextAction;
    if (action === "category-list" && item) {
      renderShortcutCategoryMenu(menu, item);
      return;
    }
    if (action === "menu-back" && item) {
      renderShortcutMainMenu(menu, item);
      return;
    }
    closeShortcutMenu();
    if (id) {
      try {
        await runShortcutAction(action, id);
      } catch (error) {
        showToast(readableError(error), "error");
      }
    }
    return;
  }

  closeShortcutMenu();

  const toastAction = event.target.closest("[data-toast-action]");
  if (toastAction) {
    const action = state.toastAction;
    state.toast = "";
    state.toastAction = null;
    renderToast();
    if (action?.run) {
      try {
        await action.run();
      } catch (error) {
        showToast(readableError(error), "error");
      }
    }
    return;
  }

  const copyButton = event.target.closest("[data-copy]");
  if (copyButton) {
    try {
      const copied = await ClipboardSetText(copyButton.dataset.copy);
      showToast(copied ? "路径已复制" : "写入剪贴板失败", copied ? "success" : "error");
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const dedupPreset = event.target.closest("[data-dedup-preset]");
  if (dedupPreset) {
    const followSuggestion = dedupPreset.dataset.dedupPreset !== "none";
    document.querySelectorAll(".dedup-del").forEach((box) => {
      const item = findDedupItem(Number(box.dataset.id));
      box.checked = followSuggestion ? !item?.keep : false;
      syncDedupRow(box.closest(".dedup-item"));
    });
    return;
  }

  const dedupCollapse = event.target.closest("[data-dedup-collapse]");
  if (dedupCollapse) {
    const key = dedupCollapse.dataset.dedupCollapse;
    const group = dedupCollapse.closest(".dedup-group");
    const collapsed = !state.dedupCollapsed.has(key);
    if (collapsed) state.dedupCollapsed.add(key);
    else state.dedupCollapsed.delete(key);
    group?.classList.toggle("is-collapsed", collapsed);
    return;
  }

  const categoryMove = event.target.closest("[data-category-move]");
  if (categoryMove) {
    const select = document.querySelector("#categoryManage");
    const name = select?.value || "";
    if (!name) return;
    try {
      await MoveCategory(name, Number(categoryMove.dataset.categoryMove) || 0);
      await refreshAll();
      showToast(`已${Number(categoryMove.dataset.categoryMove) === -1 ? "上移" : "下移"}“${name}”`);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const historyChip = event.target.closest("[data-search-history]");
  if (historyChip) {
    state.query = historyChip.dataset.searchHistory;
    state.activeIndex = 0;
    try {
      await loadShortcuts();
    } catch (error) {
      showToast(readableError(error), "error");
    }
    render();
    focusSearchEnd();
    return;
  }

  if (event.target.closest("#clearSearchHistory")) {
    state.searchHistory = [];
    try {
      localStorage.removeItem(searchHistoryKey);
    } catch (_) { /* 忽略 */ }
    render();
    return;
  }

  const restoreButton = event.target.closest("[data-restore-backup]");
  if (restoreButton) {
    try {
      await restoreBackup(restoreButton.dataset.restoreBackup);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const scanBlock = event.target.closest("[data-scan-block]");
  if (scanBlock) {
    try {
      await AppendListValue(scanBlock.dataset.scanBlock, scanBlock.dataset.scanBlockValue);
      await loadSettings();
      showToast(`已加入${scanBlock.dataset.scanBlock === "blocklist" ? "文件黑名单" : "忽略目录"}，下次扫描生效`);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const windowButton = event.target.closest("[data-window]");
  if (windowButton) {
    if (windowButton.dataset.window === "min") return WindowMinimise();
    if (windowButton.dataset.window === "max") return WindowToggleMaximise();
    if (windowButton.dataset.window === "close") {
      // 关闭行为可配置：退出，或隐藏到后台等热键唤回。
      if (state.closeAction === "hide") return WindowHide();
      return Quit();
    }
  }

  const mainView = event.target.closest("[data-view]");
  if (mainView) {
    try {
      await setView(mainView.dataset.view);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const settingsViewButton = event.target.closest("[data-settings-view]");
  if (settingsViewButton) {
    try {
      await setView(settingsViewButton.dataset.settingsView);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const categoryChip = event.target.closest("[data-category-filter]");
  if (categoryChip) {
    state.selectedCategory = categoryChip.dataset.categoryFilter;
    state.activeIndex = 0;
    try {
      await loadShortcuts();
    } catch (error) {
      showToast(readableError(error), "error");
    }
    render();
    focusSearchEnd();
    return;
  }

  const result = event.target.closest(".launcher-result");
  if (result && !event.target.closest("[data-action]")) {
    await runShortcutAction("launch", Number(result.dataset.id));
    return;
  }

  const action = event.target.closest("[data-action]");
  if (action) {
    try {
      await runShortcutAction(action.dataset.action, Number(action.dataset.id));
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const candidateTrigger = event.target.closest("[data-scan-candidates]");
  if (candidateTrigger) {
    await pickScanCandidate(Number(candidateTrigger.dataset.scanCandidates));
    return;
  }

  const scanSelectionAction = event.target.closest("[data-scan-select-all], [data-scan-clear]");
  if (scanSelectionAction) {
    if (scanSelectionAction.hasAttribute("data-scan-select-all")) {
      state.scanResults.forEach((item) => {
        if (item.status === "新增") item.selected = true;
      });
    } else {
      state.scanResults = [];
    }
    render();
    return;
  }

  const id = event.target.closest("[id]")?.id || event.target.id;
  try {
    if (id === "toggleTheme") {
      await toggleTheme();
    } else if (id === "clearSearch") {
      state.query = "";
      state.activeIndex = 0;
      await loadShortcuts();
      focusSearchEnd();
    } else if (id === "resetFilters") {
      state.query = "";
      state.selectedCategory = "全部";
      state.activeIndex = 0;
      await loadShortcuts();
      focusSearchEnd();
    } else if (id === "scanButton") await runScan();
    else if (id === "stopScan") await stopScan();
    else if (id === "addScanButton") await addScanResults();
    else if (id === "generateButton") await generateShortcuts();
    else if (id === "createCategory") await createCategory();
    else if (id === "renameCategory") await renameCategory();
    else if (id === "deleteCategory") await deleteCategoryAction();
    else if (id === "autoClassify") await autoClassify();
    else if (id === "outputResolve") await resolveOutput();
    else if (id === "outputSave") await saveOutput();
    else if (id === "outputPreviewBtn") await loadOutputPreview(true);
    else if (id === "dedupAnalyze") await analyzeDuplicates();
    else if (id === "dedupClean") await cleanDuplicates();
    else if (id === "saveRules") await saveRules();
    else if (id === "refreshData") await refreshAll();
    else if (id === "backupData") await backupData();
    else if (id === "exportData") await exportData();
    else if (id === "importData") await importData();
    else if (id === "quitApp") await Quit();
    else if (id === "resetData") await resetData();
    else if (id === "vacuumDB") await vacuumDB();
    else if (id === "checkBroken") await checkBroken();
    else if (id === "cleanBroken") await cleanBroken();
    else if (id === "openBackupsDir") await OpenBackupsDir();
    else if (id === "cleanBackups") await cleanBackups();
    else if (id === "resetWindowPos") await resetWindowPos();
    else if (id === "openLogsDir") await OpenLogsDir();
    else if (id === "batchMove") await batchMoveSelected();
    else if (id === "batchDelete") await batchDeleteSelected();
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

async function setView(view) {
  // 切换视图必须立即生效：先切换 state.view 并重绘界面，
  // 再在后台刷新该视图所需的数据。这样即使后端取数报错或卡住，
  // 界面也一定会切过去，绝不会出现"点了没反应"。
  state.view = view || "quick";
  renderShell();

  try {
    if (state.view === "quick") {
      await loadShortcuts();
    } else if (state.view === "output") {
      await loadOutputPreview(false);
    } else if (state.view === "data") {
      state.broken = null;
      await Promise.all([loadOverview(), loadSettings(), loadBackups()]);
    }
    state.error = "";
  } catch (error) {
    state.error = readableError(error);
  }
  render();
}

async function loadBackups() {
  try {
    state.backups = await ListBackups() || [];
  } catch (_) {
    state.backups = [];
  }
}

async function handleChange(event) {
  const target = event.target;
  if (target.id === "sortBy" || target.id === "settingSort") {
    state.sortBy = target.value;
    state.activeIndex = 0;
    await persistSetting("launcher_sort_by", target.value);
    await loadShortcuts();
    render();
  } else if (target.id === "settingHotkey") {
    await saveHotkey(target);
  } else if (target.dataset.scanIndex !== undefined) {
    const item = state.scanResults[Number(target.dataset.scanIndex)];
    if (item) item.selected = target.checked;
    render();
  } else if (target.id === "scanStartMenu") {
    state.includeStartMenu = target.checked;
  } else if (target.classList.contains("row-select")) {
    const id = Number(target.dataset.id);
    if (target.checked) state.rowSelection.add(id);
    else state.rowSelection.delete(id);
    target.closest("tr")?.classList.toggle("is-selected", target.checked);
    syncBatchBar();
  } else if (target.id === "selectAllRows") {
    const keyword = state.tableQuery.trim().toLowerCase();
    const visible = state.shortcuts.filter((item) => !keyword ||
      `${item.name}\n${item.category || ""}\n${item.exePath || ""}\n${item.lnkPath || ""}`.toLowerCase().includes(keyword));
    if (target.checked) visible.forEach((item) => state.rowSelection.add(Number(item.id)));
    else state.rowSelection.clear();
    const body = document.querySelector("#shortcutTableBody");
    if (body) {
      body.innerHTML = shortcutTable(state.categories.filter((item) => item !== "全部"));
      drawActionIcons();
    }
  } else if (target.classList.contains("dedup-del")) {
    syncDedupRow(target.closest(".dedup-item"));
  } else if (target.dataset.rule !== undefined) {
    // 只更新开关旁的状态文字，避免整体重绘丢失未保存的列表编辑内容。
    const statusText = target.closest(".checkline")?.querySelector("span");
    if (statusText) statusText.textContent = target.checked ? "已启用" : "已停用";
  } else if (target.classList.contains("row-category")) {
    await UpdateShortcutCategory(Number(target.dataset.id), target.value);
    await refreshAll();
    showToast("分类已更新");
  } else if (target.id === "settingTheme") {
    state.themeSetting = ["light", "dark", "system"].includes(target.value) ? target.value : "light";
    applyTheme(resolveTheme(state.themeSetting));
    renderShell();
    await persistSetting("theme", state.themeSetting);
    showToast(state.themeSetting === "system" ? "外观将跟随系统" : "外观已更新");
  } else if (target.id === "settingHideOnBlur") {
    state.hideOnBlur = target.checked;
    await persistSetting("hide_on_blur", state.hideOnBlur ? "true" : "false");
    showToast(state.hideOnBlur ? "失焦自动隐藏已开启" : "失焦自动隐藏已关闭");
  } else if (target.id === "settingAlwaysOnTop") {
    state.alwaysOnTop = target.checked;
    await SetAlwaysOnTop(state.alwaysOnTop);
    showToast(state.alwaysOnTop ? "窗口已置顶" : "已取消置顶");
  } else if (target.id === "settingAutostart") {
    try {
      await SetAutoStart(target.checked);
      state.autostart = target.checked;
      showToast(target.checked ? "已开启开机自启" : "已关闭开机自启");
    } catch (error) {
      target.checked = state.autostart;
      showToast(readableError(error), "error");
    }
  } else if (target.id === "settingStartMode") {
    const minimized = target.value === "minimized";
    await persistSetting("start_minimized", minimized ? "true" : "false");
    showToast(minimized ? "下次启动将在后台待命" : "下次启动将显示主窗口");
  } else if (target.id === "settingCloseAction") {
    state.closeAction = target.value === "hide" ? "hide" : "exit";
    await persistSetting("close_action", state.closeAction);
    showToast(state.closeAction === "hide" ? "关闭按钮将隐藏到后台" : "关闭按钮将退出程序");
  }
}

async function handleInput(event) {
  if (event.target.id === "searchBox") {
    state.query = event.target.value;
    state.activeIndex = 0;
    try {
      await loadShortcuts({ preserveLayout: true });
    } catch (error) {
      showToast(readableError(error), "error");
    }
    focusSearchEnd();
  } else if (event.target.id === "tableFilter") {
    // 只重绘表格容器，保住输入框焦点和光标位置。
    state.tableQuery = event.target.value;
    const body = document.querySelector("#shortcutTableBody");
    if (body) {
      body.innerHTML = shortcutTable(state.categories.filter((item) => item !== "全部"));
      drawActionIcons();
    }
  } else if (event.target.id === "dedupThreshold") {
    state.dedupThreshold = Number(event.target.value) || 0.6;
    const output = document.querySelector("#dedupThresholdValue");
    if (output) output.value = state.dedupThreshold;
  } else if (event.target.id === "settingIconSize") {
    state.iconSize = Math.max(36, Math.min(64, Number(event.target.value) || 48));
    applyLauncherSize();
    const output = document.querySelector("#iconSizeValue");
    if (output) output.value = `${state.iconSize}px`;
    if (state.settings?.settings) {
      state.settings.settings.launcher_icon_size = String(state.iconSize);
      await SaveSettingsBundle(state.settings);
    }
  }
}

// ---------- 网格拖拽（排序 / 移动分类）与文件拖放入库 ----------

function handleDragStart(event) {
  const result = event.target.closest(".launcher-result");
  if (!result || state.view !== "quick") return;
  state.dragId = Number(result.dataset.id);
  event.dataTransfer.effectAllowed = "move";
  try {
    event.dataTransfer.setData("text/plain", String(state.dragId));
  } catch (_) {
    // 部分 webview 对 setData 挑剔，失败不影响内部 state 传递。
  }
  result.classList.add("is-dragging");
}

function handleDragOver(event) {
  if (state.dragId == null) return;
  const chip = event.target.closest("[data-category-filter]");
  if (chip) {
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    document.querySelectorAll(".filter-chip.drop-hover").forEach((item) => item.classList.remove("drop-hover"));
    chip.classList.add("drop-hover");
    return;
  }
  if (state.sortBy !== "custom") return; // 排序只在「自定义」方式下可拖。
  const result = event.target.closest(".launcher-result");
  if (result && Number(result.dataset.id) !== state.dragId) {
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    document.querySelectorAll(".launcher-result.drop-before").forEach((item) => item.classList.remove("drop-before"));
    result.classList.add("drop-before");
  }
}

function handleDragLeave(event) {
  const chip = event.target.closest?.("[data-category-filter]");
  if (chip) chip.classList.remove("drop-hover");
  const result = event.target.closest?.(".launcher-result");
  if (result) result.classList.remove("drop-before");
}

async function handleDrop(event) {
  if (state.dragId == null) return;
  const dragId = state.dragId;
  const chip = event.target.closest("[data-category-filter]");
  if (chip && chip.dataset.categoryFilter) {
    event.preventDefault();
    const category = chip.dataset.categoryFilter;
    document.querySelectorAll(".filter-chip.drop-hover").forEach((item) => item.classList.remove("drop-hover"));
    state.dragId = null;
    if (category === "全部") return; // 虚拟筛选标签不是真实分类。
    try {
      await runShortcutAction("move", dragId, category);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }
  if (state.sortBy !== "custom") return;
  const result = event.target.closest(".launcher-result");
  if (result && Number(result.dataset.id) !== state.dragId) {
    event.preventDefault();
    document.querySelectorAll(".launcher-result.drop-before").forEach((item) => item.classList.remove("drop-before"));
    try {
      await ReorderShortcuts(state.dragId, Number(result.dataset.id));
      await loadShortcuts({ preserveLayout: true });
    } catch (error) {
      showToast(readableError(error), "error");
    }
  }
  state.dragId = null;
}

function handleDragEnd() {
  state.dragId = null;
  document.querySelectorAll(".filter-chip.drop-hover").forEach((item) => item.classList.remove("drop-hover"));
  document.querySelectorAll(".launcher-result.drop-before, .launcher-result.is-dragging")
    .forEach((item) => item.classList.remove("drop-before", "is-dragging"));
}

// 拖入 exe/lnk（或文件夹）直接入库，去重后汇报结果。
async function handleFileDrop(_x, _y, paths) {
  if (!Array.isArray(paths) || !paths.length) return;
  try {
    const report = await ImportDroppedFiles(paths);
    if (report.added) await refreshAll();
    showToast(report.added
      ? `已加入 ${report.added} 项${report.skipped ? `，跳过重复 ${report.skipped} 项` : ""}`
      : "没有可加入的新项目（仅支持 exe / lnk）", report.added ? "success" : "error");
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

function handleContextMenu(event) {
  if (event.target.closest("#shortcutMenu")) {
    event.preventDefault();
    return;
  }
  const menu = document.querySelector("#shortcutMenu");

  // 扫描页右键：把干扰项快速加入黑名单/忽略目录，下次扫描生效。
  const scanItem = event.target.closest(".scan-result-item");
  if (scanItem && state.view === "scan") {
    const index = Number([...document.querySelectorAll(".scan-result-item")].indexOf(scanItem));
    const item = state.scanResults[index];
    if (!item || !menu) return;
    event.preventDefault();
    closeShortcutMenu();
    const fileName = baseName(scanPathLabel(item)) || item.name;
    const dirName = baseName(String(scanPathLabel(item)).replace(/[\\/]+$/, "")) || "";
    menu.dataset.id = "";
    menu.dataset.anchorX = String(event.clientX);
    menu.dataset.anchorY = String(event.clientY);
    menu.dataset.mode = "scan";
    menu.innerHTML = `
      <div class="shortcut-menu-name" title="${esc(item.name)}">${esc(item.name)}</div>
      <button type="button" role="menuitem" data-scan-block="blocklist" data-scan-block-value="${esc(fileName)}">
        <span class="shortcut-menu-icon"><i data-lucide="shield-check"></i></span>
        <span>屏蔽文件 “${esc(fileName)}”</span>
        <span></span>
      </button>
      ${dirName ? `
      <button type="button" role="menuitem" data-scan-block="ignored_dirs" data-scan-block-value="${esc(dirName)}">
        <span class="shortcut-menu-icon"><i data-lucide="folder-open"></i></span>
        <span>忽略目录 “${esc(dirName)}”</span>
        <span></span>
      </button>` : ""}
    `;
    showShortcutMenu(menu);
    return;
  }

  // 右键网格空白处：手动添加快捷方式的入口。
  const shell = event.target.closest(".launcher-results, .launcher-shell");
  if (shell && !event.target.closest(".launcher-result") && state.view === "quick") {
    event.preventDefault();
    closeShortcutMenu();
    if (!menu) return;
    menu.dataset.id = "";
    menu.dataset.anchorX = String(event.clientX);
    menu.dataset.anchorY = String(event.clientY);
    menu.dataset.mode = "blank";
    menu.innerHTML = `
      <button type="button" role="menuitem" data-context-action="add-manual">
        <span class="shortcut-menu-icon"><i data-lucide="plus"></i></span>
        <span>添加快捷方式</span>
        <span></span>
      </button>
    `;
    showShortcutMenu(menu);
    return;
  }

  const result = event.target.closest(".launcher-result");
  if (!result || state.view !== "quick") {
    closeShortcutMenu();
    return;
  }

  event.preventDefault();
  closeShortcutMenu();
  result.classList.add("context-open");

  if (!menu) return;
  const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === Number(result.dataset.id));
  if (!item) return;
  menu.dataset.id = result.dataset.id;
  menu.dataset.anchorX = String(event.clientX);
  menu.dataset.anchorY = String(event.clientY);
  renderShortcutMainMenu(menu, item);
}

function renderShortcutMainMenu(menu, item) {
  if (!menu || !item) return;
  const target = shortcutTarget(item);
  const fileTarget = String(item.exePath || item.lnkPath || "").trim();
  const isURL = item.sourceType === "url";
  const canElevate = Boolean(fileTarget) && !isURL;
  menu.dataset.mode = "main";
  menu.innerHTML = `
    <div class="shortcut-menu-name" title="${esc(item.name)}">${esc(item.name)}</div>
    ${contextMenuButton("launch", "play", "启动")}
    ${contextMenuButton("launch-admin", "shield-check", "以管理员身份运行", { disabled: !canElevate, title: canElevate ? "" : isURL ? "网页快捷方式不支持管理员启动" : "此快捷方式不支持管理员启动" })}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("locate", "folder-open", "打开文件位置", { disabled: !fileTarget || isURL, title: isURL ? "网页快捷方式没有文件位置" : "" })}
    ${contextMenuButton("copy-path", "copy", "复制目标路径", { disabled: !target })}
    ${contextMenuButton("pin", item.pinned ? "pin-off" : "pin", item.pinned ? "取消固定" : "固定到最前")}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("category-list", "folder-input", "移动到分类", { trailingIcon: "chevron-right" })}
    ${contextMenuButton("rename", "pencil", "重命名")}
    ${contextMenuButton("edit-target", "file-output", "编辑目标路径", { disabled: !fileTarget })}
    ${contextMenuButton("properties", "info", "属性")}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("delete", "trash-2", "从快捷页移除", { danger: true })}
  `;
  showShortcutMenu(menu);
}

function renderShortcutCategoryMenu(menu, item) {
  if (!menu || !item) return;
  const categories = state.categories.filter((category) => category !== "全部");
  menu.dataset.mode = "categories";
  menu.innerHTML = `
    <div class="shortcut-menu-subhead">
      <button type="button" class="shortcut-menu-back" data-context-action="menu-back" title="返回" aria-label="返回"><i data-lucide="arrow-left"></i></button>
      <span>移动到分类</span>
    </div>
    <div class="shortcut-menu-category-list">
      ${categories.map((category) => `
        <button type="button" role="menuitemradio" aria-checked="${item.category === category}" data-context-category="${esc(category)}">
          <span class="shortcut-menu-icon"><i data-lucide="folder-input"></i></span>
          <span>${esc(category)}</span>
          ${item.category === category ? `<i class="shortcut-menu-check" data-lucide="check"></i>` : `<span></span>`}
        </button>
      `).join("") || `<div class="shortcut-menu-empty">暂无分类</div>`}
    </div>
  `;
  showShortcutMenu(menu);
}

function contextMenuButton(action, icon, label, options = {}) {
  const disabled = options.disabled ? "disabled" : "";
  const danger = options.danger ? " is-danger" : "";
  const title = options.title ? ` title="${esc(options.title)}"` : "";
  const trailing = options.trailingIcon ? `<i class="shortcut-menu-trailing" data-lucide="${options.trailingIcon}"></i>` : `<span></span>`;
  return `
    <button type="button" role="menuitem" class="${danger}" data-context-action="${action}" ${disabled}${title}>
      <span class="shortcut-menu-icon"><i data-lucide="${icon}"></i></span>
      <span>${label}</span>
      ${trailing}
    </button>
  `;
}

function showShortcutMenu(menu) {
  menu.hidden = false;
  menu.style.visibility = "hidden";
  drawActionIcons();
  const margin = 8;
  const x = Number(menu.dataset.anchorX) || margin;
  const y = Number(menu.dataset.anchorY) || margin;
  const bounds = menu.getBoundingClientRect();
  menu.style.left = `${Math.max(margin, Math.min(x, window.innerWidth - bounds.width - margin))}px`;
  menu.style.top = `${Math.max(margin, Math.min(y, window.innerHeight - bounds.height - margin))}px`;
  menu.style.visibility = "visible";
  menu.querySelector("button:not(:disabled)")?.focus({ preventScroll: true });
}

function closeShortcutMenu() {
  const menu = document.querySelector("#shortcutMenu");
  if (menu) {
    menu.hidden = true;
    menu.innerHTML = "";
    menu.removeAttribute("data-id");
    menu.removeAttribute("data-mode");
  }
  document.querySelector(".launcher-result.context-open")?.classList.remove("context-open");
}

async function handleKeyDown(event) {
  // 输入法组合期间（选字/确认候选）不触发任何应用快捷键，
  // 否则回车确认中文候选会误启动第一个结果、↑↓选字会误移动选择。
  if (event.isComposing || event.keyCode === 229) return;
  const menu = document.querySelector("#shortcutMenu");
  if (event.key === "Escape" && menu && !menu.hidden) {
    event.preventDefault();
    closeShortcutMenu();
    return;
  }
  // 右键菜单支持方向键在项之间移动，回车触发。
  if (menu && !menu.hidden && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
    const items = [...menu.querySelectorAll("button:not(:disabled)")];
    if (items.length) {
      event.preventDefault();
      const index = items.indexOf(document.activeElement);
      const next = event.key === "ArrowDown"
        ? (index + 1 + items.length) % items.length
        : (index - 1 + items.length) % items.length;
      items[next].focus();
    }
    return;
  }
  // 热键输入框：按下的组合键直接录制成 "Ctrl+Alt+G" 格式，回车或失焦提交。
  if (event.target?.id === "settingHotkey") {
    if (event.key === "Enter") {
      event.preventDefault();
      event.target.blur();
      return;
    }
    if (event.key !== "Tab") {
      recordHotkeyKeystroke(event);
      return;
    }
  }
  if (state.view !== "quick") return;

  const target = event.target;
  const isEditable = target?.matches?.("input, textarea, select");
  const key = String(event.key || "").toLowerCase();
  if ((event.ctrlKey && key === "k") || (key === "/" && !isEditable)) {
    event.preventDefault();
    openSearch();
    return;
  }

  // 帮助浮层：F1 或 Shift+/ 列出全部快捷键。
  if (event.key === "F1" || (event.key === "?" && !isEditable)) {
    event.preventDefault();
    openHelpDialog();
    return;
  }

  // 输入即搜：启动页直接打字就进入搜索（PowerToys 式），空格/控制键除外。
  if (!isEditable && !event.ctrlKey && !event.altKey && !event.metaKey && event.key.length === 1 && event.key !== " ") {
    event.preventDefault();
    state.query = event.key;
    state.activeIndex = 0;
    render();
    focusSearchEnd();
    try {
      await loadShortcuts({ preserveLayout: true });
    } catch (error) {
      showToast(readableError(error), "error");
    }
    focusSearchEnd();
    return;
  }

  // Ctrl+1..9 直启当前视图的第 1..9 项（按当前排序），无需碰鼠标。
  if (event.ctrlKey && !event.altKey && !event.shiftKey && /^[1-9]$/.test(event.key) && !isEditable) {
    const target = state.shortcuts[Number(event.key) - 1];
    if (target) {
      event.preventDefault();
      await runShortcutAction("launch", Number(target.id));
    }
    return;
  }

  if (target?.classList?.contains("launcher-result")) {
    // 聚焦在图标上时的管理键：Enter/空格启动，Delete 删除，F2 重命名，菜单键呼出右键菜单。
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      await runShortcutAction("launch", Number(target.dataset.id));
      return;
    }
    if (event.key === "Delete") {
      event.preventDefault();
      await runShortcutAction("delete", Number(target.dataset.id));
      return;
    }
    if (event.key === "F2") {
      event.preventDefault();
      await runShortcutAction("rename", Number(target.dataset.id));
      return;
    }
    if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) {
      event.preventDefault();
      const rect = target.getBoundingClientRect();
      const menu = document.querySelector("#shortcutMenu");
      const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === Number(target.dataset.id));
      if (menu && item) {
        closeShortcutMenu();
        target.classList.add("context-open");
        menu.dataset.id = target.dataset.id;
        menu.dataset.anchorX = String(Math.round(rect.left + rect.width / 2));
        menu.dataset.anchorY = String(Math.round(rect.bottom + 4));
        renderShortcutMainMenu(menu, item);
      }
      return;
    }
  }

  // 搜索框之外的输入框（重命名、热键录制等）不劫持按键。
  const inSearch = target?.id === "searchBox";
  if (isEditable && !inSearch) return;

  // 方向键在网格里移动选中项：上下整行、左右一格。搜索框内同样可用。
  const arrows = { ArrowDown: 1, ArrowUp: -1, ArrowRight: 1, ArrowLeft: -1 };
  if (arrows[event.key] !== undefined) {
    event.preventDefault();
    if (!state.shortcuts.length) return;
    const vertical = event.key === "ArrowDown" || event.key === "ArrowUp";
    const delta = arrows[event.key] * (vertical ? launcherColumnCount() : 1);
    const last = state.shortcuts.length - 1;
    if (state.activeIndex < 0) {
      state.activeIndex = delta >= 0 ? 0 : last;
    } else {
      state.activeIndex = Math.min(last, Math.max(0, state.activeIndex + delta));
    }
    renderLauncherResults();
    if (inSearch) focusSearchEnd();
    ensureActiveVisible();
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    if (state.query) {
      state.query = "";
      state.activeIndex = 0;
      await loadShortcuts();
      focusSearchEnd();
    } else if (document.activeElement?.id === "searchBox") {
      document.activeElement.blur();
    } else {
      // 启动器惯例：Esc 逐层退出，最后一步收起窗口，热键随时唤回。
      WindowHide();
    }
    return;
  }
  if (event.key === "Enter" && state.shortcuts[state.activeIndex]) {
    event.preventDefault();
    if (state.query) pushSearchHistory(state.query);
    await runShortcutAction("launch", Number(state.shortcuts[state.activeIndex].id));
  }
}

// 无边框窗口的惯例：双击标题栏在最大化/还原之间切换。
function handleTitlebarDoubleClick(event) {
  if (event.target.closest(".titlebar")) {
    WindowToggleMaximise();
  }
}

// 快捷键一览（F1 / ? 呼出）。
function openHelpDialog() {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return;
  const previousFocus = document.activeElement;
  const groups = [
    ["全局", [
      ["Ctrl+Alt+G", "显示 / 隐藏窗口（可在设置中录制）"],
      ["Esc", "收起窗口（搜索打开时先清词 / 关搜索）"],
      ["Ctrl+K 或 /", "打开搜索"],
      ["直接打字", "输入即搜"],
      ["↑ ↓ ← →", "在网格中移动选中项，Enter 启动"],
      ["Ctrl+1..9", "直启当前排序的第 1~9 项"],
      ["F1", "本帮助"],
    ]],
    ["图标聚焦时", [
      ["Enter / 空格", "启动"],
      ["Delete", "移除（可撤销）"],
      ["F2", "重命名"],
      ["菜单键 / Shift+F10", "右键菜单"],
    ]],
    ["鼠标", [
      ["单击图标", "启动"],
      ["右键图标", "管理菜单"],
      ["拖拽图标到分类", "移动分类"],
      ["自定义排序下拖拽", "调整顺序"],
      ["拖入 exe/lnk 文件", "直接入库"],
      ["双击标题栏", "最大化 / 还原"],
    ]],
  ];
  dialog.innerHTML = `
    <div class="shortcut-dialog-card is-wide" role="dialog" aria-modal="true" aria-labelledby="helpTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="info"></i></span>
        <div>
          <h2 id="helpTitle">快捷键</h2>
          <p>启动页可全程键盘操作。</p>
        </div>
      </div>
      <div class="help-groups">
        ${groups.map(([title, items]) => `
          <section class="help-group">
            <h3>${esc(title)}</h3>
            <dl>${items.map(([key, desc]) => `<dt><kbd>${esc(key)}</kbd></dt><dd>${esc(desc)}</dd>`).join("")}</dl>
          </section>
        `).join("")}
      </div>
      <div class="shortcut-dialog-actions">
        <button type="button" class="primary" data-dialog-cancel>关闭</button>
      </div>
    </div>
  `;
  dialog.hidden = false;
  drawActionIcons();
  dialog.querySelector("[data-dialog-cancel]")?.focus();
  const finish = () => {
    dialog.hidden = true;
    dialog.innerHTML = "";
    dialog.removeEventListener("click", onClick);
    document.removeEventListener("keydown", onKeyDown, true);
    if (previousFocus instanceof HTMLElement) previousFocus.focus();
  };
  const onClick = (event) => {
    event.stopPropagation();
    if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish();
  };
  const onKeyDown = (event) => {
    if (event.key === "Escape" || event.key === "F1") {
      event.preventDefault();
      event.stopPropagation();
      finish();
      return;
    }
    trapDialogFocus(dialog, event);
  };
  dialog.addEventListener("click", onClick);
  document.addEventListener("keydown", onKeyDown, true);
}

// 录制热键：修饰键按住 + 主键落下时组装；只按修饰键不改写输入框。
function recordHotkeyKeystroke(event) {
  const key = String(event.key || "");
  if (["Control", "Alt", "Shift", "Meta"].includes(key)) return;
  const mods = [];
  if (event.ctrlKey) mods.push("Ctrl");
  if (event.altKey) mods.push("Alt");
  if (event.shiftKey) mods.push("Shift");
  if (event.metaKey) mods.push("Win");
  if (!mods.length) return;
  let main = key.length === 1 ? key.toUpperCase() : key;
  if (/^(Arrow|Page|Home|End|Insert|Delete|ContextMenu|CapsLock|NumLock|ScrollLock|Pause|Escape)/.test(main)) {
    main = { ArrowUp: "Up", ArrowDown: "Down", ArrowLeft: "Left", ArrowRight: "Right" }[main] || main;
  }
  event.preventDefault();
  const input = event.target;
  input.value = [...mods, main].join("+");
  // 事件委托监听在 #app 上，change 必须冒泡才到得了。
  input.dispatchEvent(new Event("change", { bubbles: true }));
}

async function runShortcutAction(action, id, value = "") {
  const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === id);
  if (action === "launch" || action === "launch-admin") {
    // 同一条目启动中不重复触发（双击/连点、键盘连按都会撞上）。
    if (state.launching.has(id)) return;
    // 启动前校验目标：文件丢失时给引导，而不是静默失败。
    if (item && item.sourceType !== "uwp" && item.sourceType !== "url") {
      let target = "";
      try {
        target = await GetShortcutTarget(id);
      } catch (_) { /* 空目标按丢失处理 */ }
      if (!target) {
        await openShortcutDialog({
          title: "目标已丢失",
          message: `“${item.name}”指向的文件不存在（${item.exePath || item.lnkPath || "无路径"}）。\n可右键该图标选择「编辑目标路径」修正，或「从快捷页移除」。`,
          confirmLabel: "知道了",
          icon: "alert-triangle",
        });
        return;
      }
    }
    state.launching.add(id);
    paintLaunching(id, true);
    try {
      if (action === "launch") {
        await LaunchShortcut(id);
      } else {
        await LaunchShortcutAsAdmin(id);
      }
      await shortcutLaunched(item);
      showToast(action === "launch" ? "已启动" : "已请求管理员启动");
    } finally {
      state.launching.delete(id);
      setTimeout(() => paintLaunching(id, false), 450);
    }
  } else if (action === "locate") {
    await OpenFileLocation(id);
    showToast("已打开文件位置");
  } else if (action === "copy-path") {
    const target = await GetShortcutTarget(id);
    if (!target) throw new Error("没有可复制的目标路径");
    const copied = await ClipboardSetText(target);
    if (!copied) throw new Error("写入剪贴板失败");
    showToast("目标路径已复制");
  } else if (action === "pin") {
    const next = !item?.pinned;
    await SetShortcutPinned(id, next);
    await loadShortcuts();
    showToast(next ? "已固定到最前" : "已取消固定");
  } else if (action === "move") {
    await UpdateShortcutCategory(id, value);
    await loadShortcuts();
    showToast(`已移动到“${value}”`);
  } else if (action === "rename") {
    const nextName = await openShortcutDialog({
      title: "重命名快捷方式",
      message: "只修改快捷页中的显示名称。",
      value: item?.name || "",
      confirmLabel: "保存",
      icon: "pencil",
    });
    if (nextName === null) return;
    const cleanName = String(nextName).trim();
    if (!cleanName || cleanName === item?.name) return;
    await UpdateShortcutName(id, cleanName);
    await loadShortcuts();
    showToast("名称已更新");
  } else if (action === "edit-target") {
    const nextTarget = await openShortcutDialog({
      title: "编辑目标路径",
      message: "修改快捷方式实际启动的文件；支持 .lnk 与 http(s) 网页地址。",
      value: shortcutTarget(item),
      confirmLabel: "下一步",
      icon: "file-output",
    });
    if (nextTarget === null) return;
    const cleanTarget = String(nextTarget).trim();
    if (!cleanTarget) return;
    const nextArgs = await openShortcutDialog({
      title: "启动参数",
      message: "传给程序的命令行参数（可留空，仅对 exe 目标生效）。",
      value: item?.args || "",
      confirmLabel: "保存",
      icon: "pencil",
    });
    if (nextArgs === null) return;
    if (cleanTarget === shortcutTarget(item) && String(nextArgs).trim() === String(item?.args || "")) return;
    await UpdateShortcutTarget(id, cleanTarget, String(nextArgs).trim());
    if (item) delete state.iconCache[iconKey(item)];
    await loadShortcuts();
    showToast("目标已更新");
  } else if (action === "properties") {
    if (item) openPropertiesDialog(item);
  } else if (action === "add-manual") {
    await openManualAddDialog();
  } else if (action === "delete") {
    const confirmed = await openShortcutDialog({
      title: "从快捷页移除？",
      message: `“${item?.name || "这个快捷方式"}”将从 GGDesk 中移除，原程序和文件不会被删除。`,
      confirmLabel: "移除",
      danger: true,
      icon: "trash-2",
    });
    if (!confirmed) return;
    await DeleteShortcut(id);
    await refreshAll();
    showToast(`已移除“${item?.name || "快捷方式"}”`, "success", {
      label: "撤销",
      run: async () => {
        await UndoDeleteShortcut(id);
        await refreshAll();
        showToast("已恢复");
      },
    });
  }
}

async function shortcutLaunched(item) {
  if (item) item.runCount = Number(item.runCount || 0) + 1;
  if (state.sortBy === "count") await loadShortcuts();
  else renderLauncherResults();
  focusSearchEnd();
}

// 启动视觉反馈：图标做一次脉冲，提示"点了，正在启动"。
function paintLaunching(id, active) {
  document.querySelectorAll(`.launcher-result[data-id="${CSS.escape(String(id))}"] .app-icon`)
    .forEach((icon) => icon.classList.toggle("is-launching", active));
}

function shortcutTarget(item) {
  return String(item?.exePath || item?.lnkPath || (item?.sourceType === "uwp" ? item?.args : "") || "").trim();
}

// 对话框焦点圈：Tab 在卡内循环，关闭后把焦点还给打开者。
function trapDialogFocus(dialog, event) {
  if (event.key !== "Tab") return false;
  const focusables = [...dialog.querySelectorAll("button, input, [tabindex]:not([tabindex='-1'])")]
    .filter((element) => !element.disabled && element.offsetParent !== null);
  if (!focusables.length) return false;
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  const active = document.activeElement;
  if (event.shiftKey && (active === first || !dialog.contains(active))) {
    event.preventDefault();
    last.focus();
    return true;
  }
  if (!event.shiftKey && (active === last || !dialog.contains(active))) {
    event.preventDefault();
    first.focus();
    return true;
  }
  return false;
}

function openShortcutDialog({ title, message = "", value = null, confirmLabel = "确定", danger = false, icon = "alert-triangle" }) {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return Promise.resolve(null);
  const hasInput = value !== null;
  const previousFocus = document.activeElement;
  dialog.innerHTML = `
    <form class="shortcut-dialog-card" role="dialog" aria-modal="true" aria-labelledby="shortcutDialogTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon ${danger ? "is-danger" : ""}"><i data-lucide="${icon}"></i></span>
        <div>
          <h2 id="shortcutDialogTitle">${esc(title)}</h2>
          ${message ? `<p>${esc(message)}</p>` : ""}
        </div>
      </div>
      ${hasInput ? `<input id="shortcutDialogInput" value="${esc(value)}" maxlength="120" autocomplete="off" required aria-label="快捷方式名称">` : ""}
      <div class="shortcut-dialog-actions">
        <button type="button" class="ghost" data-dialog-cancel>取消</button>
        <button type="submit" class="${danger ? "danger" : "primary"}">${esc(confirmLabel)}</button>
      </div>
    </form>
  `;
  dialog.hidden = false;
  drawActionIcons();

  return new Promise((resolve) => {
    const input = dialog.querySelector("#shortcutDialogInput");
    const finish = (result) => {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      dialog.removeEventListener("submit", onSubmit);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      resolve(result);
    };
    const onClick = (event) => {
      event.stopPropagation();
      if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish(null);
    };
    const onSubmit = (event) => {
      event.preventDefault();
      event.stopPropagation();
      finish(hasInput ? input.value : true);
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        finish(null);
        return;
      }
      trapDialogFocus(dialog, event);
    };
    dialog.addEventListener("click", onClick);
    dialog.addEventListener("submit", onSubmit);
    document.addEventListener("keydown", onKeyDown, true);
    if (input) {
      input.focus();
      input.select();
    } else {
      dialog.querySelector("[data-dialog-cancel]")?.focus();
    }
  });
}

function baseName(path) {
  const parts = String(path || "").split(/[\\/]/);
  return parts[parts.length - 1] || String(path || "");
}

function formatSize(bytes) {
  const value = Number(bytes) || 0;
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  if (value >= 1024) return `${Math.round(value / 1024)} KB`;
  return `${value} B`;
}

// 智能选根目录偶尔会挑错主程序，这里把后端排好序的候选列出来让人手动指定。
function openScanCandidateDialog(item) {
  const dialog = document.querySelector("#shortcutDialog");
  const candidates = Array.isArray(item?.allExes) ? item.allExes : [];
  if (!dialog || candidates.length < 2) return Promise.resolve(null);
  const current = item.exePath || "";
  dialog.innerHTML = `
    <div class="shortcut-dialog-card is-wide" role="dialog" aria-modal="true" aria-labelledby="candidateDialogTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="layers"></i></span>
        <div>
          <h2 id="candidateDialogTitle">选择主程序</h2>
          <p>${esc(item.name)} · 共 ${candidates.length} 个候选，评分高的排在前面。</p>
        </div>
      </div>
      <div class="candidate-list" role="listbox" aria-label="候选主程序">
        ${candidates.map((exe, index) => `
          <button type="button" class="candidate-item ${exe.path === current ? "is-active" : ""}" data-candidate="${esc(exe.path)}" role="option" aria-selected="${exe.path === current}">
            <span class="candidate-rank">${index + 1}</span>
            <span class="candidate-copy">
              <strong>${esc(exe.name || baseName(exe.path))}</strong>
              <span>${esc(exe.relPath || exe.path)}</span>
            </span>
            <span class="candidate-size">${formatSize(exe.size)}</span>
            ${exe.path === current ? `<i data-lucide="check"></i>` : ""}
          </button>
        `).join("")}
      </div>
      <div class="shortcut-dialog-actions">
        <button type="button" class="ghost" data-dialog-cancel>取消</button>
      </div>
    </div>
  `;
  dialog.hidden = false;
  drawActionIcons();

  return new Promise((resolve) => {
    const previousFocus = document.activeElement;
    const finish = (value) => {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      resolve(value);
    };
    const onClick = (event) => {
      event.stopPropagation();
      const pick = event.target.closest("[data-candidate]");
      if (pick) {
        finish(pick.dataset.candidate);
        return;
      }
      if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish(null);
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        finish(null);
        return;
      }
      trapDialogFocus(dialog, event);
    };
    dialog.addEventListener("click", onClick);
    document.addEventListener("keydown", onKeyDown, true);
    dialog.querySelector(".candidate-item.is-active, .candidate-item")?.focus();
  });
}

async function pickScanCandidate(index) {
  const item = state.scanResults[index];
  if (!item) return;
  const chosen = await openScanCandidateDialog(item);
  if (!chosen || chosen === item.exePath) return;
  item.exePath = chosen;
  try {
    // 换过目标后「新增 / 已存在」可能变化，重新问一次后端。
    item.status = (await TargetExists(chosen)) ? "已存在" : "新增";
  } catch (error) {
    showToast(readableError(error), "error");
  }
  renderScanResults();
}

function drawActionIcons() {
  createIcons({
    icons: ACTION_ICONS,
    attrs: { width: 16, height: 16, "stroke-width": 1.8, "aria-hidden": "true" },
  });
}

// ---------- 属性对话框（只读详情 + 复制） ----------

function openPropertiesDialog(item) {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog || !item) return;
  const previousFocus = document.activeElement;
  const rows = [
    ["名称", item.name, item.name],
    ["目标", shortcutTarget(item), shortcutTarget(item)],
    ["参数", item.args, item.args],
    ["分类", item.category || "默认", item.category || "默认"],
    ["来源", sourceLabel(item.sourceType), sourceLabel(item.sourceType)],
    ["启动次数", `${item.runCount} 次`, ""],
    ["添加时间", item.addedAt || "—", ""],
    ["数据库 ID", String(item.id), ""],
  ];
  dialog.innerHTML = `
    <div class="shortcut-dialog-card" role="dialog" aria-modal="true" aria-labelledby="propertiesTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="info"></i></span>
        <div>
          <h2 id="propertiesTitle">属性</h2>
          <p>${esc(item.name)}</p>
        </div>
      </div>
      <dl class="properties-list">
        ${rows.map(([label, value, copyable]) => `
          <dt>${esc(label)}</dt>
          <dd>${value ? esc(value) : "—"}</dd>
          ${copyable ? `<button type="button" class="data-copy" data-copy="${esc(copyable)}" title="复制"><i data-lucide="copy"></i></button>` : "<span></span>"}
        `).join("")}
      </dl>
      <div class="shortcut-dialog-actions">
        <button type="button" class="primary" data-dialog-cancel>关闭</button>
      </div>
    </div>
  `;
  dialog.hidden = false;
  drawActionIcons();
  dialog.querySelector("[data-dialog-cancel]")?.focus();

  const onClick = (event) => {
    event.stopPropagation();
    if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
    }
  };
  const onKeyDown = (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClick(event);
      return;
    }
    trapDialogFocus(dialog, event);
  };
  dialog.addEventListener("click", onClick);
  document.addEventListener("keydown", onKeyDown, true);
}

// ---------- 手动添加快捷方式 ----------

async function openManualAddDialog() {
  const name = await openShortcutDialog({
    title: "添加快捷方式",
    message: "第一步：输入显示名称（留空则用文件名）。",
    value: "",
    confirmLabel: "下一步",
    icon: "plus",
  });
  if (name === null) return;
  const target = await openShortcutDialog({
    title: "添加快捷方式",
    message: "第二步：输入 exe / lnk 完整路径或 http(s) 网址。",
    value: "",
    confirmLabel: "添加",
    icon: "file-output",
  });
  if (target === null) return;
  const cleanTarget = String(target).trim();
  if (!cleanTarget) return showToast("已取消：目标路径为空", "error");
  try {
    const created = await AddManualShortcut(String(name).trim(), cleanTarget, "");
    await refreshAll();
    showToast(`已添加“${created.name}”到「${created.category}」`);
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

async function runScan() {
  state.busy = true;
  state.scanStopping = false;
  state.scanProgress = { phase: "", found: 0, current: "", done: false };
  // 清空上一轮结果，否则流式追加会和旧列表混在一起。
  state.scanResults = [];
  state.includeStartMenu = document.querySelector("#scanStartMenu")?.checked ?? state.includeStartMenu;
  state.includeUWP = document.querySelector("#scanUWP")?.checked ?? state.includeUWP;
  const scanPath = document.querySelector("#scanPath")?.value || "";
  render();
  try {
    if (state.settings?.settings) {
      state.settings.settings.last_scan_path = scanPath;
      await SaveSettingsBundle(state.settings);
    }
    state.scanResults = await ScanPrograms({
      customPath: scanPath,
      includeStartMenu: state.includeStartMenu,
      includeUWP: state.includeUWP,
      limit: 300,
    });
    showToast(state.scanStopping
      ? `已停止，保留 ${state.scanResults.length} 项`
      : `发现 ${state.scanResults.length} 项`);
  } finally {
    if (scanResultsTimer) {
      clearTimeout(scanResultsTimer);
      scanResultsTimer = null;
    }
    state.busy = false;
    state.scanStopping = false;
    state.scanProgress = null;
    render();
  }
}

function handleScanProgress(progress) {
  if (!state.busy) return;
  state.scanProgress = progress || null;
  paintScanProgress();
}

let scanResultsTimer = null;

function handleScanResults(batch) {
  if (!state.busy || !Array.isArray(batch) || !batch.length) return;
  state.scanResults.push(...batch);
  queueScanResultsRender();
}

// 结果可能每 200ms 来一批，合并成一次局部重绘，别打断用户在页面上的操作。
function queueScanResultsRender() {
  if (scanResultsTimer) return;
  scanResultsTimer = setTimeout(() => {
    scanResultsTimer = null;
    renderScanResults();
  }, 150);
}

function renderScanResults() {
  const body = document.querySelector("#scanResultsBody");
  if (!body) return;
  body.innerHTML = scanTable();
  drawActionIcons();
  const count = document.querySelector("#scanResultCount");
  if (count) {
    count.textContent = state.scanResults.length
      ? `已选择 ${selectedScanCount()} / ${state.scanResults.length}`
      : "扫描结果会显示在这里";
  }
  document.querySelectorAll("[data-scan-select-all], [data-scan-clear]").forEach((button) => {
    button.disabled = !state.scanResults.length;
  });
}

// 进度事件每秒可能来好几次，直接改文本节点，避免整页重绘打断输入和滚动。
function paintScanProgress() {
  const label = document.querySelector("#scanProgressText");
  if (label) label.textContent = scanProgressLabel(state.scanProgress);
  const button = document.querySelector("#stopScan");
  if (button) {
    button.disabled = state.scanStopping;
    button.textContent = state.scanStopping ? "停止中" : "停止";
  }
  document.querySelector("#scanProgress")?.classList.toggle("is-done", Boolean(state.scanProgress?.done));
}

function scanProgressLabel(progress) {
  const found = progress?.found ?? 0;
  if (progress?.done) {
    return progress.cancelled ? `已停止，共发现 ${found} 项` : `扫描完成，共发现 ${found} 项`;
  }
  const phase = {
    start_menu: "开始菜单",
    uwp: "应用商店",
    custom: "自定义目录",
  }[progress?.phase] || "目录";
  const current = String(progress?.current || "").trim();
  return `正在扫描${phase} · 已发现 ${found} 项${current ? ` · ${current}` : ""}`;
}

async function stopScan() {
  if (!state.busy || state.scanStopping) return;
  state.scanStopping = true;
  paintScanProgress();
  try {
    await CancelScan();
  } catch (error) {
    state.scanStopping = false;
    paintScanProgress();
    showToast(readableError(error), "error");
  }
}

async function addScanResults() {
  if (!selectedScanCount()) return showToast("请先选择要加入的项目");
  const count = await AddScanResults(state.scanResults);
  state.scanResults = [];
  await refreshAll();
  showToast(`已加入 ${count} 项`);
}

async function generateShortcuts() {
  if (!selectedScanCount()) return showToast("请先选择要生成的项目");
  const report = await GenerateShortcutsFromScan(state.scanResults, state.outputPath || "", true);
  state.scanResults = [];
  await refreshAll();
  showToast(`已生成 ${report.created} 个，入库 ${report.added} 个`);
}

async function createCategory() {
  const name = document.querySelector("#categoryName")?.value || "";
  await CreateCategory(name);
  await refreshAll();
  showToast("分类已新增");
}

async function renameCategory() {
  const oldName = document.querySelector("#categoryManage")?.value || "";
  const newName = document.querySelector("#categoryName")?.value || "";
  await RenameCategory(oldName, newName);
  await refreshAll();
  showToast("分类已重命名");
}

async function deleteCategoryAction() {
  const name = document.querySelector("#categoryManage")?.value || "";
  const count = name === "全部" ? (state.overview?.total ?? 0) : (state.categoryCounts?.[name] ?? 0);
  const confirmed = await openShortcutDialog({
    title: `删除分类“${name}”？`,
    message: count ? `该分类有 ${count} 个快捷方式，删除后它们会回到默认分类，不会丢失。` : "该分类当前没有快捷方式。",
    confirmLabel: "删除分类",
    danger: true,
    icon: "trash-2",
  });
  if (!confirmed) return;
  await DeleteCategory(name);
  await refreshAll();
  showToast("分类已删除");
}

async function autoClassify() {
  const count = await AutoClassify();
  await refreshAll();
  showToast(`已更新 ${count} 项`);
}

async function resolveOutput() {
  state.outputPath = await ResolveOutputPath(document.querySelector("#outputPathInput")?.value || "");
  render();
}

async function saveOutput() {
  state.outputPath = document.querySelector("#outputPathInput")?.value || "";
  await SaveOutputPath(state.outputPath);
  await loadSettings();
  showToast("输出路径已保存");
}

async function loadOutputPreview(showMessage) {
  state.outputPreview = await PreviewOutputShortcuts(state.outputPath || state.settings?.settings?.output_path || "");
  if (showMessage) showToast(`预览 ${state.outputPreview.length} 项`);
  render();
}

async function analyzeDuplicates() {
  if (state.dedupBusy) return showToast("正在分析，请稍候");
  state.dedupBusy = true;
  render();
  try {
    state.dedupGroups = (await AnalyzeDuplicates(state.dedupThreshold)).groups || [];
    state.dedupCollapsed.clear();
    render();
    showToast(`发现 ${state.dedupGroups.length} 组`);
  } finally {
    state.dedupBusy = false;
  }
}

async function cleanDuplicates() {
  const ids = [...document.querySelectorAll(".dedup-del:checked")].map((item) => Number(item.dataset.id));
  if (!ids.length) return showToast("请先勾选要清理的项目");
  const confirmed = await openShortcutDialog({
    title: `清理 ${ids.length} 项重复快捷方式？`,
    message: "只从 GGDesk 中移除这些条目，不会删除磁盘上的程序和文件。",
    confirmLabel: "清理勾选项",
    danger: true,
    icon: "copy-check",
  });
  if (!confirmed) return;
  const count = await RemoveDuplicateShortcuts(ids);
  state.dedupGroups = [];
  await refreshAll();
  showToast(`已清理 ${count} 项`, "success", {
    label: "撤销",
    run: async () => {
      for (const id of ids) {
        await UndoDeleteShortcut(id);
      }
      await refreshAll();
      showToast("已恢复");
    },
  });
}

async function saveRules() {
  const bundle = state.settings || await GetSettingsBundle();
  document.querySelectorAll("[data-rule]").forEach((item) => {
    bundle.rules[item.dataset.rule] = item.checked ? "true" : "false";
  });
  document.querySelectorAll(".list-editor").forEach((item) => {
    bundle.lists[item.dataset.list] = item.value.split("\n").map((value) => value.trim()).filter(Boolean);
  });
  await SaveSettingsBundle(bundle);
  state.settings = bundle;
  showToast("规则已保存");
}

async function backupData() {
  const report = await BackupDatabase();
  showToast(`已备份到 ${report.path}`);
}

async function exportData() {
  const report = await ExportData();
  if (report.cancelled) return showToast("已取消导出");
  showToast(`已导出 ${report.shortcuts} 个快捷方式到 ${report.path}`);
}

async function importData() {
  const confirmed = await openShortcutDialog({
    title: "导入 GGDesk 数据？",
    message: "从导出的 JSON 文件合并快捷方式与分类：目标已存在的跳过，不会覆盖现有条目。",
    confirmLabel: "选择文件并导入",
    icon: "folder-input",
  });
  if (!confirmed) return;
  const report = await ImportData();
  if (report.cancelled) return showToast("已取消导入");
  await refreshAll();
  showToast(`导入完成：新增 ${report.added} 项，跳过 ${report.skipped} 项${report.categories ? ` · 涉及 ${report.categories} 个分类` : ""}`);
}

async function vacuumDB() {
  const report = await VacuumDatabase();
  const saved = report.sizeBefore - report.sizeAfter;
  showToast(`整理完成（${report.Integrity === "ok" ? "完整性 ok" : report.Integrity}）${saved > 0 ? `，释放 ${formatSize(saved)}` : ""}`);
}

async function checkBroken() {
  state.broken = await GetBrokenShortcuts();
  render();
  showToast(state.broken.total ? `发现 ${state.broken.total} 项失效条目` : "没有失效条目，一切正常", state.broken.total ? "error" : "success");
}

async function cleanBroken() {
  const items = state.broken?.items || [];
  if (!items.length) return;
  const confirmed = await openShortcutDialog({
    title: `清理 ${items.length} 项失效条目？`,
    message: "这些条目的目标文件已不存在；只从快捷页移除，可撤销。",
    confirmLabel: "清理失效条目",
    danger: true,
    icon: "alert-triangle",
  });
  if (!confirmed) return;
  const ids = items.map((item) => item.id);
  await RemoveDuplicateShortcuts(ids);
  state.broken = null;
  await refreshAll();
  showToast(`已清理 ${ids.length} 项`, "success", {
    label: "撤销",
    run: async () => {
      for (const id of ids) {
        await UndoDeleteShortcut(id);
      }
      await refreshAll();
      showToast("已恢复");
    },
  });
}

async function cleanBackups() {
  const removed = await CleanOldBackups(10);
  await loadBackups();
  render();
  showToast(removed ? `已清理 ${removed} 份旧备份` : "没有需要清理的备份");
}

async function restoreBackup(path) {
  const confirmed = await openShortcutDialog({
    title: "从备份恢复数据库？",
    message: `当前所有快捷方式和分类将被备份文件覆盖（${path.split(/[\\/]/).pop()}），此操作无法撤销。建议先点一次「备份数据库」。`,
    confirmLabel: "恢复此备份",
    danger: true,
    icon: "hard-drive",
  });
  if (!confirmed) return;
  await RestoreBackup(path);
  await refreshAll();
  showToast("已从备份恢复");
}

async function resetWindowPos() {
  await ResetWindowPosition();
  showToast("窗口已居中，记住的位置已清除");
}

// ---------- 设置表格批量操作 ----------

function syncBatchBar() {
  const selected = state.rowSelection.size;
  const count = document.querySelector(".batch-count");
  if (count) count.textContent = `已选 ${selected} 项`;
  document.querySelectorAll("#batchCategory, #batchMove, #batchDelete").forEach((el) => {
    el.disabled = !selected;
  });
}

async function batchMoveSelected() {
  const category = document.querySelector("#batchCategory")?.value || "";
  const ids = [...state.rowSelection];
  if (!category) return showToast("请先选择目标分类");
  for (const id of ids) {
    await UpdateShortcutCategory(id, category);
  }
  state.rowSelection.clear();
  await refreshAll();
  showToast(`已把 ${ids.length} 项移动到「${category}」`);
}

async function batchDeleteSelected() {
  const ids = [...state.rowSelection];
  if (!ids.length) return;
  const confirmed = await openShortcutDialog({
    title: `移除 ${ids.length} 项？`,
    message: "只从快捷页移除，不删除磁盘文件；操作后可撤销。",
    confirmLabel: "批量移除",
    danger: true,
    icon: "trash-2",
  });
  if (!confirmed) return;
  for (const id of ids) {
    await DeleteShortcut(id);
  }
  state.rowSelection.clear();
  await refreshAll();
  showToast(`已移除 ${ids.length} 项`, "success", {
    label: "撤销",
    run: async () => {
      for (const id of ids) {
        await UndoDeleteShortcut(id);
      }
      await refreshAll();
      showToast("已恢复");
    },
  });
}

async function resetData() {
  const confirmed = await openShortcutDialog({
    title: "重置数据库？",
    message: "所有快捷方式、分类和使用记录都会被清空，此操作无法撤销。建议先备份。",
    confirmLabel: "重置数据库",
    danger: true,
    icon: "database",
  });
  if (!confirmed) return;
  await ResetDatabase();
  await refreshAll();
  showToast("数据库已重置");
}

async function persistSetting(key, value) {
  const bundle = state.settings || await GetSettingsBundle();
  bundle.settings[key] = value;
  await SaveSettingsBundle(bundle);
  state.settings = bundle;
}

// 热键由后端注册，冲突时后端会抛错，这里回滚输入框并提示。
async function saveHotkey(input) {
  const value = String(input.value || "").trim();
  const previous = state.settings?.settings?.hotkey || "";
  if (value === previous) return;
  try {
    await persistSetting("hotkey", value);
    showToast(`全局热键已设为 ${value}`);
  } catch (error) {
    input.value = previous;
    showToast(readableError(error), "error");
  }
}

function table(headers, rows) {
  return `
    <div class="table-wrap">
      <table>
        <thead><tr>${headers.map((item) => `<th>${esc(item)}</th>`).join("")}</tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
  `;
}

function ruleSwitch(key, label, description = "", icon = "sliders-horizontal") {
  const checked = (state.settings?.rules?.[key] ?? "true") === "true";
  return `<div class="panel rule-card">
    <div class="panel-heading"><span class="panel-icon"><i data-lucide="${icon}"></i></span><div><h2>${esc(label)}</h2>${description ? `<p>${esc(description)}</p>` : ""}</div></div>
    <label class="checkline rule-toggle"><input data-rule="${key}" type="checkbox" ${checked ? "checked" : ""}> <span>${checked ? "已启用" : "已停用"}</span></label>
  </div>`;
}

function listEditor(key, label, icon, values = []) {
  return `
    <div class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="${icon}"></i></span><div><h2>${esc(label)}</h2><p>每行一条，保存后生效。</p></div></div>
      <textarea class="list-editor" data-list="${key}" rows="8">${esc((values || []).join("\n"))}</textarea>
    </div>
  `;
}

function appIcon(name, category, icon = "", id = "") {
  const slot = id ? ` data-icon-slot="${esc(id)}"` : "";
  if (icon) {
    return `<div class="app-icon native-icon"${slot}><img class="app-icon-img" data-icon-image="${esc(id)}" src="${esc(icon)}" alt="" loading="lazy" decoding="async"><span class="icon-fallback ${toneFor(category)}">${initials(name)}</span></div>`;
  }
  return `<div class="app-icon ${toneFor(category)}"${slot}><span>${initials(name)}</span></div>`;
}

function iconKey(item) {
  return `${item.exePath || ""}|${item.lnkPath || ""}|${item.sourceType || ""}`;
}

// 网格当前列数：用首行元素数量推算，供上下方向键整行移动。
function launcherColumnCount() {
  const items = [...document.querySelectorAll(".launcher-results .launcher-result")];
  if (items.length < 2) return 1;
  // 首行可能被置顶分组截断，取「同一行里最多有几个」才是真实列数。
  const perRow = new Map();
  for (const item of items) {
    perRow.set(item.offsetTop, (perRow.get(item.offsetTop) || 0) + 1);
  }
  return Math.max(1, ...perRow.values());
}

function renderLauncherResults() {
  const results = document.querySelector(".launcher-results");
  if (!results) {
    render();
    return;
  }
  results.setAttribute("aria-busy", String(state.loading));
  results.innerHTML = shortcutResultsMarkup();
  document.querySelector(".launcher-search")?.classList.toggle("is-loading", state.loading);
  drawActionIcons();
  if (!state.loading) observeShortcutIcons(state.shortcutRequest);
}

function disconnectIconObserver() {
  iconObserver?.disconnect();
  iconObserver = null;
}

function resetIconWork() {
  disconnectIconObserver();
  iconQueue = [];
  iconQueued.clear();
}

function observeShortcutIcons(request) {
  disconnectIconObserver();
  if (state.view !== "quick" || state.loading || typeof GetIconBase64 !== "function") return;
  const itemsByID = new Map(state.shortcuts.map((item) => [String(item.id), item]));
  const nodes = [...document.querySelectorAll(".launcher-result[data-id]")];
  if (!nodes.length) return;

  if (typeof IntersectionObserver === "undefined") {
    nodes.slice(0, 32).forEach((node) => queueIcon(itemsByID.get(node.dataset.id), request));
    return;
  }

  const root = document.querySelector(".main-quick");
  iconObserver = new IntersectionObserver((entries) => {
    if (request !== state.shortcutRequest) return;
    entries.forEach((entry) => {
      if (!entry.isIntersecting) return;
      const item = itemsByID.get(entry.target.dataset.id);
      queueIcon(item, request);
      iconObserver?.unobserve(entry.target);
    });
  }, { root, rootMargin: "260px 0px" });
  nodes.forEach((node) => iconObserver.observe(node));
}

function queueIcon(item, request) {
  if (!item || request !== state.shortcutRequest) return;
  const key = iconKey(item);
  if (Object.prototype.hasOwnProperty.call(state.iconCache, key) || iconQueued.has(key) || iconLoading.has(key)) return;
  iconQueued.add(key);
  iconQueue.push({ item, key, request });
  pumpIconQueue();
}

async function pumpIconQueue() {
  if (iconPumpRunning || typeof GetIconBase64 !== "function") return;
  iconPumpRunning = true;
  try {
    while (iconQueue.length) {
      const batch = iconQueue.splice(0, 4);
      await Promise.allSettled(batch.map(async ({ item, key, request }) => {
        iconQueued.delete(key);
        if (iconLoading.has(key)) return;
        iconLoading.add(key);
        try {
          const icon = await GetIconBase64(item.exePath || "", item.lnkPath || "", item.sourceType || "");
          state.iconCache[key] = icon || "";
          if (request === state.shortcutRequest && state.view === "quick") paintIcon(item, icon || "");
        } catch (_) {
          // 失败项也做记录，避免滚动和筛选时重复触发系统图标提取。
          state.iconCache[key] = "";
          if (request === state.shortcutRequest && state.view === "quick") paintIcon(item, "");
        } finally {
          iconLoading.delete(key);
        }
      }));
    }
  } finally {
    iconPumpRunning = false;
    if (iconQueue.length) pumpIconQueue();
  }
}

function paintIcon(item, icon) {
  // IDs normally come from the database, but matching by data value keeps this
  // DOM update correct even if an imported item contains selector characters.
  const itemID = String(item.id);
  const slots = [...document.querySelectorAll(".app-icon[data-icon-slot]")]
    .filter((slot) => slot.dataset.iconSlot === itemID);
  slots.forEach((slot) => {
    if (icon) {
      slot.classList.add("native-icon");
      slot.innerHTML = `<img class="app-icon-img" data-icon-image="${esc(item.id)}" src="${esc(icon)}" alt="" loading="lazy" decoding="async"><span class="icon-fallback ${toneFor(item.category)}">${initials(item.name)}</span>`;
    } else {
      slot.classList.remove("native-icon");
      slot.classList.add(toneFor(item.category));
      slot.innerHTML = `<span>${initials(item.name)}</span>`;
    }
  });
}

function handleImageError(event) {
  const image = event.target;
  if (!image?.classList?.contains("app-icon-img")) return;
  const item = state.shortcuts.find((shortcut) => String(shortcut.id) === String(image.dataset.iconImage));
  if (item) state.iconCache[iconKey(item)] = "";
  image.hidden = true;
  image.parentElement?.classList.add("icon-failed");
}

function applyLauncherSize() {
  const root = document.documentElement;
  root.style.setProperty("--launcher-icon-size", `${state.iconSize}px`);
  root.style.setProperty("--launcher-cell-width", `${Math.max(92, state.iconSize + 38)}px`);
}

// 分类条横向滚动：垂直滚轮直接转成横向位移。
function handleCategoryWheel(event) {
  const scroller = event.target.closest?.(".category-scroll");
  if (!scroller) return;
  if (scroller.scrollWidth <= scroller.clientWidth) return;
  event.preventDefault();
  scroller.scrollLeft += event.deltaY;
}

function handleWindowResize() {
  closeShortcutMenu();
  if (state.view === "quick") {
    requestAnimationFrame(() => observeShortcutIcons(state.shortcutRequest));
  }
}

// 失焦自动隐藏只在启动页生效：在设置页填表单时被其他窗口打断不该"消失"。
function handleWindowBlur() {
  closeShortcutMenu();
  if (state.hideOnBlur && state.view === "quick" && !document.querySelector("#shortcutDialog")?.hidden) {
    return; // 对话框打开时不隐藏，避免误触。
  }
  if (state.hideOnBlur && state.view === "quick") {
    WindowHide();
  }
}

function openSearch() {
  if (state.view !== "quick") return;
  // 搜索框常驻，只需聚焦；不重绘，避免打断输入和造成布局跳动。
  const input = document.querySelector("#searchBox");
  if (!input) return;
  input.focus();
  focusSearchEnd();
}

async function toggleTheme() {
  // 标题栏按钮在浅/深之间切换并固化；跟随系统由设置页选择。
  const next = state.theme === "dark" ? "light" : "dark";
  state.themeSetting = next;
  applyTheme(next);
  renderShell();
  try {
    await persistSetting("theme", next);
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

function highlight(value, query) {
  const text = String(value ?? "");
  const cleanQuery = String(query ?? "").trim();
  if (!cleanQuery) return esc(text);
  const parts = text.split(new RegExp(`(${escapeRegExp(cleanQuery)})`, "ig"));
  return parts.map((part, index) => index % 2 ? `<mark>${esc(part)}</mark>` : esc(part)).join("");
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function status(value) {
  const cls = value === "新增" ? "new" : "old";
  const icon = value === "新增" ? "plus" : "check";
  return `<span class="status ${cls}"><i data-lucide="${icon}"></i><span>${esc(value || "")}</span></span>`;
}

function selectedScanCount() {
  return state.scanResults.filter((item) => item.selected).length;
}

function sourceLabel(value) {
  return {
    uwp: "应用商店",
    start_menu: "开始菜单",
    custom: "自定义目录",
    url: "网页",
  }[value] || value || "未知来源";
}

function scanPathLabel(item) {
  return String(item?.exePath || item?.lnkPath || item?.args || "").trim();
}

function options(values, selected) {
  return (values || []).map((value) => `<option ${value === selected ? "selected" : ""}>${esc(value)}</option>`).join("");
}

// 路径类字段旁的复制按钮；空值不给入口。
function copyButton(value) {
  const text = String(value || "").trim();
  return text ? `<button class="data-copy" data-copy="${esc(text)}" title="复制路径"><i data-lucide="copy"></i></button>` : "";
}

function initials(name) {
  const clean = String(name || "?").trim();
  const ascii = clean.match(/[A-Za-z0-9]/g);
  return ascii?.length ? ascii.slice(0, 2).join("").toUpperCase() : clean.slice(0, 1);
}

function toneFor(category = "") {
  return {
    "开发": "tone-blue",
    "AI 工具": "tone-violet",
    "设计": "tone-rose",
    "游戏": "tone-green",
    "办公": "tone-yellow",
    "浏览器": "tone-cyan",
    "通讯": "tone-indigo",
    "媒体": "tone-red",
    "系统工具": "tone-slate",
  }[category] || "tone-default";
}

function showToast(message, type = "success", action = null) {
  state.toast = message;
  state.toastType = type;
  state.toastAction = action;
  renderToast();
  clearTimeout(showToast.timer);
  // 带动作的提示（如撤销）停留更久，给人反应时间。
  showToast.timer = setTimeout(() => {
    state.toast = "";
    state.toastAction = null;
    renderToast();
  }, action ? 6000 : 2600);
}

function renderToast() {
  const toast = document.querySelector("#toast");
  if (!toast) return;
  const visible = Boolean(state.toast);
  const isError = state.toastType === "error";
  // `.toast` 默认 opacity:0，只有加上 visible 才会淡入；漏掉这一步提示框永远不可见。
  toast.classList.toggle("visible", visible);
  toast.classList.toggle("error", visible && isError);
  toast.innerHTML = visible
    ? `<i data-lucide="${isError ? "alert-triangle" : "check-circle-2"}"></i><span></span>${state.toastAction ? `<button type="button" class="toast-action" data-toast-action>${esc(state.toastAction.label)}</button>` : ""}`
    : "";
  if (visible) {
    toast.querySelector("span").textContent = state.toast;
    drawActionIcons();
  }
}

function focusSearchEnd() {
  const input = document.querySelector("#searchBox");
  if (!input) return;
  input.focus();
  const end = input.value.length;
  input.setSelectionRange(end, end);
}

function ensureActiveVisible() {
  document.querySelector(`[data-index="${state.activeIndex}"]`)?.scrollIntoView({ block: "nearest" });
}

function readableError(error) {
  if (!error) return "未知错误";
  return error.message || String(error);
}

function debounce(fn, delay) {
  let timer;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), delay);
  };
}

function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}
