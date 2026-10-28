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
import { ClipboardSetText, EventsOn, WindowMinimise, WindowToggleMaximise, Quit } from "../wailsjs/runtime/runtime";
import {
  AddScanResults,
  AnalyzeDuplicates,
  AutoClassify,
  BackupDatabase,
  CancelScan,
  CreateCategory,
  DeleteCategory,
  DeleteShortcut,
  GenerateShortcutsFromScan,
  GetCategories,
  GetIconBase64,
  GetOverview,
  GetSettingsBundle,
  GetShortcutTarget,
  LaunchShortcut,
  LaunchShortcutAsAdmin,
  ListShortcuts,
  OpenFileLocation,
  PreviewOutputShortcuts,
  RemoveDuplicateShortcuts,
  RenameCategory,
  ResetDatabase,
  ResolveOutputPath,
  SaveOutputPath,
  SaveSettingsBundle,
  ScanPrograms,
  SetShortcutPinned,
  TargetExists,
  UpdateShortcutCategory,
  UpdateShortcutName,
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
  searchOpen: false,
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
  includeStartMenu: true,
  includeUWP: false,
};

let iconObserver = null;
let iconQueue = [];
const iconQueued = new Set();
const iconLoading = new Set();
let iconPumpRunning = false;

const app = document.querySelector("#app");
document.documentElement.dataset.theme = "light";
applyLauncherSize();

boot();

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
    app.addEventListener("keydown", handleKeyDown);
    app.addEventListener("error", handleImageError, true);
    app.addEventListener("scroll", closeShortcutMenu, true);
    window.addEventListener("blur", closeShortcutMenu);
    window.addEventListener("resize", handleWindowResize);
    // 扫描进度由后端事件推送，只订阅一次，避免重复绑定导致重复刷新。
    if (typeof EventsOn === "function") {
      EventsOn("scan:progress", handleScanProgress);
      EventsOn("scan:results", handleScanResults);
    }
    renderShell.bound = true;
  }
  render();
  drawActionIcons();
}

async function refreshAll() {
  state.error = "";
  try {
    await Promise.all([loadOverview(), loadCategories(), loadSettings()]);
    await loadShortcuts();
    state.outputPath ||= state.settings?.settings?.output_path || "";
  } catch (error) {
    state.error = readableError(error);
  }
  render();
}

async function loadOverview() {
  state.overview = await GetOverview();
}

async function loadCategories() {
  state.categories = await GetCategories(true);
  if (!state.categories.includes(state.selectedCategory)) {
    state.selectedCategory = "全部";
  }
}

async function loadSettings() {
  state.settings = await GetSettingsBundle();
  const savedSort = state.settings?.settings?.launcher_sort_by;
  if (["name", "count", "added"].includes(savedSort)) {
    state.sortBy = savedSort;
  }
  const savedTheme = state.settings?.settings?.theme;
  state.theme = savedTheme === "dark" ? "dark" : "light";
  document.documentElement.dataset.theme = state.theme;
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
            ${visibleCategories.map((category) => `
              <button class="filter-chip ${category === state.selectedCategory ? "active" : ""}" data-category-filter="${esc(category)}" role="tab" aria-selected="${category === state.selectedCategory}">${esc(category)}</button>
            `).join("")}
            </div>
          </div>
          <div class="launcher-actions">
            <label class="launcher-sort-control" title="排序方式">
              <i data-lucide="arrow-down-up"></i>
              <select id="sortBy" class="launcher-sort" aria-label="快捷方式排序">
                <option value="name" ${state.sortBy === "name" ? "selected" : ""}>名称</option>
                <option value="count" ${state.sortBy === "count" ? "selected" : ""}>热度</option>
                <option value="added" ${state.sortBy === "added" ? "selected" : ""}>添加时间</option>
              </select>
              <i class="sort-chevron" data-lucide="chevron-down"></i>
            </label>
            ${!state.searchOpen && !state.query ? `<button id="openSearch" class="search-trigger" title="搜索快捷方式" aria-label="搜索快捷方式"><i data-lucide="search"></i></button>` : ""}
          </div>
        </div>
        ${state.searchOpen || state.query ? `<div class="launcher-searchbox ${state.loading ? "is-loading" : ""}">
            <i class="searchbox-icon" data-lucide="search"></i>
            <input id="searchBox" autocomplete="off" spellcheck="false" value="${esc(state.query)}" placeholder="搜索应用、分类或路径">
            ${state.query ? `<button id="clearSearch" class="search-clear" title="清空搜索" aria-label="清空搜索"><i data-lucide="x"></i></button>` : ""}
            <button id="closeSearch" class="search-close" title="关闭搜索" aria-label="关闭搜索"><i data-lucide="x"></i></button>
          </div>` : ""}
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
    <article class="launcher-result ${state.searchOpen && index === state.activeIndex ? "active" : ""}" data-id="${item.id}" data-index="${index}" title="${esc(item.name)}" role="option" aria-label="${esc(item.name)}" aria-selected="${state.searchOpen && index === state.activeIndex}" tabindex="0">
      ${item.pinned ? `<span class="launcher-pin" title="已固定"><i data-lucide="pin"></i></span>` : ""}
      ${appIcon(item.name, item.category, icon, item.id)}
      <span class="launcher-name">${state.query ? highlight(item.name, state.query) : esc(item.name)}</span>
    </article>
  `;
}

function shortcutResultsMarkup() {
  return state.loading ? loadingRows() : state.shortcuts.map(shortcutRow).join("") || noResults();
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
            </select>
          </label>
          <label>图标大小
            <span class="range-line"><input id="settingIconSize" type="range" min="36" max="64" step="2" value="${state.iconSize}"><output id="iconSizeValue">${state.iconSize}px</output></span>
          </label>
          <label>外观
            <select id="settingTheme">
              <option value="light" ${state.theme === "light" ? "selected" : ""}>浅色玻璃</option>
              <option value="dark" ${state.theme === "dark" ? "selected" : ""}>深色玻璃</option>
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
          <select id="categoryManage">${options(categories, categories[0] || "默认")}</select>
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
      ${shortcutTable(categories)}
    </section>
  `;
}

function shortcutTable(categories) {
  const rows = state.shortcuts.map((item) => `
    <tr>
      <td>${esc(item.name)}</td>
      <td><select class="row-category" data-id="${item.id}">${options(categories, item.category || "默认")}</select></td>
      <td>${esc(sourceLabel(item.sourceType))}</td>
      <td>${item.runCount}</td>
      <td class="path-cell" title="${esc(item.exePath || item.lnkPath)}">${esc(item.exePath || item.lnkPath)}</td>
      <td class="cell-action"><button class="danger compact" data-action="delete" data-id="${item.id}">移除</button></td>
    </tr>
  `).join("");
  return table(["名称", "分类", "来源", "次数", "路径", "操作"], rows || `<tr><td colspan="6" class="table-empty">暂无快捷方式</td></tr>`);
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
      ${table(["快捷方式", "目标", "文件"], state.outputPreview.map((item) => `
        <tr><td>${esc(item.name)}</td><td class="path-cell">${esc(item.target)}</td><td class="path-cell">${esc(item.path)}</td></tr>
      `).join("") || `<tr><td colspan="3" class="table-empty">暂无预览</td></tr>`)}
    </section>
  `;
}

function dedupView() {
  const rows = state.dedupGroups.map((group) => `
    <tr><th colspan="6">${esc(group.reason)} · ${esc(group.key)}</th></tr>
    ${group.items.map((item) => `
      <tr>
        <td><input class="dedup-del" data-id="${item.id}" type="checkbox" ${item.keep ? "" : "checked"}></td>
        <td>${item.keep ? "保留" : "建议清理"}</td>
        <td>${esc(item.name)}</td>
        <td>${esc(item.sourceType)}</td>
        <td>${item.runCount}</td>
        <td class="path-cell">${esc(item.exePath || item.lnkPath)}</td>
      </tr>
    `).join("")}
  `).join("");
  return `
    ${header("清理去重", "分析重复快捷方式，默认保留得分最高的一项。")}
    <section class="panel">
      <div class="scan-controls">
        <label class="field-grow">相似度阈值
          <span class="range-line"><input id="dedupThreshold" type="range" min="0.1" max="1" step="0.05" value="${state.dedupThreshold}"><output id="dedupThresholdValue">${state.dedupThreshold}</output></span>
        </label>
        <button class="primary" id="dedupAnalyze"><i data-lucide="copy-check"></i><span>开始分析</span></button>
        <button class="danger" id="dedupClean" ${state.dedupGroups.length ? "" : "disabled"}><i data-lucide="trash-2"></i><span>清理勾选项</span></button>
      </div>
      ${table(["", "建议", "名称", "来源", "次数", "路径"], rows || `<tr><td colspan="6" class="table-empty">尚未分析</td></tr>`)}
    </section>
  `;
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
    ${header("数据管理", "备份、重置和查看当前数据位置。")}
    <section class="panel data-panel">
      <dl>
        <dt>快捷方式</dt><dd class="data-strong">${total} 项 · ${categoryCount} 个分类</dd>
        <dt>项目目录</dt><dd>${esc(state.settings?.paths?.projectRoot || "")}</dd>
        <dt>数据库</dt><dd>${esc(state.overview?.dbPath || state.settings?.paths?.userDB || "")}</dd>
        <dt>配置文件</dt><dd>${esc(state.settings?.paths?.configFile || "")}</dd>
        <dt>输出目录</dt><dd>${esc(state.settings?.settings?.output_path || "桌面 MyTestShortcuts")}</dd>
      </dl>
      <div class="button-row">
        <button class="ghost" id="refreshData"><i data-lucide="refresh-cw"></i><span>刷新数据</span></button>
        <button class="primary" id="backupData"><i data-lucide="hard-drive"></i><span>备份数据库</span></button>
        <button class="danger" id="resetData"><i data-lucide="trash-2"></i><span>重置数据库</span></button>
      </div>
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

  const windowButton = event.target.closest("[data-window]");
  if (windowButton) {
    if (windowButton.dataset.window === "min") return WindowMinimise();
    if (windowButton.dataset.window === "max") return WindowToggleMaximise();
    if (windowButton.dataset.window === "close") return Quit();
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
    if (id === "openSearch") {
      openSearch();
    } else if (id === "toggleTheme") {
      await toggleTheme();
    } else if (id === "closeSearch") {
      state.searchOpen = false;
      state.query = "";
      state.activeIndex = 0;
      await loadShortcuts();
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
    else if (id === "resetData") await resetData();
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
      await Promise.all([loadOverview(), loadSettings()]);
    }
    state.error = "";
  } catch (error) {
    state.error = readableError(error);
  }
  render();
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
  } else if (target.dataset.rule !== undefined) {
    // 只更新开关旁的状态文字，避免整体重绘丢失未保存的列表编辑内容。
    const statusText = target.closest(".checkline")?.querySelector("span");
    if (statusText) statusText.textContent = target.checked ? "已启用" : "已停用";
  } else if (target.classList.contains("row-category")) {
    await UpdateShortcutCategory(Number(target.dataset.id), target.value);
    await refreshAll();
    showToast("分类已更新");
  } else if (target.id === "settingTheme") {
    state.theme = target.value === "dark" ? "dark" : "light";
    document.documentElement.dataset.theme = state.theme;
    await persistSetting("theme", state.theme);
    showToast("外观已更新");
  }
}

async function handleInput(event) {
  if (event.target.id === "searchBox") {
    state.searchOpen = true;
    state.query = event.target.value;
    state.activeIndex = 0;
    try {
      await loadShortcuts({ preserveLayout: true });
    } catch (error) {
      showToast(readableError(error), "error");
    }
    focusSearchEnd();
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

function handleContextMenu(event) {
  if (event.target.closest("#shortcutMenu")) {
    event.preventDefault();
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

  const menu = document.querySelector("#shortcutMenu");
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
  const canElevate = Boolean(fileTarget);
  menu.dataset.mode = "main";
  menu.innerHTML = `
    <div class="shortcut-menu-name" title="${esc(item.name)}">${esc(item.name)}</div>
    ${contextMenuButton("launch", "play", "启动")}
    ${contextMenuButton("launch-admin", "shield-check", "以管理员身份运行", { disabled: !canElevate, title: canElevate ? "" : "此快捷方式不支持管理员启动" })}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("locate", "folder-open", "打开文件位置", { disabled: !fileTarget })}
    ${contextMenuButton("copy-path", "copy", "复制目标路径", { disabled: !target })}
    ${contextMenuButton("pin", item.pinned ? "pin-off" : "pin", item.pinned ? "取消固定" : "固定到最前")}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("category-list", "folder-input", "移动到分类", { trailingIcon: "chevron-right" })}
    ${contextMenuButton("rename", "pencil", "重命名")}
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
  const menu = document.querySelector("#shortcutMenu");
  if (event.key === "Escape" && menu && !menu.hidden) {
    event.preventDefault();
    closeShortcutMenu();
    return;
  }
  // 热键输入框在设置页，回车即提交（blur 触发 change），不必等鼠标移开。
  if (event.key === "Enter" && event.target?.id === "settingHotkey") {
    event.preventDefault();
    event.target.blur();
    return;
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

  if (target?.classList?.contains("launcher-result") && (event.key === "Enter" || event.key === " ")) {
    event.preventDefault();
    await runShortcutAction("launch", Number(target.dataset.id));
    return;
  }

  if (target?.id !== "searchBox") return;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    if (!state.shortcuts.length) return;
    const direction = event.key === "ArrowDown" ? 1 : -1;
    if (state.activeIndex < 0) state.activeIndex = direction > 0 ? 0 : state.shortcuts.length - 1;
    else state.activeIndex = (state.activeIndex + direction + state.shortcuts.length) % state.shortcuts.length;
    renderLauncherResults();
    focusSearchEnd();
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
    } else {
      state.searchOpen = false;
      render();
    }
    return;
  }
  if (event.key === "Enter" && state.shortcuts[state.activeIndex]) {
    event.preventDefault();
    await runShortcutAction("launch", Number(state.shortcuts[state.activeIndex].id));
  }
}

async function runShortcutAction(action, id, value = "") {
  const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === id);
  if (action === "launch") {
    await LaunchShortcut(id);
    await shortcutLaunched(item);
    showToast("已启动");
  } else if (action === "launch-admin") {
    await LaunchShortcutAsAdmin(id);
    await shortcutLaunched(item);
    showToast("已请求管理员启动");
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
    showToast("已移除");
  }
}

async function shortcutLaunched(item) {
  if (item) item.runCount = Number(item.runCount || 0) + 1;
  if (state.sortBy === "count") await loadShortcuts();
  else renderLauncherResults();
  focusSearchEnd();
}

function shortcutTarget(item) {
  return String(item?.exePath || item?.lnkPath || (item?.sourceType === "uwp" ? item?.args : "") || "").trim();
}

function openShortcutDialog({ title, message = "", value = null, confirmLabel = "确定", danger = false, icon = "alert-triangle" }) {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return Promise.resolve(null);
  const hasInput = value !== null;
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
      }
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
    const finish = (value) => {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      document.removeEventListener("keydown", onKeyDown, true);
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
      }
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
  const confirmed = await openShortcutDialog({
    title: `删除分类“${name}”？`,
    message: "该分类中的快捷方式会回到默认分类，不会丢失。",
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
  state.dedupGroups = (await AnalyzeDuplicates(state.dedupThreshold)).groups || [];
  render();
  showToast(`发现 ${state.dedupGroups.length} 组`);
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
  await refreshAll();
  await analyzeDuplicates();
  showToast(`已清理 ${count} 项`);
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

function renderLauncherResults() {
  const results = document.querySelector(".launcher-results");
  if (!results) {
    render();
    return;
  }
  results.setAttribute("aria-busy", String(state.loading));
  results.innerHTML = shortcutResultsMarkup();
  document.querySelector(".launcher-searchbox")?.classList.toggle("is-loading", state.loading);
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

function handleWindowResize() {
  closeShortcutMenu();
  if (state.view === "quick") {
    requestAnimationFrame(() => observeShortcutIcons(state.shortcutRequest));
  }
}

function openSearch() {
  if (state.view !== "quick") return;
  state.searchOpen = true;
  render();
  focusSearchEnd();
}

async function toggleTheme() {
  state.theme = state.theme === "dark" ? "light" : "dark";
  document.documentElement.dataset.theme = state.theme;
  renderShell();
  try {
    await persistSetting("theme", state.theme);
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
  }[value] || value || "未知来源";
}

function scanPathLabel(item) {
  return String(item?.exePath || item?.lnkPath || item?.args || "").trim();
}

function options(values, selected) {
  return (values || []).map((value) => `<option ${value === selected ? "selected" : ""}>${esc(value)}</option>`).join("");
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

function showToast(message, type = "success") {
  state.toast = message;
  state.toastType = type;
  renderToast();
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => {
    state.toast = "";
    renderToast();
  }, 2600);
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
    ? `<i data-lucide="${isError ? "alert-triangle" : "check-circle-2"}"></i><span></span>`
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
