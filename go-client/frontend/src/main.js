import "./style.css";
import "./plugins.css";
import "./bluetooth.css";
import { bindHomeTheme } from "./home-theme.js";
import "./prism.css";
import "./preferences.css";
import "./desktop-scenes.css";
import "./scan.css";
import {scanScope, reconcileScan, scanPayload, markAdded} from "./scan-model.js";
import { bindDesktopMap } from "./desktop-map.js";
import {
  Bookmark, NotebookPen, Volume2, VolumeX, ClipboardList, ChartNoAxesColumn, ImagePlus,
  Languages, UserRoundCog, FileSearch, PanelsTopLeft, MonitorCog, ListChecks, PanelLeft, FolderSync,
  Gamepad2,
  MessageSquare,
  Wrench,
  BriefcaseBusiness,
  Bot,
  BrainCircuit,
  Cable,
  Eye,
  Plug,
  Puzzle,
  LayoutDashboard,
  AlertTriangle,
  ArrowDownUp,
  ArrowLeft,
  CheckCircle2,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  ArrowLeftRight,
  Delete,
  CopyCheck,
  Database,
  FileOutput,
  FolderInput,
  FolderOpen,
  HardDrive,
  Info,
  LayoutGrid,
  Maximize2,
  Minimize2,
  Monitor, Activity, Scaling,
  Minus,
  Palette,
  Undo2,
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
  // Keyboard：右键菜单「设置热键…」的图标（v1.4.5 起就引用了，但没登记进图标表，一直画不出来）。
  Keyboard,
  Calculator,
  Globe,
  Terminal,
  Ruler,
  FolderSearch,
  SearchX,
  AppWindow,
  Tag,
  Trash2,
  X,
  // v1.7.0：桌面格子 / 鼠标边角 / 自动更新用到的图标。
  Grid3x3,
  MousePointer2,
  RotateCcw,
  CloudDownload,
  CornerUpLeft,
  ExternalLink,
  PanelBottom,
  // 一直在用、却没登记进图标表（画不出来）的三个：分类「上移」、表格「上一页」、关于页「退出程序」。
  ChevronUp,
  ChevronLeft,
  Power,
  // v1.8.0：桌面页的「查看桌面」、扫描结果里的分类、帮助浮层。
  MonitorDown,
  Tags,
  HelpCircle,
  // v1.9.0：桌面小组件（时钟 / 万年历 / 天气 / 蓝牙电量）。
  Clock,
  Bluetooth,
  Headphones,
  Mouse,
  Smartphone,
  Speaker,
  CalendarDays,
  CloudSun,
  Cloud,
  CloudRain,
  CloudSnow,
  CloudFog,
  CloudLightning,
  FileText,
  Folder,
  MapPin,
  History,
  LockKeyhole,
  LockKeyholeOpen,
  Film,
  Images,
  Archive,
  createIcons,
} from "lucide";
import { ClipboardSetText, EventsOn, OnFileDrop, WindowHide, WindowIsMaximised, WindowMinimise, WindowToggleMaximise, Quit } from "../wailsjs/runtime/runtime";
import { BRAND_MARK } from "./brand.js";
import { launcherSections, smartHint, validSort } from "./sections.js";
import { convertUnits, evaluateExpression, fillSearchTemplate, looksLikeWebURL, searchQuery, SEARCH_ENGINES, searchEngineName, searchURL, webAddress, withThousands } from "./calc.js";
import { PANEL_PLUGIN, WIDGET_PLUGIN, materialBar, tileMaterial, tileColorVars, isTileColor, pluginIcon, pluginNav, pluginPin, readPluginPins, pluginName, pluginFeatures, filterPlugins, pluginRows, pluginPermissionText, pluginStorePage, pluginViewID } from "./plugins.js";
import { enabled, extensionFrame, extensionHost, pluginActions, pluginSearches, bookmarkResults } from "./extensions/host.js";
import { SMART_PANELS, tilePositionButtons, bindWidgets, handleWidgetBluetooth, nextBluetoothPage, handleWidgetWeather, loadSystemTheme, pickWidgetCity, refreshWidgetWeatherAction, saveWidgetSettings, searchWidgetCityAction, syncSystemTheme, tickWidgetClocks, widgetsMapMarkup, widgetsPanel } from "./widgets.js";
import {
  AIClassify,
  AddScanResults,
  AnalyzeDuplicates,
  AppendListValue,
  AutoClassify,
  BackupDatabase,
  BatchDeleteShortcuts,
  BatchMoveShortcuts,
  CancelScan,
  CheckShortcutTarget,
  CheckForUpdate,
  CleanOldBackups,
  CreateCategory,
  DeleteCategory,
  DeleteShortcut,
  ExportData,
  GenerateShortcutsFromScan,
  GetUpdateState,
  InstallUpdate,
  AddManualShortcut,
  AddSystemCommands,
  AddWebSearch,
  GetAISettings,
  GetAutoStart,
  GetBrokenShortcuts,
  GetCategories,
  GetCategoryCounts,
  GetDesktopFenceState,
  SetDesktopTile,
  SetDesktopTileStyle,
  PlaceDesktopTile,
  ListPlugins,
  ManagePlugin,
  PreviewPluginFile,
  RefreshPluginCatalog,
  SetCompactPanel,
  SetDesktopPanelSource,
  SetPluginSource,
  PickDirectory,
  GetHotCornerSettings,
  GetIconBase64,
  GetOverview,
  GetSettingsBundle,
  GetShortcutTarget,
  GetTaskbarPinState,
  ImportData,
  ImportDroppedFiles,
  LaunchCategory,
  LaunchShortcut,
  LaunchShortcutAsAdmin,
  ListBackups,
  ListShortcuts,
  ListWebSearches,
  ListOpenWindows,
  LogFrontend,
  MoveCategory,
  OrganizeDesktopIcons,
  OpenBackupsDir,
  OpenFileLocation,
  OpenConfigDir,
  OpenLogsDir,
  OpenURL,
  PeekDesktop,
  OpenPath,
  RunCommand,
  SearchFiles,
  ActivateWindow,
  PauseHotkeys,
  PreviewOutputShortcuts,
  RemoveDuplicateShortcuts,
  RenameCategory,
  ResetDatabase,
  ResetWindowPosition,
  ResolveOutputPath,
  ReorderShortcuts,
  RestoreBackup,
  RestoreDesktopIconLayout,
  SaveAISettings,
  SaveDesktopWidgetSettings,
  SearchWeatherCity,
  RefreshWidgetWeather,
  GetSystemTheme,
  SaveHotCornerSettings,
  SaveOutputPath,
  SaveSettingsBundle,
  ScanProgramsReport,
  ScanCandidate,
  ScanLibraryMatches,
  PreviewDesktopMigration,
  MigrateDesktopWithVisibility,
  GetDesktopIconsVisible,
  SetDesktopIconsVisible,
  RefreshDesktopIcons,
  RestoreDesktopMigration,
  SetAlwaysOnTop,
  SetDesktopFenceColumns,
  SetDesktopFenceEnabled,
  SetAutoStart,
  SetWindowTheme,
  UndoDeleteShortcut,
  SetShortcutHotkey,
  SetShortcutPinned,
  SetTaskbarPinned,
  SystemCommands,
  TestAISettings,
  UpdateShortcutAliases,
  UpdateShortcutCategory,
  UpdateShortcutName,
  UpdateShortcutTarget,
  OpenOutputDir,
  OpenUpdatePage,
  DownloadUpdate,
  PickOutputFolder,
  PickShortcutFile,
  RevealPath,
  GetDataStats,
  UndoDeleteShortcuts,
  VacuumDatabase,
} from "../wailsjs/go/main/App";

const ACTION_ICONS = {
  Bookmark, NotebookPen, Volume2, VolumeX, ClipboardList, ChartNoAxesColumn, ImagePlus,
  Languages, UserRoundCog, FileSearch, PanelsTopLeft, MonitorCog, ListChecks, PanelLeft, FolderSync,
  Gamepad2,
  MessageSquare,
  Wrench,
  BriefcaseBusiness,
  AlertTriangle,
  ArrowDownUp,
  ArrowLeft,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  ArrowLeftRight,
  Delete,
  CopyCheck,
  Database,
  FileOutput,
  FolderInput,
  FolderOpen,
  HardDrive,
  Info,
  LayoutGrid,
  Maximize2,
  Minimize2,
  Monitor, Activity, Scaling,
  Minus,
  Palette,
  Undo2,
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
  Bot,
  BrainCircuit,
  Cable,
  Eye,
  Plug,
  Puzzle,
  LayoutDashboard,
  Trash2,
  X,
  Keyboard,
  Calculator,
  Globe,
  Terminal,
  Ruler,
  FolderSearch,
  SearchX,
  AppWindow,
  Grid3x3,
  MousePointer2,
  RotateCcw,
  CloudDownload,
  CornerUpLeft,
  ExternalLink,
  PanelBottom,
  ChevronUp,
  ChevronLeft,
  Power,
  MonitorDown,
  Tags,
  HelpCircle,
  Clock,
  Bluetooth,
  Headphones,
  Mouse,
  Smartphone,
  Speaker,
  CalendarDays,
  CloudSun,
  Cloud,
  CloudRain,
  CloudSnow,
  CloudFog,
  CloudLightning,
  FileText,
  Folder,
  MapPin,
  History,
  LockKeyhole,
  LockKeyholeOpen,
  Film,
  Images,
  Archive,
};

const DESKTOP_VIEW = "desktop";
const WIDGET_VIEW = "widgets";
const isPluginView = (view = state.view) => [DESKTOP_VIEW, WIDGET_VIEW, "extension"].includes(view);
const currentPlugin = () => state.plugins?.find(item => item.enabled && !item.issue && item.info.id === state.pluginID);

bindWidgets({ get state() { return state; }, esc: (value) => esc(value), render, drawActionIcons, showToast, readableError, loadFenceState, loadSystemTheme, WIDGET_VIEW, SaveDesktopWidgetSettings, RefreshWidgetWeather, SearchWeatherCity, GetSystemTheme });

const LAUNCHER_LAYOUTS = { top: "顶部菜单", left: "左侧菜单", minimal: "极简面板" };
const PANEL_HOTKEYS = [
  ["hotkey", "唤出 / 收起面板", "Ctrl+Alt+G"],
  ["hotkey_hide", "收起面板", "Ctrl+Alt+H"],
  ["hotkey_search", "唤出搜索", "Ctrl+Alt+K"],
];

const SETTINGS_VIEWS = [
  ["settings", "常规", "settings"],
  ["appearance", "首页主题", "palette"],
  ["library", "快捷方式", "layout-grid"],
  ["scan", "扫描程序", "scan-search"],
  ["dedup", "清理去重", "copy-check"],
  ["rules", "扫描规则", "sliders-horizontal"],
  ["plugins", "插件", "puzzle"],
  ["corners", "鼠标边角", "mouse-pointer-2"],
  ["ai", "AI 模型", "bot"],
  ["data", "数据管理", "database"],
  ["about", "关于", "info"],
];

const state = {
  view: "quick",
  // 「AI 模型」页：后端从不回传密钥本身，只有有没有、尾号是什么。
  ai: { baseUrl: "", model: "", hasKey: false, keyHint: "" },
  shortcuts: [],
  categories: ["全部", "默认"],
  categoryCounts: {},
  sections: [],
  overview: null,
  settings: null,
  scanResults: [],
  outputPreview: [],
  dedupGroups: [],
  selectedCategory: "全部",
  query: "",
  sortBy: "name",
  outputPath: "",
  outputDraft: null,
  dedupThreshold: 0.6,
  busy: false,
  toast: "",
  toastType: "success",
  error: "",
  activeIndex: -1,
  loading: false,
  // 桌面格子的现状（后端 GetDesktopFenceState），和整理 / 恢复过程中的进度。
  plugins: null,
  pluginID: "",
  pluginBusy: "",
  pluginError: "",
  pluginFilter: "installed",
  pluginStatus: "all",
  pluginScroll: 0,
  pluginNavScroll: 0,
  pluginGroup: "all",
  pluginQuery: "",
  pluginPins: readPluginPins(),
  toolItem: "",
  lang: "zh-CN",
  shortcutStyles: new Map(),
  styleRevision: 0,
  fence: null,
  fenceBusy: null,
  fencePreview: false,
  fenceAdvanced: false,
  // 桌面小组件：城市搜索的候选、搜索 / 取天气中、报错，和预览里时钟上一次画出的字。
  widgetCityResults: [],
  widgetCityQuery: "",
  widgetCityBusy: false,
  widgetCityError: "",
  weatherBusy: false,
  weatherError: "",
  widgetClockKey: "",
  rulesDraft: null,
  // 「快捷方式」页那张表的全量列表（启动页上的列表是筛过、搜过的）。
  libraryRows: null,
  fenceGroupState: {},
  corner: null,
  // 「关于」页的更新：status 是 idle / checking / available / current / staged / downloading / installing / error。
  update: { status: "idle", info: null, progress: null, message: "", current: "", staged: false, autoCheck: false },
  scanProgress: null,
  scanStopping: false,
  iconCache: {},
  shortcutRequest: 0,
  iconSize: 44,
  theme: "light",
  themeSetting: "light",
  // 系统（Windows）的浅色 / 深色：桌面图层按它配色，桌面页的小组件预览也照它画。
  systemTheme: "light",
  hideOnBlur: false,
  hideOnBlank: true,
  layout: "top",
  searchOpen: false,
  closeAction: "exit",
  minimizeAction: "taskbar",
  hotkeyEnabled: true,
  tableQuery: "",
  tablePage: 1,
  dedupBusy: false,
  autostart: false,
  alwaysOnTop: false,
  broken: null,
  brokenScanning: false,
  backups: [],
  searchHistory: [],
  rowSelection: new Set(),
  dragId: null,
  includeStartMenu: true,
  includeUWP: false,
  includeDesktop: false,
  includeLinks: true,
  scanPath: null,
  scanFilter: "",
  scanPage: 1,
  scanSource: "",
  scanStatus: "all",
  scanSummary: "",
  scanFinished: false,
  scanWriting: false,
  desktopOperation: "",
  desktopVisibilityBusy: false,
  scanRequest: "",
  scanAlsoAdd: false,
  dataStats: null,
  // 运行期集合：折叠的去重组、正在启动的条目。
  dedupCollapsed: new Set(),
  dedupChecked: new Set(),
  launching: new Set(),
  // 「输入即搜」缓冲是否正接管搜索词：接管期间继续追加字母，否则首个字母替换旧搜索词。
  bufferOwnsQuery: false,
  toastAction: null,
  // 原生对话框 / UAC 提示抢走焦点期间，失焦自动隐藏必须让路。
  nativeDialogOpen: false,
  // 启动过应用后置位：窗口重新获得焦点时再刷新「最近使用」顺序，
  // 避免图标在用户鼠标下方挪位（连点第二下会点到别的应用）。
  launchDirty: false,
  // 系统命令库（关机、锁屏、任务管理器……）：「添加系统命令」对话框和执行前的确认提示都从这里取定义。
  systemCommands: [],
  systemCommandsById: {},
  // 「已运行则切到窗口」：再启动已经开着的程序时切到它的窗口，而不是再开一个。
  focusRunning: false,
  // 呼出位置：remember / cursor / center（见后端 popupWindowPosition）。
  popupPosition: "remember",
  hideLabels: false,
  keepSearch: false,
  showLogo: true,
  searchEngine: "bing",
  // 关键字搜索：网址带 {q} 的网页快捷方式（「添加网页搜索」加的），别名就是它的关键字。
  webSearches: [],
  // 文件搜索（Everything）不可用的时刻：到这一刻为止不再去问它（毫秒时间戳，0 表示可用）。
  fileSearchUnavailableUntil: 0,
  fileSearchNote: "",
};

// 搜索历史存 localStorage，换数据库也不丢。

// 扫描/去重结果经 sessionStorage 在切页与重启间保留（会话级，关窗即清）。
const scanCacheKey = "ggdesk_scan_results_session";
const dedupCacheKey = "ggdesk_dedup_groups_session";
let scanSaveTimer;
let scanIconObserver = null;
let scanIconTimer = 0;
function persistScanSession(immediate = false) {
  clearTimeout(scanSaveTimer);
  if (state.busy) return;
  const save = () => {
    try {
      sessionStorage.removeItem(scanCacheKey);
      if (state.scanResults.length) sessionStorage.setItem(scanCacheKey, JSON.stringify(state.scanResults));
    } catch (_) {}
  };
  if (immediate || !state.scanResults.length) save();
  else scanSaveTimer = setTimeout(save, 200);
}
function restoreScanSession() {
  if (state.busy || state.scanResults.length || state.scanFinished) return;
  try {
    const cached = JSON.parse(sessionStorage.getItem(scanCacheKey) || "[]");
    if (Array.isArray(cached) && cached.length) {
      state.scanResults = cached;
      state.scanFinished = true;
    }
  } catch (_) {}
}
function persistDedupSession() {
  try { sessionStorage.setItem(dedupCacheKey, JSON.stringify(state.dedupGroups)); } catch (_) {}
}
function restoreDedupSession() {
  if (state.dedupGroups.length) return;
  try {
    const cached = JSON.parse(sessionStorage.getItem(dedupCacheKey) || "[]");
    if (Array.isArray(cached) && cached.length) state.dedupGroups = cached;
  } catch (_) {}
}

// 去重页的勾选只认 state：默认按建议勾选待清理项，渲染、计数、按钮状态都从它来。
function resetDedupChecked() {
  state.dedupChecked = new Set(
    state.dedupGroups.flatMap((group) => group.items)
      .filter((item) => !item.keep)
      .map((item) => Number(item.id)),
  );
}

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
  homeTheme.repaint();
  // 桌面图层跟着系统（应用里的浅色 / 深色）画：小组件预览要用系统那一边的颜色。只在颜色对不上时问一次。
  if (resolved !== state.systemTheme) syncSystemTheme();
  // 玻璃窗体的底色由系统绘制，得单独通知它跟着应用内的外观走；
  // 页面刚加载、后端还没就绪时这次调用会落空，启动时后端会按保存的设置自己补上。
  try {
    SetWindowTheme(state.themeSetting);
  } catch (_) {
    // 就绪前调用失败不影响页面主题。
  }
}

// 主题 / 图标尺寸在后端设置回来之前先用本地副本，消除首屏闪白和网格跳动。
const earlyThemeKey = "ggdesk_theme";
const earlyIconSizeKey = "ggdesk_icon_size";

function restoreEarlyPreferences() {
  try {
    const saved = localStorage.getItem(earlyThemeKey);
    state.themeSetting = ["light", "dark", "system"].includes(saved) ? saved : "light";
  } catch (_) {
    state.themeSetting = "light";
  }
  applyTheme(resolveTheme(state.themeSetting));
  state.systemTheme = resolveTheme(state.themeSetting);
  syncSystemTheme();
  try {
    const layout = localStorage.getItem("ggdesk-layout");
    if (Object.hasOwn(LAUNCHER_LAYOUTS, layout)) state.layout = layout;
    state.keepSearch = localStorage.getItem("ggdesk-keep-search") === "true";
    state.showLogo = localStorage.getItem("ggdesk-show-logo") !== "false";
    const size = Number(localStorage.getItem(earlyIconSizeKey));
    if (Number.isFinite(size) && size > 0) state.iconSize = Math.max(36, Math.min(64, size));
  } catch (_) {
    // 读不到就用默认值。
  }
}

function rememberEarlyPreferences() {
  try {
    localStorage.setItem(earlyThemeKey, state.themeSetting);
    localStorage.setItem(earlyIconSizeKey, String(state.iconSize));
    localStorage.setItem("ggdesk-layout", state.layout);
    localStorage.setItem("ggdesk-keep-search", String(state.keepSearch));
    localStorage.setItem("ggdesk-show-logo", String(state.showLogo));
  } catch (_) {
    // 隐私模式等场景写不进去就算了。
  }
}

let iconObserver = null;
const visibleIconSlots = new Map();
let iconQueue = [];
const iconQueued = new Set();
const iconLoading = new Set();
let iconPumpRunning = false;

// 液态玻璃：一块会滑动的「透镜」垫在悬停或键盘选中的图标下面。
// boot() 在模块求值期间就会同步触发首次渲染，所以这几项必须先于它声明。
let lensTile = null;            // 透镜此刻罩着的图标
let lensFollowsPointer = false; // 鼠标最后动过就跟着悬停走，否则跟着键盘选中项走
const tileLens = document.createElement("div");
tileLens.className = "tile-lens";
tileLens.setAttribute("aria-hidden", "true");

// 玻璃提示层（实现在后面的「玻璃提示层」一节）：同样在首次渲染里挂到 body 上，先于 boot() 声明。
const glassTip = document.createElement("div");
glassTip.className = "glass-tip";
glassTip.setAttribute("role", "tooltip");
let glassTipTarget = null;
let glassTipTimer = 0;

const app = document.querySelector("#app");
const api = (name, ...args) => window.go.main.App[name](...args);
const toolOn = key => enabled(state,key);
const hasToolTiles = () => state.view === "tool" && Boolean(currentPlugin()?.tiles?.length);
const extensions = extensionHost(state, {
  api, esc, error:readableError, toast:showToast, dialog:openShortcutDialog, native:withNativeDialog,
  copy:ClipboardSetText, icons:drawActionIcons, rerender:renderShell, drawToolTiles,
  getSetting:key => state.settings?.settings?.[key],
  async saveSetting(key,value) {
    await persistSetting(key,value);
    if (key === "launcher_sort_by") state.sortBy = value;
  },
  refresh:() => setView("quick"),
  hasRulesDraft: rulesDirty,
  reloadSettings: async () => { state.rulesDraft = null; await loadSettings(); },
  clearIconCache: () => { resetIconWork(); state.iconCache = {}; },
  startShortcut: item => runShortcutAction("launch",Number(item.id),"",item),
  runAs: item => runShortcutAction("launch-as-user",Number(item.id),"",item),
  pickDirectory:() => withNativeDialog(() => PickDirectory("选择工作目录")),
  updateStyle:loadStyles, shortcutIcon, shortcutStyle:id => state.shortcutStyles.get(id),
});

let viewGeneration = 0;
let styleRequest = 0;
async function loadStyles() {
  const token = ++styleRequest;
  const styles = new Map();
  if (toolOn("customize")) {
    for (const row of await api("ListShortcutStyles") || []) styles.set(row.id,row);
  }
  if (token !== styleRequest) return;
  for (const key of Object.keys(state.iconCache)) if (key.startsWith("override:")) delete state.iconCache[key];
  state.shortcutStyles = styles;
  state.styleRevision++;
}

async function shortcutIcon(item) {
  if (item.id > 0 && state.shortcutStyles.get(item.id)?.hasIcon) {
    const image = await api("ShortcutIconOverride",item.id);
    if (image) return image;
  }
  return GetIconBase64(item.exePath || "",item.lnkPath || "",item.sourceType || "",item.name || "");
}

function drawToolTiles() {
  const slot = app.querySelector("[data-tool-desktop]");
  const entry = currentPlugin();
  if (!slot || !hasToolTiles() || !entry) return;
  const open = slot.querySelector("details")?.open ?? (state.pluginID === "ggdesk.monitor");
  const heading = state.lang === "en-US" ? "Desktop tiles" : "桌面显示";
  slot.innerHTML = `<details class="ext-note-settings" ${open ? "open" : ""}>
    <summary><i data-lucide="monitor"></i>${heading}<i data-lucide="chevron-down"></i></summary>
    ${state.fence?.supported && !state.fence.error ? materialBar(state.fence,entry,esc) : ""}
    ${smartPanelList(state.fence, state.fence?.supported && !state.fence?.error, entry)}
    ${state.fence?.supported && !state.fence.error ? `<div class="desktop-map-panel">${desktopMapMarkup(state.fence)}</div>` : ""}
  </details>`;
  drawActionIcons();
}

function renderPluginRows() {
  const list = app.querySelector(".ext-list");
  if (!list) return;
  list.innerHTML = pluginRows(state,esc);
  list.closest(".settings-content").scrollTop = 0;
  drawActionIcons();
}

async function openPlugin(id,itemID="") {
  const entry = state.plugins?.find(p => p.info.id === id);
  if (!entry?.enabled || entry.issue) {
    state.pluginFilter = entry?.installed ? "installed" : "all";
    state.pluginQuery = id;
    state.pluginStatus = state.pluginGroup = "all";
    return setView("plugins");
  }
  if (id === "ggdesk.system") return addSystemCommandsAction();
  if (id === "ggdesk.web") return openWebSearchDialog();
  const prefix = {"ggdesk.files":"? ", "ggdesk.switcher":"@ ", "ggdesk.command":"> "};
  if (Object.hasOwn(prefix,id)) {
    state.query = prefix[id];
    state.activeIndex = -1;
    state.searchOpen = true;
    const ready = setView("quick");
    openSearch();
    const input = app.querySelector("#searchBox");
    input?.setSelectionRange(state.query.length,state.query.length);
    return ready;
  }
  state.pluginID = id;
  state.toolItem = itemID;
  return setView(pluginViewID(id));
}

let brandLogoCount = 0;
const homeTheme = bindHomeTheme(app, { state, esc, iconKey, brandLogo, showToast, readableError, setView });
const cancelPlacement = bindDesktopMap(app, {
  editable: () => (isPluginView() || hasToolTiles()) && !showingFencePlan(state.fence) && !state.fenceBusy && !state.fence?.widgetsBusy,
  fence: () => state.fence,
  place: (kind,x,y) => updateDesktopTile(() => PlaceDesktopTile(kind,x,y)),
});
// 首屏就把主题和图标尺寸恢复成上次的值：等后端设置回来再切，深色用户会先闪一下白。
restoreEarlyPreferences();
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
  maybeShowWelcome();
}

// 搜索框独立于结果网格：
// 打字过程中只刷新结果网格，输入框、光标和输入法的组字状态都不会被打断。
function searchBoxMarkup() {
  return `
    <div class="launcher-search ${state.query ? "has-value" : ""}" role="search">
      <i class="launcher-search-icon" data-lucide="search"></i>
      <input id="searchBox" autocomplete="off" spellcheck="false" value="${esc(state.query)}" placeholder="搜索应用和文件夹" aria-label="搜索快捷方式" title="支持名称、拼音、别名和路径">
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
    </div>`;
}

function titlebarSections() {
  if (isSettingsView(state.view)) {
    return `<button class="titlebar-btn" data-view="quick" title="返回主页" aria-label="返回主页"><i data-lucide="arrow-left"></i></button>
      <strong class="settings-caption">设置</strong>`;
  }
  return `<button class="titlebar-btn titlebar-settings" data-view="settings" title="设置" aria-label="设置"><i data-lucide="settings"></i></button>
    <button class="titlebar-btn" id="openSearch" title="搜索" aria-label="搜索" aria-controls="searchBox"><i data-lucide="search"></i></button>`;
}

function applyLauncherLayout() {
  app.dataset.layout = state.layout;
  app.classList.toggle("keep-search", state.keepSearch && state.layout !== "minimal" && state.view === "quick");
  app.classList.toggle("searching", state.view === "quick" && (state.searchOpen || Boolean(state.query)));
}

// isSettingsView 报告一个视图是不是设置中心里的一页（左边有导航栏的那些）。
function isSettingsView(view) {
  return view === "tool" || isPluginView(view) || SETTINGS_VIEWS.some(([id]) => id === view);
}

// 品牌标识：两个 G 互扣的字母标，内联成 SVG（几何见 build/brand-logo/）。
// 同一页里可能出现多份（标题栏 + 关于页），而重绘还会再来一遍，所以渐变的 id 每次都换成唯一的。
function brandLogo(variant = "ui", className = "") {
  const uid = `gg-brand-${++brandLogoCount}-`;
  return BRAND_MARK[variant]
    .replace(/id='/g, `id='${uid}`)
    .replace(/url\(#/g, `url(#${uid}`)
    .replace("<svg ", `<svg class="brand-logo ${className}" role="img" aria-label="GGDesk" `);
}

function syncBrand() {
  const slot = app.querySelector(".titlebar-left");
  const mark = slot?.querySelector(".launcher-mark");
  if (!state.showLogo) mark?.remove();
  else if (slot && !mark) {
    const before = slot.querySelector(".settings-caption");
    const logo = brandLogo("ui","launcher-mark");
    if (before) before.insertAdjacentHTML("beforebegin",logo);
    else slot.insertAdjacentHTML("afterbegin",logo);
  }
  const control = app.querySelector("#settingShowLogo");
  if (control) control.checked = state.showLogo;
  if (state.view === "appearance") homeTheme.sync();
}

function renderShell() {
  cancelPlacement();
  // 当前在哪一页挂在 #app 的类名上（view-quick / view-scan …）：各页的专属样式（比如扫描页撑满窗口、结果列表自己滚动）靠它。
  app.className = `view-${state.view}`;
  applyLauncherLayout();
  app.innerHTML = `
    <header class="titlebar">
      <div class="titlebar-left">
        ${titlebarSections()}
        ${state.alwaysOnTop ? `<span class="titlebar-flag" title="窗口置顶中"><i data-lucide="pin"></i></span>` : ""}
      </div>
      ${state.view === "quick" ? `<div class="titlebar-center">${searchBoxMarkup()}</div>` : ""}
      <div class="titlebar-right">
        <button class="titlebar-btn" id="toggleTheme" title="${state.themeSetting === "system" ? "外观跟随系统（点击切换为手动）" : "切换深浅色"}" aria-label="切换深浅色"><i data-lucide="${state.themeSetting === "system" ? "monitor" : state.theme === "dark" ? "sun" : "moon"}"></i></button>
        <span class="titlebar-divider"></span>
        <button class="titlebar-btn win-ctrl" data-window="min" title="${state.minimizeAction === "tray" ? "最小化到托盘" : "最小化"}" aria-label="${state.minimizeAction === "tray" ? "最小化到托盘" : "最小化"}"><i data-lucide="minus"></i></button>
        <button class="titlebar-btn win-ctrl" data-window="max" title="最大化" aria-label="最大化"><i data-lucide="maximize-2"></i><i data-lucide="minimize-2"></i></button>
        <button class="titlebar-btn win-ctrl close" data-window="close" title="${state.closeAction === "hide" ? "最小化到托盘" : "关闭"}" aria-label="${state.closeAction === "hide" ? "最小化到托盘" : "关闭"}"><i data-lucide="x"></i></button>
      </div>
    </header>
    <div class="body">
      <main class="main ${state.view === "quick" ? "main-quick" : "main-settings"} view-${state.view}">
        <div id="view"></div>
      </main>
    </div>
    <div id="shortcutMenu" class="shortcut-menu" role="menu" hidden></div>
    <div id="shortcutDialog" class="shortcut-dialog" hidden></div>
    <div id="toast" class="toast"></div>
    ${homeTheme.previewBar()}
  `;
  if (!renderShell.bound) {
    app.addEventListener("click", handleClick);
    app.addEventListener("change", handleChange);
    const delayedInput = debounce(handleInput, 120);
    app.addEventListener("input", (event) => {
      if (event.target.id === "pluginSearch") {
        state.pluginQuery = event.target.value;
        renderPluginRows();
        return;
      }
      if (event.target.type === "range") updateRangeFill(event.target);
      if (event.target.matches(".list-editor,[data-rule-size]")) {
        captureRulesDraft();
        return;
      }
      if (event.target.id === "scanPath") {
        state.scanPath = event.target.value;
        syncScanSources();
        return;
      }
      if (event.target.id === "outputPathInput") {
        state.outputDraft = event.target.value;
        return;
      }
      if (event.target.id === "scanFilter") {
        state.scanFilter = event.target.value;
        state.scanPage = 1;
        renderScanResults({resetScroll:true});
        return;
      }
      if (event.target.id === "settingsSearch") {
        filterSettings(event.target);
        return;
      }
      if (event.target.id === "searchBox") {
        state.searchOpen = true;
        state.query = event.target.value;
        state.bufferOwnsQuery = false;
        syncSearchChrome();
      }
      delayedInput(event);
    });
    app.addEventListener("input", (event) => {
      if (event.target.id === "widgetCityInput") state.widgetCityQuery = event.target.value;
    });
    app.addEventListener("contextmenu", handleContextMenu);
    // 图标下的透镜：鼠标在网格里动就跟悬停走，离开网格回到键盘选中项。
    app.addEventListener("pointermove", trackTileLensPointer);
    app.addEventListener("pointerover", trackTileLensPointer);
    app.addEventListener("pointerout", releaseTileLensPointer);
    // 热键录制框聚焦时给「按下组合键…」提示，失焦还原。
    app.addEventListener("focusin", (event) => {
      if (event.target?.matches?.("[data-panel-hotkey]")) {
        event.target.placeholder = "按下组合键，例如 Ctrl+Alt+G";
        syncHotkeyPause();
      }
      if (event.target?.id === "searchBox") {
        state.searchOpen = true;
        syncSearchChrome();
      }
    });
    app.addEventListener("focusout", (event) => {
      if (event.target?.matches?.("[data-panel-hotkey]")) {
        event.target.placeholder = event.target.dataset.panelHotkey === "hotkey" ? "Ctrl+Alt+G" : "未设置";
        // 焦点落到别处之后再看还录不录制（focusout 时 activeElement 还是旧元素）。
        setTimeout(syncHotkeyPause, 0);
      }
      if (event.target?.id === "searchBox") syncSearchChrome();
    });
    // 切走时窗口失焦不会让录制框触发 focusout，靠窗口自己的焦点变化来暂停 / 恢复。
    window.addEventListener("blur", syncHotkeyPause);
    window.addEventListener("focus", syncHotkeyPause);
    app.addEventListener("dblclick", handleTitlebarDoubleClick);
    // 桌面页上展开着的格子记下来，重画之后还展开着（toggle 事件不冒泡，只能捕获阶段听）。
    app.addEventListener("toggle", (event) => {
      const group = event.target;
      if (group.id === "outputSection" && group.open && group.isConnected) {
        loadOutputPreview(false).catch(error => showToast(readableError(error), "error"));
      }
      if (group.id === "fenceAdvanced") {
        state.fenceAdvanced = group.open;
        if (!group.open && state.fencePreview) {
          state.fencePreview = false;
          updateDesktopMap();
        }
      }
      if (!group.matches?.(".fence-group[data-fence-group]")) return;
      state.fenceGroupState[group.dataset.fenceGroup] = event.newState === "open";
    }, true);
    // 挂在 document 上：焦点落在 body 上（没有任何可聚焦元素）时，打字也要能触发输入即搜。
    document.addEventListener("keydown", handleKeyDown);
    // 小组件的城市搜索框里按回车 = 点「找城市」。
    document.addEventListener("keydown", (event) => {
      if (event.key === "Enter" && event.target?.id === "widgetCityInput") {
        event.preventDefault();
        searchWidgetCityAction().catch((error) => showToast(readableError(error), "error"));
      }
    });
    app.addEventListener("error", handleImageError, true);
    app.addEventListener("scroll", (event) => {
      const menu = app.querySelector("#shortcutMenu");
      if (!menu || menu.hidden) return;
      // scrollIntoView can deliver a delayed scroll after a right-click.
      if (event.target.matches?.(".main-quick") && event.target.scrollTop === Number(menu.dataset.scrollTop)) return;
      if (!event.target.closest?.("#shortcutMenu")) closeShortcutMenu();
    }, true);
    // 带 title 的元素改用玻璃提示层（见 armGlassTip）；提示层挂在 body 上，不随 #app 重绘被冲掉。
    document.body.append(glassTip);
    app.addEventListener("pointerover", armGlassTip);
    app.addEventListener("pointerout", disarmGlassTip);
    app.addEventListener("pointerdown", (event) => {
      hideGlassTip();
      blankPress = event.button === 0 && isLauncherBlank(event.target)
        ? { x: event.clientX, y: event.clientY } : null;
    });
    app.addEventListener("pointercancel", () => { blankPress = null; });
    app.addEventListener("scroll", hideGlassTip, true);
    // 分类条上滚动鼠标滚轮 = 横向滚动（分类多时不用去找滚动条）。
    app.addEventListener("wheel", handleCategoryWheel, { passive: false });
    window.addEventListener("blur", handleWindowBlur);
    window.addEventListener("focus", handleWindowFocus);
    window.addEventListener("resize", handleWindowResize);
    // 扫描进度由后端事件推送，只订阅一次，避免重复绑定导致重复刷新。
    if (typeof EventsOn === "function") {
      EventsOn("scan:progress", handleScanProgress);
      EventsOn("scan:results", handleScanResults);
      // 热键唤出窗口：聚焦搜索框并刷新「最近使用」。
      EventsOn("window:shown", handleWindowShown);
      EventsOn("ai:classify-progress", handleAIClassifyProgress);
      // 整理 / 恢复桌面图标时后端推来的进度。
      EventsOn("fence:progress", handleFenceProgress);
      EventsOn("desktop:error", message => showToast(readableError(message), "error"));
      EventsOn("desktop:confirm", item => {
        if (document.querySelector("#shortcutDialog")?.hidden && systemCommandFor(item)?.confirm) {
          runShortcutAction("launch", Number(item.id), "", item).catch(reportFrontendError);
        }
      });
      EventsOn("desktop:launched", () => { state.launchDirty = true; });
      EventsOn("desktop:moved", updateDesktopPosition);
      // 小组件的天气取到了（或者没取到、手里是一份旧数据）：更新桌面页上的天气预览。
      EventsOn("widgets:weather", handleWidgetWeather);
      EventsOn("widgets:bluetooth", handleWidgetBluetooth);
      // 后台自动检查发现了新版本：提示一声，给个去更新的按钮；不会自己下载。
      EventsOn("update:found", (info) => {
        if (!info || !info.hasUpdate) return;
        state.update = { ...state.update, status: "available", info, current: info.current || state.update.current };
        showToast(`发现新版本 v${info.latest}`, "success", {
          label: "去更新",
          run: () => setView("about").catch((error) => showToast(readableError(error), "error")),
        });
      });
      // 下载 / 安装的进度，一步一个事件。
      EventsOn("update:progress", (progress) => {
        if (!progress || typeof progress !== "object") return;
        handleUpdateProgress(progress);
      });
      // 刚被自动更新换过文件、重新启动了：告诉用户一声。
      EventsOn("update:installed", (notice) => {
        if (!notice || !notice.to) return;
        state.update = { ...state.update, status: "installed", installedFrom: notice.from || "" };
        showToast(`已更新到 v${notice.to}`);
      });
      // 鼠标边角触发了：窗口在前台时给个提示，告诉用户刚才是哪个角做了什么。
      EventsOn("corner:triggered", (notice) => {
        if (notice && typeof notice === "object" && notice.corner) showToast(`${notice.corner}：${notice.action}`, "info");
      });
        // 某条快捷方式自己的热键按下了却没启动成（目标已丢失等）：后端已把窗口叫到前台，这里补一句原因。
        EventsOn("shortcut:launch-failed", handleHotkeyLaunchError);
        // 托盘菜单的「设置」：叫出窗口之后直接进设置页。
        EventsOn("app:navigate", (view) => {
          if (typeof view === "string" && view.startsWith("ggdesk.notes:")) {
            openPlugin("ggdesk.notes", view.slice("ggdesk.notes:".length)).catch(reportFrontendError);
          } else if (typeof view === "string" && view) setView(view).catch((error) => showToast(readableError(error), "error"));
        });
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
    // 只更新预览，不打断城市输入。
    if (typeof setInterval === "function") setInterval(tickWidgetClocks, 10000);
    renderShell.bound = true;
  }
  render();
  if (homeTheme.previewing) homeTheme.bindPreview();
  drawActionIcons();
  syncMaximizeButton();
}

async function refreshAll() {
  const at = viewGeneration;
  state.error = "";
  // 数据可能已变，批量选择里的旧 ID 直接作废。
  state.rowSelection.clear();
  try {
    await Promise.all([
      loadOverview(), loadCategories(), loadSettings(), loadAutoStart(),
      loadPlugins().then(() => Promise.all([loadSystemCommands(), loadWebSearches()])),
    ]);
    syncToolSort();
    if (state.view === "data") await loadBackups();
    if (viewGeneration === at) await loadShortcuts();
    state.outputPath ||= state.settings?.settings?.output_path || "";
    // 表读过了就一直跟着数据走，增删改之后回到「快捷方式」页看到的才是最新的。
    if (state.libraryRows) await loadLibraryRows();
  } catch (error) {
    if (at === viewGeneration) state.error = readableError(error);
  }
  if (at === viewGeneration) render();
}

// 系统命令库读不到不算故障（只是「添加系统命令」里没东西可选、执行前少一句确认文案），所以吞掉错误。
async function loadSystemCommands() {
  try {
    state.systemCommands = toolOn("system") ? (await SystemCommands()) || [] : [];
  } catch (_) {
    state.systemCommands = [];
  }
  state.systemCommandsById = Object.fromEntries(state.systemCommands.map((command) => [command.id, command]));
}

// 关键字搜索列表读不到不算故障（只是「关键字 内容」的直达结果出不来），所以吞掉错误。
async function loadWebSearches() {
  try {
    state.webSearches = toolOn("web") ? (await ListWebSearches()) || [] : [];
  } catch (_) {
    state.webSearches = [];
  }
}

// webSearchFor 匹配「关键字 内容」：搜索词的第一段是某条关键字搜索的关键字、后面还有内容时，
// 返回那条搜索和要搜的内容。
function webSearchFor(query) {
  const parsed = searchQuery(query);
  if (!parsed) return null;
  const entry = [...(toolOn("web") ? state.webSearches : []),...pluginSearches(state.plugins)].find((item) => (item.keywords || []).some((keyword) => keyword.toLowerCase() === parsed.keyword));
  return entry ? { entry, rest: parsed.rest } : null;
}

// 一条快捷方式对应的系统命令定义；不是系统命令时返回 null。
function systemCommandFor(item) {
  const id = String(item?.exePath || "").replace(/^sys:/i, "").toLowerCase();
  return toolOn("system") && item?.sourceType === "system" ? (state.systemCommandsById[id] || null) : null;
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
  if (!state.categories.includes(state.selectedCategory) && state.selectedCategory !== desktopCategory()) {
    state.selectedCategory = "全部";
  }
}

async function loadSettings() {
  state.settings = await GetSettingsBundle();
  homeTheme.restore(state.settings?.settings?.launcher_theme);
  const savedSort = state.settings?.settings?.launcher_sort_by;
  if (validSort(savedSort)) {
    state.sortBy = savedSort;
    syncToolSort();
  }
  state.themeSetting = ["light", "dark", "system"].includes(state.settings?.settings?.theme)
    ? state.settings.settings.theme : "light";
  applyTheme(resolveTheme(state.themeSetting));
  state.hideOnBlur = state.settings?.settings?.hide_on_blur === "true";
  state.hideOnBlank = state.settings?.settings?.hide_on_blank !== "false";
  const layout = state.settings?.settings?.launcher_layout;
  state.layout = Object.hasOwn(LAUNCHER_LAYOUTS, layout) ? layout : "top";
  state.keepSearch = state.settings?.settings?.launcher_keep_search === "true";
  state.showLogo = state.settings?.settings?.launcher_show_logo !== "false";
  applyLauncherLayout();
  // 扫描勾选持久化：上次扫了什么源，下次默认还是什么。
  if (state.settings?.settings?.scan_include_start_menu !== undefined) {
    state.includeStartMenu = state.settings.settings.scan_include_start_menu === "true";
  }
  if (state.settings?.settings?.scan_include_uwp !== undefined) {
    state.includeUWP = state.settings.settings.scan_include_uwp === "true";
  }
  state.includeDesktop = state.settings?.settings?.scan_include_desktop === "true";
  state.includeLinks = state.settings?.settings?.scan_include_links !== "false";
  state.scanPath ??= state.settings?.settings?.last_scan_path || "";
  state.closeAction = state.settings?.settings?.close_action === "hide" ? "hide" : "exit";
  state.minimizeAction = state.settings?.settings?.minimize_action === "tray" ? "tray" : "taskbar";
  // 老配置里没有这个开关，按启用算（和后端一致）。
  state.hotkeyEnabled = state.settings?.settings?.hotkey_enabled !== "false";
  state.alwaysOnTop = state.settings?.settings?.always_on_top === "true";
  const savedIconSize = Number(state.settings?.settings?.launcher_icon_size);
  if (Number.isFinite(savedIconSize)) {
    state.iconSize = Math.max(36, Math.min(64, savedIconSize));
  }
  state.focusRunning = state.settings?.settings?.focus_running === "true";
  state.popupPosition = ["remember", "cursor", "center"].includes(state.settings?.settings?.hotkey_position)
    ? state.settings.settings.hotkey_position : "remember";
  state.hideLabels = state.settings?.settings?.launcher_hide_labels === "true";
  state.searchEngine = SEARCH_ENGINES.some((engine) => engine.id === state.settings?.settings?.search_engine)
    ? state.settings.settings.search_engine : SEARCH_ENGINES[0].id;
  applyLauncherSize();
  // 记一份在本地，下次启动首屏就能用上同样的主题与密度。
  rememberEarlyPreferences();
}

async function loadShortcuts({ preserveLayout = false, anchorId = 0, quiet = false } = {}) {
  const request = ++state.shortcutRequest;
  const at = viewGeneration;
  state.loading = true;
  resetIconWork();
  // quiet：静默刷新，保留现有网格等新数据到了再替换（搜索、回到前台时用，不闪骨架屏）。
  if (quiet && state.view === "quick") {
    document.querySelector(".launcher-results")?.setAttribute("aria-busy", "true");
  } else if (preserveLayout && state.view === "quick") renderLauncherResults();
  else if (state.view === "quick") render();
  try {
    // 带前缀的搜索（> 命令、? 文件、@ 窗口）不去查快捷方式，只出各自的直达结果。
    const mode = searchMode(state.query);
    const query = state.query.trim();
    const listRequest = mode.name === "plain"
      ? ListShortcuts({
        desktopOnly: Boolean(desktopCategory() && state.selectedCategory === desktopCategory()),
        category: state.selectedCategory,
        query: state.query,
        sortBy: state.sortBy,
      })
      : mode.name === "collections"
        ? api("SearchTaggedShortcuts",mode.rest)
        : Promise.resolve([]);
    const extraRequest = mode.name === "files"
      ? fileTiles(mode.rest)
      : mode.name === "windows"
        ? windowTiles(mode.rest)
        : Promise.resolve(null);
    const bookmarkTerm = mode.name === "bookmarks" ? mode.rest : query;
    const bookmarkRequest = toolOn("bookmarks") && (mode.name === "bookmarks" || mode.name === "plain" && query.length >= 2)
      ? api("SearchBookmarks",bookmarkTerm).then(rows => bookmarkResults(rows,bookmarkTerm))
        .catch(error => mode.name === "bookmarks" ? [noteTile(readableError(error),"bookmark")] : [])
      : Promise.resolve([]);
    const [rows, extra, marks] = await Promise.all([listRequest, extraRequest, bookmarkRequest]);
    if (at !== viewGeneration || request !== state.shortcutRequest || query !== state.query.trim()) return;
    // 本地一个结果都没有、又没有别的直达结果时，顺手找几个同名的文件补在后面。
    let files = extra;
    const found = mode.name === "bookmarks" ? marks : [...(rows || []),...marks.slice(0,4)];
    if (toolOn("files") && mode.name === "plain" && !found.length && query.length >= 2
      && !directActions(query).length && !pluginActions(state,query).length && !looksLikeWebURL(query)) {
      files = await fallbackFileTiles(query);
      if (at !== viewGeneration || request !== state.shortcutRequest) return;
    }
    const arranged = launcherSections(withQuickActions(found, mode, files), state, desktopCategory());
    state.shortcuts = arranged.items;
    state.sections = arranged.sections;
    // 默认不选中任何一项：没有搜索词时高亮第一格会让人以为它被选中了。
    if (!state.shortcuts.length) {
      state.activeIndex = -1;
    } else if (state.activeIndex >= state.shortcuts.length) {
      state.activeIndex = state.shortcuts.length - 1;
    }
    // 锚定：pin / 移动分类 / 重命名等操作后，让选中项跟着那条记录走。
    if (anchorId) {
      const at = state.shortcuts.findIndex((item) => Number(item.id) === anchorId);
      if (at >= 0) {
        state.activeIndex = at;
      }
    }
    state.loading = false;
    if (preserveLayout && state.view === "quick") renderLauncherResults();
    else if (state.view === "quick") render();
    if (anchorId && state.view === "quick" && Number(state.shortcuts[state.activeIndex]?.id) === Number(anchorId)) {
      ensureActiveVisible();
    }
  } catch (error) {
    if (at === viewGeneration && request === state.shortcutRequest) {
      state.loading = false;
      state.error = readableError(error);
      if (preserveLayout && state.view === "quick") renderLauncherResults();
      else render();
    }
    throw error;
  } finally {
    if (request === state.shortcutRequest) state.loading = false;
  }
}

function render() {
  const view = document.querySelector("#view");
  if (!view) return;
  extensions.stop();
  disconnectIconObserver();
  scanIconObserver?.disconnect();
  clearTimeout(scanIconTimer);
  app.querySelector(".titlebar > .launcher-hero")?.remove();
  if (state.error) {
    view.innerHTML = errorView(state.error);
  } else if (state.view === "quick") {
    view.innerHTML = quickView();
    if (state.layout === "top") {
      const hero = view.querySelector(".launcher-hero");
      hero.inert = homeTheme.previewing;
      app.querySelector(".titlebar-center").after(hero);
    }
    if (homeTheme.previewing) view.querySelector(".launcher-shell").inert = true;
  } else {
    const previous = view.querySelector("#settingsSearch");
    const focused = previous && previous === document.activeElement;
    const scroll = view.querySelector(".plugin-links")?.scrollTop;
    const workspaceScroll = view.querySelector(".settings-content")?.scrollTop;
    view.innerHTML = settingsHub();
    view.querySelectorAll('input[type="range"]:not([data-ht])').forEach(updateRangeFill);
    const input = view.querySelector("#settingsSearch");
    if (previous?.value) {
      input.value = previous.value;
      filterSettings(input);
    }
    if (focused) input.focus({preventScroll:true});
    view.querySelector(".plugin-links").scrollTop = scroll ?? state.pluginNavScroll;
    if (scroll == null) view.querySelector(".settings-tab.active")?.scrollIntoView({block:"nearest"});
    view.querySelector(".settings-content").scrollTop = workspaceScroll ?? (state.view === "plugins" ? state.pluginScroll : 0);
  }
  syncBrand();
  if (state.view === "tool" && !state.error) {
    void extensions.mount(view.querySelector(".ext-page"), currentPlugin(), state.toolItem);
    state.toolItem = "";
  }
  renderToast();
  drawActionIcons();
  if (state.view === "appearance") homeTheme.mount();
  if (state.view === "ai" && !state.error) {
    void extensions.mount(view.querySelector("[data-ai-options]"), state.plugins?.find(p=>p.info.id==="ggdesk.ai"));
  }
  if (state.view === "settings" || state.view === "scan") syncDesktopVisibility();
  if (state.view === "scan") {
    syncScanSources();
    syncScanToolbar();
    scheduleScanIcons();
  }
  if (state.view === "quick" && !state.error) {
    syncSearchChrome();
    syncCategoryOverflow();
    observeShortcutIcons(state.shortcutRequest);
    // 整页重绘会把透镜连同旧网格一起丢掉，这里重新挂回新网格。
    positionTileLens(true);
  }
}

const SETTINGS_GROUPS = [
  ["界面", ["settings", "appearance"]],
  ["应用管理", ["library", "scan", "dedup", "rules"]],
  ["扩展", ["plugins"]],
  ["系统", ["data", "about"]],
];

const SETTINGS_TERMS = {
  settings: "首页布局 顶部菜单 左侧菜单 极简面板 快捷键 热键 搜索 常驻搜索框 窗口 启动 托盘 置顶 隐藏 外观 深色 浅色 图标大小 名称 桌面图标 显示 标志 Logo GGDesk Windows",
  appearance: "背景图 壁纸 颜色 圆角 间距 液态玻璃 毛玻璃 清透 饱满 流光 高光 透明度 原生 材质 Logo GGDesk 标志",
  library: "分类 自动识别 快捷页 导入 图标 别名 标签",
  scan: "目录 文件 发现结果 生成 快捷方式 桌面 迁移 显示 隐藏 图标 分类 刷新 快照 恢复",
  dedup: "重复 清理 失效",
  rules: "排除 忽略 路径 过滤",
  plugins: "下载 安装 桌面 格子 小组件 时钟 日历 天气 蓝牙 书签 剪贴板 便签 待办 音量 界面语言 English 使用统计 智能排序 工作目录 自定义图标 边缘启动栏 归档 标签 文件夹 规则迁移 图标缓存",
  corners: "鼠标 热区 触发",
  ai: "大模型 接口 密钥 智能分类",
  data: "备份 还原 恢复 导出 导入",
  about: "版本 更新 开源",
};

function filterSettings(input) {
  const nav = input.closest(".settings-nav");
  const query = input.value.trim().toLocaleLowerCase().split(/\s+/);
  const matches = new Set(query[0] ? filterPlugins(state.plugins, "all", input.value).map(p => p.info.id) : []);
  let found = false;
  for (const group of nav.querySelectorAll(".settings-group")) {
    let matched = false;
    for (const button of group.querySelectorAll(".settings-tab")) {
      const name = button.textContent.trim() + " " + (SETTINGS_TERMS[button.dataset.settingsView] || "");
      button.hidden = !(matches.size && button.dataset.settingsView === "plugins")
        && !matches.has(button.dataset.pluginPage)
        && !query.every(q => name.toLocaleLowerCase().includes(q));
      if (!button.hidden) matched = true;
    }
    group.hidden = !matched;
    if (matched) found = true;
  }
  nav.querySelector(".settings-no-match").hidden = found;
}

function settingsHub() {
  const tab = ([id,label,icon]) => `
    <button class="settings-tab ${state.view === id ? "active" : ""}" data-settings-view="${id}" aria-current="${state.view === id ? "page" : "false"}" title="${label}" aria-label="${label}">
      <span class="settings-tab-icon"><i data-lucide="${icon}"></i></span>
      <span>${label}</span>
    </button>`;
  return `
    <div class="settings-hub">
      <aside class="settings-nav">
        <label class="settings-find">
          <i data-lucide="search"></i>
          <input type="search" placeholder="查找设置" aria-label="查找设置" id="settingsSearch" autocomplete="off" spellcheck="false">
        </label>
        <nav class="settings-groups" aria-label="设置">
          ${SETTINGS_GROUPS.map(([group, ids]) => `
            <section class="settings-group ${ids.includes("plugins") ? "plugin-group" : ""}">
              <h2>${group}</h2>
              ${SETTINGS_VIEWS.filter(([id]) => ids.includes(id)).map(tab).join("")}
              ${ids.includes("plugins") ? `<div class="plugin-links">
                <div class="pinned-plugins">${pluginNav(state,esc)}</div>
                ${SETTINGS_VIEWS.filter(([id]) => ["ai","corners"].includes(id) && toolOn(id)).map(tab).join("")}
              </div>` : ""}
            </section>`).join("")}
          <p class="settings-no-match" role="status" hidden>未找到相关设置</p>
        </nav>
      </aside>
      <section class="settings-content">
        ${settingsContent()}
      </section>
    </div>
  `;
}

function settingsContent() {
  if (state.view === "appearance") return homeTheme.page();
  if (state.view === "plugins") return pluginStorePage(state, esc);
  if (state.view === "tool") return currentPlugin() ? extensionFrame(currentPlugin(),state,esc) : pluginStorePage(state,esc);
  if (isPluginView()) return desktopView();
  if (state.view === "library") return shortcutLibraryView();
  if (state.view === "corners") return cornersView();
  if (state.view === "scan") return scanView();
  if (state.view === "dedup") return dedupView();
  if (state.view === "rules") return rulesView();
  if (state.view === "ai") return aiView();
  if (state.view === "data") return dataView();
  if (state.view === "about") return aboutView();
  return generalSettingsView();
}

// 页眉：标题和一句话说明；actions 是右边的按钮（已经拼好的标签）。
function header(title, subtitle = "", actions = "") {
  return `
    <header class="page-header">
      <div>
        <h1>${esc(title)}</h1>
        ${subtitle ? `<p>${esc(subtitle)}</p>` : ""}
      </div>
      ${actions ? `<div class="page-header-actions">${actions}</div>` : ""}
    </header>
  `;
}

// The desktop group is a view of snapshot members, not a new database
// category. A user category named "桌面" must remain independently editable.
function desktopCategory() {
  if (!state.overview?.desktop?.active) return "";
  if (!state.categories.includes("桌面")) return "桌面";
  let name = "Windows 桌面";
  for (let i = 2; state.categories.includes(name); i++) name = `Windows 桌面 (${i})`;
  return name;
}

function categoryIcon(name) {
  if (name === desktopCategory()) return "monitor";
  if (name === "全部") return "layout-grid";
  if (/智能|模型|^ai/i.test(name)) return "bot";
  if (/云盘|网盘/.test(name)) return "cloud";
  if (/安全|隐私/.test(name)) return "shield-check";
  if (/图片|照片/.test(name)) return "images";
  if (/网址|网站/.test(name)) return "globe";
  if (name === "其他应用") return "app-window";
  if (/开发|编程|代码|终端|dev/i.test(name)) return "terminal";
  if (/视频|影音|媒体|音乐|播放|娱乐/.test(name)) return "film";
  if (/网络|浏览|上网|web/i.test(name)) return "globe";
  if (/工具|系统|实用|维护/.test(name)) return "wrench";
  if (/游戏|game/i.test(name)) return "gamepad-2";
  if (/设计|创意|绘图|图像/.test(name)) return "palette";
  if (/聊天|通讯|社交|通信|沟通/.test(name)) return "message-square";
  if (/办公|工作|效率|文档/.test(name)) return "briefcase-business";
  if (/收藏|常用|置顶/.test(name)) return "pin";
  return "folder";
}

function syncCategoryOverflow() {
  const picker = app.querySelector(".category-overflow");
  const scroller = app.querySelector(".category-scroll");
  if (!scroller || !scroller.clientWidth) return;
  const active = scroller.querySelector(".filter-chip.active");
  if (!picker) {
    active?.scrollIntoView({block:"nearest",inline:"nearest"});
    return;
  }
  picker.hidden = true;
  picker.hidden = scroller.scrollWidth <= scroller.clientWidth + 1;
  if (picker.hidden) {
    scroller.querySelectorAll(".clip-tab").forEach(chip => chip.classList.remove("clip-tab"));
    return;
  }
  active?.scrollIntoView({block:"nearest",inline:"nearest"});
  if (!scroller.dataset.bound) {
    scroller.dataset.bound = "true";
    scroller.addEventListener("scroll", () => clipCategoryEdges(scroller), {passive:true});
  }
  clipCategoryEdges(scroller);
}

// Hide just the clipped edges, not the tab itself: wheel, touch, and keyboard
// scrolling can still bring its entire label into view.
function clipCategoryEdges(scroller) {
  const bounds = scroller.getBoundingClientRect();
  for (const chip of scroller.children) {
    const rect = chip.getBoundingClientRect();
    const cut = rect.width <= bounds.width && rect.right > bounds.left && rect.left < bounds.right &&
      (rect.left < bounds.left - 1 || rect.right > bounds.right + 1);
    chip.classList.toggle("clip-tab", cut && !chip.matches(":focus-visible"));
  }
}

function quickView() {
  const desktop = desktopCategory();
  const visibleCategories = state.categories.filter(category =>
    category !== "默认" || state.selectedCategory === category || state.categoryCounts?.[category] || !desktop);
  if (desktop) visibleCategories.splice(1,0,desktop);
  return `
    <section class="launcher-shell">
      <div class="launcher-hero" role="region" aria-label="快捷方式工具栏">
        <div class="launcher-toolbar">
          <div class="category-scroll-shell">
            <div class="category-scroll" aria-label="应用分类" role="tablist" aria-orientation="${state.layout === 'left' ? 'vertical' : 'horizontal'}">
            ${visibleCategories.map((category) => {
              const count = category === "全部"
                ? (state.overview?.total ?? 0)
                : category === desktop ? state.overview.desktop.available
                : (state.categoryCounts?.[category] ?? 0);
              return `
              <button class="filter-chip ${category === state.selectedCategory ? "active" : ""}${category !== "全部" && !count ? " chip-empty" : ""}" data-category-filter="${esc(category)}" role="tab" aria-selected="${category === state.selectedCategory}" title="${esc(category)} · ${count} 个快捷方式">
                ${state.layout === "left" || category === desktop ? `<i data-lucide="${categoryIcon(category)}"></i>` : ""}
                <span class="category-label">${esc(category)}</span><span class="category-count">${count}</span>
              </button>
            `;}).join("")}
            </div>
          </div>
          <div class="launcher-actions">
            ${state.layout === "top" && !state.keepSearch ? `<label class="category-overflow" title="选择分类" hidden>
              <i data-lucide="chevron-down"></i>
              <select id="compactCategory" aria-label="选择分类">${options(visibleCategories,state.selectedCategory)}</select>
            </label>` : ""}
            ${state.layout === "top" && state.keepSearch ? `<label class="compact-categories" title="选择分类">
              <i data-lucide="layout-grid"></i>
              <span>${esc(state.selectedCategory === "全部" ? "全部应用" : state.selectedCategory)}</span>
              <i data-lucide="chevron-down"></i>
              <select id="compactCategory" aria-label="当前分类">${options(visibleCategories,state.selectedCategory)}</select>
            </label>` : ""}
            <label class="launcher-sort-control" title="${toolOn("insights") ? "智能排序结合启动次数与上次启动时间，热度按累计次数排序" : "排序方式"}">
              <i data-lucide="arrow-down-up"></i>
              <select id="sortBy" class="launcher-sort" aria-label="快捷方式排序">
                <option value="name" ${state.sortBy === "name" ? "selected" : ""}>名称</option>
                <option value="count" ${state.sortBy === "count" ? "selected" : ""}>热度</option>
                ${toolOn("insights") ? `<option value="recent" ${state.sortBy === "recent" ? "selected" : ""}>最近使用</option>` : ""}
                ${toolOn("insights") ? `<option value="smart" ${state.sortBy === "smart" ? "selected" : ""}>智能排序</option>` : ""}
                <option value="added" ${state.sortBy === "added" ? "selected" : ""}>添加时间</option>
                <option value="custom" ${state.sortBy === "custom" ? "selected" : ""}>手动排序</option>
              </select>
              <i class="sort-chevron" data-lucide="chevron-down"></i>
            </label>
          </div>
        </div>
      </div>
      <div class="launcher-results" role="listbox" aria-label="快捷方式结果" aria-busy="${state.loading}">
        <div class="launcher-tiles">${shortcutResultsMarkup()}</div>
      </div>
    </section>
  `;
}

// 搜索框直达的结果不是库里的条目，id 用负数和真正的快捷方式区分开：
//   - 算式、单位换算：直接显示结果，回车 / 点击复制；
//   - > 命令：在命令提示符里运行；
//   - 关键字 内容：去那条关键字搜索的网站里搜；
//   - 网址：用浏览器打开（没有协议的补 https://）；
//   - 本地一个结果都没有：给出「用搜索引擎搜这个词」的出口（引擎在设置里选），后面补几个同名的文件；
//   - ? 文件名 / @ 关键词：Everything 找到的文件、当前开着的窗口——它们有自己的路径，照常取图标。
const QUICK_CALC = -3;
const QUICK_URL = -2;
const QUICK_SEARCH = -1;
const QUICK_RUN = -7;
const QUICK_UNIT = -8;
const QUICK_NOTE = -9;
// 临时条目（关键字搜索、文件、窗口）的 id 各自由来源算出来，范围互不重叠。
const keywordTileId = (id) => -(1000000 + Number(id));
const fileTileId = (index) => -(2000000 + index);
const windowTileId = (hwnd) => -(4000000 + Number(hwnd));
const FILE_TILES_EXPLICIT = 12;
const FILE_TILES_FALLBACK = 6;
const WINDOW_TILES_MAX = 60;
const FILE_SEARCH_RETRY_MS = 60000;
// 搜索网址里的占位符：{q}（也认 {query}、{searchTerms}、%s）。
const SEARCH_PLACEHOLDER = /\{q\}|\{query\}|\{searchterms\}|%s/i;
// 没有图标资源的直达结果画一个固定的符号。
const QUICK_SYMBOLS = { calc: "calculator", unit: "ruler", run: "terminal", keyword: "search", url: "globe", search: "search", app: "grid-3x3" };

function shortcutRow(item, index) {
  const cacheKey = iconKey(item);
  const icon = state.iconCache[cacheKey];
  const divider = item.divider ? `<div class="grid-separator"><span>${esc(item.divider)}</span></div>` : "";
  const term = item.matchTerm === undefined ? state.query : item.matchTerm;
  // 没有图标资源的直达结果（计算结果 / 换算 / 命令 / 联网搜索 / 提示条）画一个固定的符号，也不能拖动排序。
  if (item.quick && !item.exePath) {
    // 提示条（is-note）横跨整行；其余的直达结果是横着的一条（is-action）：图标、动作、回车会发生什么。
    return `${divider}<article class="launcher-result is-quick${item.quick.kind === "note" ? " is-note" : " is-action"}" data-id="${item.id}" data-index="${index}"${item.group ? ` data-group="${esc(item.group)}"` : ""} title="${esc(item.tooltip || item.name)}" role="option" aria-label="${esc(item.name)}" aria-selected="${index === state.activeIndex}" tabindex="0">
      <div class="app-icon tone-cyan quick-icon quick-${esc(item.quick.kind)}"><i data-lucide="${item.symbol || QUICK_SYMBOLS[item.quick.kind] || "search"}"></i></div>
      <span class="launcher-name">${term ? highlight(item.name, term, item.splitWords) : esc(item.name)}</span>
      ${item.detail ? `<span class="launcher-detail">${esc(item.detail)}</span>` : ""}
    </article>
  `;
  }
  const command = systemCommandFor(item);
  // 文件、窗口的直达结果：悬停提示是完整路径。
  const tooltip = item.quick
    ? (item.tooltip || item.name)
    : item.name
      + (item.category && item.category !== "默认" ? `\n分类：${item.category}` : "")
      + (command ? `\n${command.hint || ""}` : shortcutTarget(item) ? `\n${shortcutTarget(item)}` : "")
      + (item.aliases ? `\n别名：${item.aliases}` : "")
      + (state.sortBy === "smart" ? `\n${smartHint(item,state.lang)}` : "")
      + (item.hotkey ? `\n热键：${item.hotkey}` : "");
  return `
    ${divider}<article class="launcher-result ${index === state.activeIndex ? "active" : ""}" data-id="${item.id}" data-index="${index}" title="${esc(tooltip)}" role="option" aria-label="${esc(item.name)}" aria-selected="${index === state.activeIndex}" tabindex="0" draggable="${item.quick ? "false" : "true"}">
      ${item.pinned ? `<span class="launcher-pin" title="已固定"><i data-lucide="pin"></i></span>` : ""}
      ${appIcon(item.name, item.category, icon, item.id)}
      ${sourceBadge(item)}
      <span class="launcher-name">${term ? highlight(item.name, term, item.splitWords) : esc(item.name)}</span>
    </article>
  `;
}

// searchMode 拆出搜索框里的前缀：> 命令（命令提示符）、? 文件名（Everything）、@ 关键词（切换窗口）。
// 全角的 ＞ ？ ＠ 也认：中文输入法下打出来的就是它们。
function searchMode(query) {
  const tools = /^\s*[!！](.*)$/.exec(String(query || ""));
  if (tools) return {name:"tools", rest:tools[1].trim()};
  const match = /^\s*([>?＞？@＠#＃:：])\s*(.*)$/.exec(String(query || ""));
  const name = match && { ">":"command", "＞":"command", "?":"files", "？":"files", "@":"windows", "＠":"windows", "#":"bookmarks", "＃":"bookmarks", ":":"collections", "：":"collections" }[match[1]];
  if (!name || !toolOn(name === "windows" ? "switcher" : name)) return {name:"plain",rest:""};
  return {name,rest:match[2].trim()};
}

// directActions 列出搜索词本身就能直接做的事（不算「本地没有结果」时补的联网搜索和文件）。
function directActions(query) {
  const quick = [];
  const result = toolOn("calc") ? evaluateExpression(query) : null;
  if (result !== null) {
    quick.push({ id: QUICK_CALC, name: `= ${withThousands(result)}`, detail: "回车复制结果", quick: { kind: "calc", value: result } });
  }
  const conversion = toolOn("calc") ? convertUnits(query) : null;
  if (conversion) {
    quick.push({ id: QUICK_UNIT, name: conversion.label, detail: "回车复制结果", quick: { kind: "unit", value: conversion.copy } });
  }
  const command = toolOn("command") ? commandFromQuery(query) : null;
  if (command) {
    quick.push({ id: QUICK_RUN, name: command, detail: "回车在命令提示符里运行（执行完窗口不关）", tooltip: `在命令提示符里运行（执行完窗口不关）：${command}`, quick: { kind: "run", value: command } });
  }
  const search = webSearchFor(query);
  if (search) {
    const url = fillSearchTemplate(search.entry.url, search.rest);
    quick.push({
      id: keywordTileId(search.entry.id),
      name: `在${search.entry.name}搜索“${search.rest}”`,
      detail: search.entry.site || `回车去${search.entry.name}搜`,
      tooltip: url,
      matchTerm: search.rest,
      quick: { kind: "keyword", value: url, engine: search.entry.name },
    });
  }
  return quick;
}

// 搜索框里以 > 开头的是要在命令提示符里运行的命令（PowerToys Run 的写法）：> ipconfig /all。
function commandFromQuery(query) {
  const match = /^\s*[>＞]\s*(.+?)\s*$/.exec(String(query || ""));
  return match ? match[1] : "";
}

// withQuickActions 在搜索词是算式、单位换算、命令、关键字搜索，或者本地没有匹配项时，在最前面补上直达结果。
// files 是文件 / 窗口两种模式的整批结果（见 fileTiles / windowTiles）或本地没结果时补的几个文件。
function withQuickActions(items, mode = searchMode(state.query), files = null) {
  const query = state.query.trim();
  if (!query) return items;
  if (mode.name === "collections") return items.length ? items : [noteTile(state.lang === "en-US" ? "No matching tags" : "没有匹配的标签","tags")];
  if (mode.name === "tools") {
    const actions = pluginActions(state,query);
    const empty = mode.rest
      ? (state.lang === "en-US" ? "No matching plugin pages" : "未找到匹配的插件页面")
      : (state.lang === "en-US" ? "No active plugin pages" : "暂无启用的插件页面");
    return actions.length ? actions : [noteTile(empty,"puzzle")];
  }
  if (mode.name === "bookmarks") return items.length ? items : [noteTile(state.lang === "en-US" ? "No matching bookmarks" : "没有匹配的书签","bookmark")];
  const quick = directActions(query);
  // GGDesk 自己的动作（整理桌面……）排在最前面，但不算「已有直达结果」：本地搜不到时，联网搜索的出口照样要给。
  const plugins = pluginActions(state,query);
  const visible = new Set(plugins.map(item => item.quick.plugin));
  const appActions = [...plugins, ...appActionsFor(query).filter(({quick}) =>
    !(quick.action === "desktop" && visible.has(PANEL_PLUGIN) || quick.action === "widgets" && visible.has(WIDGET_PLUGIN)))];
  if (mode.name === "command") {
    return quick.length ? [...appActions, ...quick, ...items] : [...appActions, noteTile("接着输入要在命令提示符里运行的命令，比如 > ipconfig /all", "terminal")];
  }
  if (quick.length) return [...appActions, ...quick, ...items];
  if (mode.name === "files" || mode.name === "windows") return files?.items || [];
  if (!items.length) {
    if (!toolOn("web") || appActions.length) return [...appActions,...(files?.items || [])];
    const rest = [];
    if (looksLikeWebURL(query)) {
      rest.push({ id: QUICK_URL, name: `打开 ${query}`, detail: "回车用浏览器打开", quick: { kind: "url", value: webAddress(query) } });
    }
    rest.push({ id: QUICK_SEARCH, name: `在${searchEngineName(state.searchEngine)}搜索“${query}”`, detail: `回车去${searchEngineName(state.searchEngine)}搜`, quick: { kind: "search", value: searchURL(state.searchEngine, query) } });
    return [...appActions, ...rest, ...(files?.items || [])];
  }
  return [...appActions, ...items];
}

// noteTile 是结果区里的一行提示（文件搜索不可用、没有匹配的窗口）：横跨整行，点了没有反应。
function noteTile(text, symbol = "search") {
  return { id: QUICK_NOTE, name: text, symbol, quick: { kind: "note" } };
}

// 搜索框里的快捷操作：复制计算 / 换算结果，运行命令，用浏览器打开网址 / 去某个网站里搜，打开文件，切换窗口。
async function runQuickAction(item) {
  const quick = item?.quick;
  if (!quick || quick.kind === "note") return;
  try {
    if (quick.kind === "calc" || quick.kind === "unit") {
      const copied = await ClipboardSetText(quick.value);
      showToast(copied ? `已复制 ${quick.value}` : "写入剪贴板失败", copied ? "success" : "error");
      return;
    }
    if (quick.kind === "plugin") return await openPlugin(quick.plugin,quick.itemID);
    if (quick.kind === "audio") {
      const level = await api(quick.method,quick.value);
      const label = state.lang === "en-US" ? (level.muted ? "Muted" : "Volume") : (level.muted ? "已静音" : "音量");
      showToast(label + " " + level.volume + "%");
      return;
    }
    if (quick.kind === "app") {
      await runAppAction(quick.action);
      return;
    }
    if (quick.kind === "run") {
      await RunCommand(quick.value);
      showToast("已在命令提示符里运行");
      await shortcutLaunched(null);
      return;
    }
    if (quick.kind === "file") {
      await OpenPath(quick.path);
      showToast(quick.folder ? "已打开文件夹" : "已打开文件");
      await shortcutLaunched(null);
      return;
    }
    if (quick.kind === "window") {
      await ActivateWindow(quick.hwnd);
      await shortcutLaunched(null);
      return;
    }
    await OpenURL(quick.value);
    showToast(quick.kind === "url" || quick.kind === "bookmark"
      ? "已在浏览器中打开"
      : quick.kind === "keyword" ? `正在用${quick.engine}搜索` : `正在用${searchEngineName(state.searchEngine)}搜索`);
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

// 直达结果的右键菜单：打开、复制，文件还能定位；没有库里的条目那些改名、分类之类的动作。
const QUICK_MENU_ACTIONS = ["quick-open", "quick-copy", "quick-reveal"];

function renderQuickMenu(menu, item) {
  const quick = item.quick;
  const rows = [];
  if (quick.kind === "file") {
    rows.push(contextMenuButton("quick-open", "play", quick.folder ? "打开文件夹" : "打开"));
    if (!quick.folder && !quick.drive) rows.push(contextMenuButton("quick-reveal", "folder-open", "打开文件位置"));
    rows.push(contextMenuButton("quick-copy", "copy", "复制路径"));
  } else if (quick.kind === "window") {
    rows.push(contextMenuButton("quick-open", "play", "切换到这个窗口"));
  } else if (quick.kind === "bookmark" || quick.kind === "keyword" || quick.kind === "url" || quick.kind === "search") {
    rows.push(contextMenuButton("quick-open", "play", "打开网址"));
    rows.push(contextMenuButton("quick-copy", "copy", "复制网址"));
  } else if (quick.kind === "run") {
    rows.push(contextMenuButton("quick-open", "play", "运行"));
    rows.push(contextMenuButton("quick-copy", "copy", "复制命令"));
  } else if (quick.kind === "calc" || quick.kind === "unit") {
    rows.push(contextMenuButton("quick-copy", "copy", "复制结果"));
  } else if (["app","plugin","audio"].includes(quick.kind)) {
    rows.push(contextMenuButton("quick-open", "play", "执行"));
  }
  if (!rows.length) return;
  menu.dataset.mode = "quick";
  menu.innerHTML = `<div class="shortcut-menu-name" title="${esc(item.tooltip || item.name)}">${esc(item.name)}</div>${rows.join("")}`;
  showShortcutMenu(menu);
}

async function runQuickMenuAction(action, item) {
  if (action === "quick-open") {
    await runQuickAction(item);
    return;
  }
  const quick = item.quick;
  if (action === "quick-reveal") {
    await RevealPath(quick.path);
    showToast("已打开文件位置");
    return;
  }
  const copied = await ClipboardSetText(quick.kind === "file" ? quick.path : quick.value);
  showToast(copied ? "已复制" : "写入剪贴板失败", copied ? "success" : "error");
}

// fileTile 把一条文件搜索结果做成磁贴：路径交给和快捷方式同一条图标管线，回车打开。
function fileTile(hit, index, divider) {
  return {
    id: fileTileId(index),
    // 小标题只画在这一批文件的第一个前面。
    divider: index === 0 ? divider : "",
    name: hit.name,
    exePath: hit.full,
    sourceType: "file",
    category: hit.isFolder ? "文件夹" : "",
    tooltip: hit.full,
    splitWords: true,
    quick: { kind: "file", path: hit.full, folder: hit.isFolder, drive: hit.isDrive },
  };
}

// fileDividerLabel 是文件结果上方的小标题；匹配到的比列出来的多时说一声。
function fileDividerLabel(result, shown) {
  return result?.total > shown ? `文件（共 ${result.total} 个，显示最贴近的 ${shown} 个）` : "文件";
}

// rememberFileSearchUnavailable 记下「Everything 用不了」，一分钟内不再去问它——
// 不然它没开的时候每敲一个字母都要白等一次。
function rememberFileSearchUnavailable(error) {
  state.fileSearchUnavailableUntil = Date.now() + FILE_SEARCH_RETRY_MS;
  state.fileSearchNote = `文件搜索不可用：${readableError(error)}`;
}

// fileTiles 是「? 文件名」的整批结果：只找文件。
async function fileTiles(term) {
  if (!term) {
    return { kind: "files", items: [noteTile("接着输入文件名：空格分开多个词，* 是通配符，也可以直接用 Everything 的语法", "search")] };
  }
  if (Date.now() < state.fileSearchUnavailableUntil) {
    return { kind: "files", items: [noteTile(state.fileSearchNote, "folder-search")] };
  }
  try {
    const result = await SearchFiles(term, FILE_TILES_EXPLICIT);
    if (!result?.items?.length) {
      return { kind: "files", items: [noteTile(`没有找到名称包含“${term}”的文件`, "search-x")] };
    }
    return { kind: "files", items: result.items.map((hit, index) => fileTile(hit, index, fileDividerLabel(result, FILE_TILES_EXPLICIT))) };
  } catch (error) {
    rememberFileSearchUnavailable(error);
    return { kind: "files", items: [noteTile(state.fileSearchNote, "folder-search")] };
  }
}

// fallbackFileTiles 是本地一个结果都没有时补的几个同名文件；找不到、Everything 不可用时返回 null（不出任何东西）。
async function fallbackFileTiles(query) {
  if (Date.now() < state.fileSearchUnavailableUntil) return null;
  try {
    const result = await SearchFiles(query, FILE_TILES_FALLBACK);
    if (!result?.items?.length) return null;
    return { kind: "files", items: result.items.map((hit, index) => fileTile(hit, index, fileDividerLabel(result, FILE_TILES_FALLBACK))) };
  } catch (error) {
    rememberFileSearchUnavailable(error);
    return null;
  }
}

// windowTiles 是「@ 关键词」的整批结果：开着的窗口（和 Alt+Tab 一致，最靠前的在前），
// 接着输入的词在窗口标题和程序名里筛。
async function windowTiles(rest) {
  let windows = [];
  try {
    windows = (await ListOpenWindows()) || [];
  } catch (error) {
    return { kind: "windows", items: [noteTile(`读取窗口列表失败：${readableError(error)}`, "app-window")] };
  }
  const words = rest.toLowerCase().split(/\s+/).filter(Boolean);
  const matches = windows.filter((win) => {
    const haystack = `${win.title} ${(win.exe || "").split(/[\\/]+/).pop() || ""}`.toLowerCase();
    return words.every((word) => haystack.includes(word));
  });
  if (!matches.length) {
    return { kind: "windows", items: [noteTile(windows.length ? `没有标题或程序名包含“${rest}”的窗口` : "没有可以切换过去的窗口", "app-window")] };
  }
  return {
    kind: "windows",
    items: matches.slice(0, WINDOW_TILES_MAX).map((win) => ({
      id: windowTileId(win.hwnd),
      name: win.title,
      exePath: win.exe,
      sourceType: "window",
      tooltip: [win.title, win.exe].filter(Boolean).join("\n"),
      splitWords: true,
      quick: { kind: "window", hwnd: win.hwnd },
    })),
  };
}

// 输入即搜的缓冲模式不放空格进来（空格留给「启动」）；但带前缀的搜索（> 命令、? 文件、@ 窗口）和
// 「关键字 内容」中间少不了空格：这些情况下照常接住。
function bufferAllowsSpace(query) {
  const trimmed = String(query || "").trimStart();
  if (searchMode(trimmed).name !== "plain" || (toolOn("audio") && /^(vol|volume|音量)$/i.test(trimmed))) return true;
  const first = (trimmed.split(/\s+/)[0] || "").toLowerCase();
  return Boolean(first) && [...(toolOn("web") ? state.webSearches : []),...pluginSearches(state.plugins)].some((entry) => (entry.keywords || []).includes(first));
}

function shortcutResultsMarkup() {
  if (state.loading) return loadingRows();
  // 搜索或筛选时给出计数反馈 + 一键清除；空态提示里不再重复。
  const counting = (state.query || state.selectedCategory !== "全部")
    && state.shortcuts.length ? `<div class="results-count" role="status">${state.query ? `“${esc(state.query)}” · ` : ""}${state.selectedCategory === "全部" ? "" : `${esc(state.selectedCategory)} · `}${state.shortcuts.length} 个结果<button type="button" class="results-clear" id="resetFilters" title="清除搜索与筛选"><i data-lucide="x"></i><span>清除</span></button></div>` : "";
  const sections = state.sections || [];
  if (!sections.length) {
    return counting + (state.shortcuts.map(shortcutRow).join("") || noResults());
  }
  // 只有一个分区时不画分隔条，避免满屏标签。
  const labelled = state.layout !== "minimal" && sections.length > 1;
  const parts = [];
  let cursor = 0;
  for (const section of sections) {
    if (labelled && section.category) {
      parts.push(`<div class="grid-separator desktop-section">
        <i data-lucide="${categoryIcon(section.label)}"></i><span>${esc(section.label)}</span><small>${section.count}</small>
      </div>`);
    } else if (labelled) {
      parts.push(`<div class="grid-separator"><span>${esc(section.label)}</span></div>`);
    }
    for (let i = 0; i < section.count; i += 1) {
      parts.push(shortcutRow(state.shortcuts[cursor], cursor));
      cursor += 1;
    }
  }
  return counting + (parts.join("") || noResults());
}

function loadingRows() {
  return Array.from({ length: 12 }, (_, index) => `<div class="loading-row" style="--delay:${index * 60}ms"><span></span></div>`).join("");
}

function noResults() {
  if (!state.shortcuts.length && !state.query && state.selectedCategory === "全部") {
    return `<div class="empty empty-welcome">
      <div class="welcome-icons" aria-hidden="true">
        <i data-lucide="folder"></i><i data-lucide="layout-grid"></i><i data-lucide="terminal"></i>
      </div>
      <strong>添加第一个快捷方式</strong>
      <div class="welcome-actions">
        <button class="primary" data-settings-view="scan"><i data-lucide="scan-search"></i><span>扫描程序</span></button>
        <button class="ghost" id="empty-manual-add"><i data-lucide="plus"></i><span>手动添加</span></button>
        ${toolOn("system") ? `<button class="ghost" id="empty-system-add"><i data-lucide="terminal"></i><span>系统命令</span></button>` : ""}
      </div>
    </div>`;
  }
  return `<div class="empty empty-search">
    <div class="empty-symbol"><i data-lucide="search"></i></div>
    <strong>${state.query ? "没有找到匹配项" : "这个分类还是空的"}</strong>
    <button class="ghost" id="resetFilters"><i data-lucide="refresh-cw"></i><span>清除筛选</span></button>
  </div>`;
}

// 「常规」：GGDesk 自己怎么启动、长什么样、怎么搜、热键是什么。四块卡片分两栏，高度彼此差不多；
// 以前这十五项是一条长表单，右半边空着一大块。
function generalSettingsView() {
  return `
    ${header("常规")}
    <section class="layout-picker" aria-label="首页布局">
      <h2>首页布局</h2>
      <div class="layout-choices">
        ${Object.entries(LAUNCHER_LAYOUTS).map(([value, label]) => `
          <button class="layout-choice" data-layout-choice="${value}" aria-pressed="${state.layout === value}">
            <span class="layout-scene" aria-hidden="true">
              <span class="layout-rail"></span>
              <span class="layout-dots">${'<span></span>'.repeat(12)}</span>
            </span>
            <span>${label}</span><i data-lucide="check"></i>
          </button>`).join("")}
      </div>
    </section>
    <div class="settings-columns">
      <div class="settings-col">
        <section class="panel">
          <div class="panel-heading"><span class="panel-icon"><i data-lucide="keyboard"></i></span><div><h2>面板快捷键</h2></div></div>
          <div class="stack">
            <label class="checkline rule-toggle setting-toggle">
              <input id="settingHotkeyEnabled" type="checkbox" ${state.hotkeyEnabled ? "checked" : ""}> <span>启用全局快捷键</span>
            </label>
            ${PANEL_HOTKEYS.map(([key,label,fallback],index) => `
              <label class="panel-key-row">${label}
                <input readonly id="${index ? key : "settingHotkey"}" data-panel-hotkey="${key}" value="${esc(state.settings?.settings?.[key] ?? fallback)}" placeholder="${index ? "未设置" : fallback}" autocomplete="off" spellcheck="false">
              </label>`).join("")}
          </div>
        </section>
        <section class="panel">
          <div class="panel-heading"><span class="panel-icon"><i data-lucide="app-window"></i></span><div><h2>启动与窗口</h2></div></div>
          <div class="stack">
            <label>启动
              <select id="settingStartMode">
                <option value="normal" ${state.settings?.settings?.start_minimized !== "true" ? "selected" : ""}>显示主窗口</option>
                <option value="minimized" ${state.settings?.settings?.start_minimized === "true" ? "selected" : ""}>后台启动</option>
              </select>
            </label>
            <label class="checkline rule-toggle setting-toggle" title="登录 Windows 后自动运行 GGDesk">
              <input id="settingAutostart" type="checkbox" ${state.autostart ? "checked" : ""}> <span>开机自动启动</span>
            </label>
            <label>关闭按钮行为
              <select id="settingCloseAction">
                <option value="exit" ${state.closeAction === "exit" ? "selected" : ""}>退出程序</option>
                <option value="hide" ${state.closeAction === "hide" ? "selected" : ""}>收进托盘</option>
              </select>
              <small class="field-hint" id="closeActionHint">${closeActionHintText()}</small>
            </label>
            <label title="最小化按钮把窗口收到哪里">最小化按钮
              <select id="settingMinimizeAction">
                <option value="taskbar" ${state.minimizeAction === "taskbar" ? "selected" : ""}>缩到任务栏</option>
                <option value="tray" ${state.minimizeAction === "tray" ? "selected" : ""}>收进托盘</option>
              </select>
            </label>
            <label title="热键或托盘图标把窗口叫出来时，它落在哪块屏幕">唤出位置
              <select id="settingPopupPosition">
                <option value="remember" ${state.popupPosition === "remember" ? "selected" : ""}>上次的位置</option>
                <option value="cursor" ${state.popupPosition === "cursor" ? "selected" : ""}>鼠标所在屏幕的正中</option>
                <option value="center" ${state.popupPosition === "center" ? "selected" : ""}>主屏幕的正中</option>
              </select>
              <small class="field-hint" id="popupPositionHint">${popupPositionHintText()}</small>
            </label>
            <label class="checkline rule-toggle setting-toggle">
              <input id="settingHideOnBlank" type="checkbox" ${state.hideOnBlank ? "checked" : ""}> <span>点击面板空白处收起</span>
            </label>
            <label class="checkline rule-toggle setting-toggle" title="切到其他窗口时自动收起，热键或托盘图标唤回">
              <input id="settingHideOnBlur" type="checkbox" ${state.hideOnBlur ? "checked" : ""}> <span>失焦时自动隐藏窗口</span>
            </label>
            <label class="checkline rule-toggle setting-toggle" title="GGDesk 始终显示在其他窗口之上">
              <input id="settingAlwaysOnTop" type="checkbox" ${state.alwaysOnTop ? "checked" : ""}> <span>窗口置顶</span>
            </label>
            ${desktopVisibilityMarkup()}
          </div>
        </section>
      </div>
      <div class="settings-col">
        <section class="panel">
          <div class="panel-heading"><span class="panel-icon"><i data-lucide="palette"></i></span><div><h2>外观</h2></div></div>
          <div class="stack">
            <button type="button" class="ghost" data-settings-view="appearance"><i data-lucide="images"></i><span>首页主题</span><i data-lucide="chevron-right"></i></button>
            <label>明暗模式
              <select id="settingTheme">
                <option value="light" ${state.themeSetting === "light" ? "selected" : ""}>浅色玻璃</option>
                <option value="dark" ${state.themeSetting === "dark" ? "selected" : ""}>深色玻璃</option>
                <option value="system" ${state.themeSetting === "system" ? "selected" : ""}>跟随系统</option>
              </select>
            </label>
            <label>图标大小
              <span class="range-line"><input id="settingIconSize" type="range" min="36" max="64" step="2" value="${state.iconSize}"><output id="iconSizeValue">${state.iconSize}px</output></span>
            </label>
            <label class="checkline rule-toggle setting-toggle" title="启动页只显示图标，不显示名称（名称仍在悬停提示里）">
              <input id="settingHideLabels" type="checkbox" ${state.hideLabels ? "checked" : ""}> <span>隐藏图标名称</span>
            </label>
            <label class="checkline rule-toggle setting-toggle logo-setting">
              <input id="settingShowLogo" type="checkbox" role="switch" ${state.showLogo ? "checked" : ""}>
              <span>${brandLogo("ui","setting-brand")}<span>显示 GGDesk Logo</span></span>
            </label>
            <label>默认排序
              <select id="settingSort" ${toolOn("insights") ? 'aria-describedby="sortHelp"' : ""}>
                <option value="name" ${state.sortBy === "name" ? "selected" : ""}>名称</option>
                <option value="count" ${state.sortBy === "count" ? "selected" : ""}>热度</option>
                ${toolOn("insights") ? `<option value="recent" ${state.sortBy === "recent" ? "selected" : ""}>最近使用</option>` : ""}
                ${toolOn("insights") ? `<option value="smart" ${state.sortBy === "smart" ? "selected" : ""}>智能排序</option>` : ""}
                <option value="added" ${state.sortBy === "added" ? "selected" : ""}>添加时间</option>
                <option value="custom" ${state.sortBy === "custom" ? "selected" : ""}>手动排序</option>
              </select>
            </label>
            ${toolOn("insights") ? `<small id="sortHelp" class="sort-help">智能排序结合本机启动次数和上次启动时间。越久没用，影响越小。搜索时优先匹配名称和别名。</small>` : ""}
          </div>
        </section>
        <section class="panel">
          <div class="panel-heading"><span class="panel-icon"><i data-lucide="search"></i></span><div><h2>搜索</h2></div></div>
          <div class="stack">
            <label class="checkline rule-toggle setting-toggle" title="适用于顶部菜单和左侧菜单">
              <input id="settingKeepSearch" type="checkbox" ${state.keepSearch ? "checked" : ""}> <span>常驻搜索框</span>
            </label>
            ${toolOn("web") ? `<label title="搜索框里没有匹配项时，用哪个引擎联网搜索">联网搜索引擎
              <select id="settingSearchEngine">
                ${SEARCH_ENGINES.map((engine) => `<option value="${engine.id}" ${state.searchEngine === engine.id ? "selected" : ""}>${engine.name}</option>`).join("")}
              </select>
            </label>` : ""}
            <label class="checkline rule-toggle setting-toggle" title="启动一个已经开着窗口的程序时，切到它的窗口，不再开第二个">
              <input id="settingFocusRunning" type="checkbox" ${state.focusRunning ? "checked" : ""}> <span>优先切换到已打开的窗口</span>
            </label>
          </div>
        </section>
      </div>
    </div>
  `;
}

// 「快捷方式」：启动页里的每一条都在这张表里。表永远是全量的——启动页上正筛着哪个分类、搜着什么词，不影响这里。
function shortcutLibraryView() {
  const categories = state.categories.filter((item) => item !== "全部");
  const total = (state.libraryRows || []).length;
  return `
    ${header("快捷方式", `共 ${total} 个快捷方式`)}
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="tag"></i></span><div><h2>分类</h2></div></div>
      <div class="category-editor">
        <label class="category-editor-pick">分类
          <select id="categoryManage" title="${(() => {
            const current = categories[0] || "默认";
            const count = state.categoryCounts?.[current] ?? 0;
            return `${current} · ${count} 个快捷方式`;
          })()}">${options(categories, categories[0] || "默认")}</select>
          <small class="field-hint" id="categoryManageHint"></small>
        </label>
        <div class="button-row">
          <button class="ghost compact" data-category-move="-1" title="上移"><i data-lucide="chevron-up"></i><span>上移</span></button>
          <button class="ghost compact" data-category-move="1" title="下移"><i data-lucide="chevron-down"></i><span>下移</span></button>
        </div>
        <label class="category-editor-name">新名字
          <input id="categoryName" maxlength="40" placeholder="输入分类名称" autocomplete="off">
        </label>
        <div class="button-row">
          <button class="primary" id="createCategory"><i data-lucide="plus"></i><span>新增</span></button>
          <button class="ghost" id="renameCategory"><i data-lucide="pencil"></i><span>重命名</span></button>
          <button class="danger" id="deleteCategory"><i data-lucide="trash-2"></i><span>删除</span></button>
        </div>
      </div>
    </section>
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="sparkles"></i></span><div><h2>智能整理</h2><p>根据名称和目标路径为快捷方式匹配合适的分类。</p></div>
        ${toolOn("ai") ? `<button class="ghost compact" id="aiClassify" data-view="ai" title="AI 智能分类"><i data-lucide="brain-circuit"></i><span>AI 智能分类</span></button>` : ""}
        <button class="primary" id="autoClassify"><i data-lucide="sparkles"></i><span>一键智能分类</span></button></div>
      ${toolOn("ai") ? `<p class="field-hint">一键分类按关键词匹配，AI 分类使用已配置的模型。两者都会更新现有分类。</p>` : ""}
    </section>
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="layout-grid"></i></span><div><h2>全部快捷方式</h2><p>勾选后可以批量移动到分类或移除；改哪一行的分类，点那一行的分类即可。</p></div>
        <input id="tableFilter" class="table-filter" value="${esc(state.tableQuery)}" placeholder="过滤：名称 / 分类 / 路径" autocomplete="off" spellcheck="false" aria-label="过滤快捷方式"></div>
      <div id="shortcutTableBody">${shortcutTable(categories)}</div>
    </section>
  `;
}

// 「鼠标边角」：鼠标停到屏幕的角上满一小会儿，就触发一件事。
function cornersView() {
  return `
    ${header("鼠标边角")}
    ${cornerPanel()}
  `;
}

// 快捷方式大表分页：一次只把当前页的行放进 DOM。整张建下来的话（本机 275 行、每行一个带十几个选项的下拉框，
// 共三千多个选项）光布局就要两百多毫秒，点进设置中心会卡住小半秒。
const TABLE_PAGE_SIZE = 50;

// 「快捷方式」页的表用全量列表：启动页上正筛着的分类、搜着的词不带到表里来（以前搜着"set"进设置，表里就只剩 4 行）。
async function loadLibraryRows() {
  state.libraryRows = (await ListShortcuts({ category: "全部", query: "", sortBy: "name" })) || [];
}

function filteredTableRows() {
  const keyword = state.tableQuery.trim().toLowerCase();
  const real = state.libraryRows || [];
  return keyword
    ? real.filter((item) =>
        `${item.name}\n${item.category || ""}\n${item.exePath || ""}\n${item.lnkPath || ""}\n${item.aliases || ""}`.toLowerCase().includes(keyword))
    : real;
}

// 翻页条：表格上下各一条。上面的免得翻一页还要来回滚动，下面的免得翻完停在页尾。
function tablePager(pages, position) {
  if (pages < 2) return "";
  return `
    <nav class="table-pager ${position}" aria-label="快捷方式列表翻页">
      <button type="button" class="ghost compact" data-table-page="-1" ${state.tablePage <= 1 ? "disabled" : ""}><i data-lucide="chevron-left"></i><span>上一页</span></button>
      <span class="table-page-info">第 ${state.tablePage} / ${pages} 页</span>
      <button type="button" class="ghost compact" data-table-page="1" ${state.tablePage >= pages ? "disabled" : ""}><span>下一页</span><i data-lucide="chevron-right"></i></button>
    </nav>
  `;
}

function renderShortcutTable() {
  const body = document.querySelector("#shortcutTableBody");
  if (!body) return;
  body.innerHTML = shortcutTable(state.categories.filter((item) => item !== "全部"));
  drawActionIcons();
}

function shortcutTable(categories) {
  const visible = filteredTableRows();
  const pages = Math.max(1, Math.ceil(visible.length / TABLE_PAGE_SIZE));
  // 条目变少（删了、换了筛选）时把页码夹回范围内，别停在一页空的。
  state.tablePage = Math.min(Math.max(1, state.tablePage), pages);
  const start = (state.tablePage - 1) * TABLE_PAGE_SIZE;
  const rows = visible.slice(start, start + TABLE_PAGE_SIZE).map((item) => `
    <tr class="${state.rowSelection.has(Number(item.id)) ? "is-selected" : ""}">
      <td class="cell-select"><input type="checkbox" class="row-select" data-id="${item.id}" ${state.rowSelection.has(Number(item.id)) ? "checked" : ""} aria-label="选择 ${esc(item.name)}"></td>
      <td class="name-cell" title="${esc(item.name)}">${esc(item.name)}</td>
      <td><select class="row-category" data-id="${item.id}">${options(categories, item.category || "默认")}</select></td>
      <td>${esc(sourceLabel(item.sourceType))}</td>
      <td>${item.runCount}</td>
      <td class="path-cell" title="${esc(systemCommandFor(item)?.hint || item.exePath || item.lnkPath)}">${esc(systemCommandFor(item) ? systemCommandFor(item).hint || "" : item.exePath || item.lnkPath)}</td>
      <td class="cell-action"><button class="ghost compact row-remove" data-action="delete" data-id="${item.id}" title="只从启动页移除，不删除文件；可以撤销">移除</button></td>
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
      ${tablePager(pages, "table-pager-top")}
    </div>
    ${table(["", "名称", "分类", "来源", "次数", ["路径", "path-cell"], "操作"], rows || `<tr><td colspan="7" class="table-empty">${state.tableQuery.trim() ? "没有匹配的快捷方式" : "暂无快捷方式"}</td></tr>`, "shortcut-table")}
    ${tablePager(pages, "table-pager-end")}
  `;
}

function desktopVisibilityMarkup(compact = false) {
  return `<label class="checkline rule-toggle setting-toggle desktop-visibility" title="只切换 Windows 桌面图标，不影响已收录的快捷方式">
    <input id="desktopIconsVisible" type="checkbox" disabled aria-label="显示 Windows 桌面图标">
    <span>${compact ? "显示桌面图标" : "显示 Windows 桌面图标"}</span>
  </label>`;
}

let visibilityRequest = 0;
async function syncDesktopVisibility() {
  const input = app.querySelector("#desktopIconsVisible");
  if (!input || state.desktopVisibilityBusy) return;
  const request = ++visibilityRequest;
  try {
    const visible = await GetDesktopIconsVisible();
    if (request !== visibilityRequest || !input.isConnected) return;
    input.checked = visible;
    input.disabled = Boolean(state.desktopOperation);
    input.closest("label").removeAttribute("data-unavailable");
  } catch (error) {
    if (request !== visibilityRequest || !input.isConnected) return;
    input.disabled = true;
    input.closest("label").dataset.unavailable = readableError(error);
  }
}

async function changeDesktopVisibility(input) {
  if (state.desktopVisibilityBusy || state.desktopOperation) return;
  state.desktopVisibilityBusy = true;
  visibilityRequest++;
  const visible = input.checked;
  input.disabled = true;
  try {
    await SetDesktopIconsVisible(visible);
  } catch (error) {
    input.checked = !visible;
    showToast(readableError(error), "error");
  } finally {
    state.desktopVisibilityBusy = false;
    await syncDesktopVisibility();
  }
}

async function refreshDesktopIcons(button) {
  if (state.desktopOperation || button.disabled) return;
  button.disabled = true;
  try {
    const desktop = await ListShortcuts({desktopOnly:true, category:"", query:"", sortBy:"name"});
    const count = await RefreshDesktopIcons();
    for (const item of desktop || []) delete state.iconCache[iconKey(item)];
    if (count && state.view === "scan") await viewDesktopGroup();
    else if (count && state.view === "quick") await loadShortcuts({quiet:true,preserveLayout:true});
    showToast(count ? `正在刷新 ${count} 个桌面图标` : "没有可刷新的桌面图标");
  } finally {
    button.disabled = false;
  }
}

function desktopPreviewMarkup(preview) {
  const kinds = {desktop_link:"快捷方式",desktop_file:"文件",folder:"文件夹",desktop_shell:"系统图标"};
  return `<div class="migration-counts">${Object.entries(kinds)
    .filter(([kind])=>preview.counts[kind])
    .map(([kind,label])=>`<span>${label} <strong>${preview.counts[kind]}</strong></span>`).join("")}</div>
    <div class="migration-list" role="list" tabindex="0" aria-label="当前桌面图标">
      ${preview.entries.map((item,index)=>`<div class="migration-item" role="listitem">
        <span class="migration-icon" data-migration-icon="${index}"><i data-lucide="${({folder:"folder",desktop_file:"file-text",desktop_link:"app-window",desktop_shell:"monitor"})[item.kind] || "file-text"}"></i></span>
        <div><strong>${esc(item.name)}</strong><span title="${esc(item.path)}">${esc(item.kind === "desktop_shell" ? "Windows 系统图标" : item.path)}</span></div>
        <span class="migration-category" title="${esc(item.category)}"><i data-lucide="${categoryIcon(item.category)}"></i>${esc(item.category)}</span>
        <small class="${item.id ? "" : "is-new"}">${item.id ? "复用" : "新增"}</small>
      </div>`).join("")}
    </div>
    <label class="checkline rule-toggle migration-visibility">
      <input type="checkbox" id="migrationKeepVisible"><span>迁移后显示 Windows 桌面图标</span>
    </label>
    <p class="migration-notice"><i data-lucide="shield-check"></i><span>原文件不移动。一键恢复会还原桌面显示并撤销本次新增。</span></p>`;
}

function observeDesktopPreview(dialog, entries) {
  const list = dialog.querySelector(".migration-list");
  const queue = [];
  let running = 0;
  const pump = () => {
    while (list.isConnected && queue.length && running < 4) {
      const slot = queue.shift();
      const row = entries[Number(slot.dataset.migrationIcon)];
      running++;
      GetIconBase64(row.path, "", "desktop_preview", row.name)
        .then(icon => {
          if (slot.isConnected && icon) slot.innerHTML = `<img alt="" decoding="async" src="${esc(icon)}">`;
        }).catch(()=>{}).finally(()=>{running--;pump()});
    }
  };
  const observer = new IntersectionObserver(changes => {
    for (const change of changes) {
      if (!change.isIntersecting) continue;
      observer.unobserve(change.target);
      queue.push(change.target);
    }
    pump();
  },{root:list,rootMargin:"110px"});
  list.querySelectorAll("[data-migration-icon]").forEach(el=>observer.observe(el));
  return ()=>{observer.disconnect();queue.length=0};
}

async function viewDesktopGroup() {
  if (!desktopCategory()) return;
  state.selectedCategory = desktopCategory();
  state.query = "";
  state.activeIndex = -1;
  await setView("quick");
}

async function syncScannedLibrary() {
  const rows = state.scanResults;
  if (!rows.length || state.busy) return;
  const matches = await ScanLibraryMatches(scanPayload(rows));
  if (state.busy || rows !== state.scanResults) return;
  rows.forEach((item,index) => {
    if (Object.hasOwn(matches,index)) {
      if (item.status === "新增") {
        item.beforeMigration = {category:item.category,selected:item.selected};
        item.selected = false;
      }
      item.status = "已存在";
      item.category = matches[index] || "默认";
    } else if (item.status === "已存在") {
      item.status = "新增";
      item.selected = false;
      Object.assign(item,item.beforeMigration);
      delete item.beforeMigration;
    }
  });
  persistScanSession(true);
}

async function changeDesktopMigration(restore) {
  if (state.busy || state.scanWriting || state.desktopOperation || state.desktopVisibilityBusy) return;
  const snapshot = state.overview?.desktop;
  if (Boolean(snapshot?.active) !== restore) return;
  const indicate = message => {
    state.desktopOperation = message;
    const visibility = app.querySelector("#desktopIconsVisible");
    if (visibility) visibility.disabled = true;
    const action = document.querySelector(restore ? "#restoreDesktop" : "#migrateDesktop");
    if (action) {
      action.disabled = true;
      action.querySelector("span").textContent = message;
    }
    syncScanSources();
    syncScanToolbar();
  };
  let changed = false;
  try {
    if (restore) {
      indicate("恢复中");
      const report = await RestoreDesktopMigration(snapshot.token);
      if (state.selectedCategory === desktopCategory()) state.selectedCategory = "全部";
      showToast(`已恢复桌面 · 撤销 ${report.removed} 个入口` + (report.kept ? ` · ${report.kept} 项已变更` : ""));
    } else {
      indicate("读取中");
      const preview = await PreviewDesktopMigration();
      if (state.view !== "scan") return;
      const confirmed = await openShortcutDialog({
        title:`迁移桌面 · ${preview.total} 项`, icon:"monitor-down",
        message:`自动分类 ${preview.total-preview.existing} 项，保留 ${preview.existing} 项原分类。隐藏会同时影响今后新增的桌面图标。`,
        confirmLabel:preview.wasHidden ? "确认迁移" : "迁移并隐藏",
        desktopPreview:preview,
      });
      if (!confirmed || state.view !== "scan") return;
      indicate("迁移中");
      const result = await MigrateDesktopWithVisibility(preview.token, confirmed.visible);
      for (const entry of preview.entries) {
        if (!entry.id && entry.kind === "desktop_link") delete state.iconCache[iconKey({lnkPath:entry.path, sourceType:entry.kind})];
      }
      if (state.view !== "scan") {
        showToast(`已收录 ${result.total} 项 · 快照已保存`,"success",{label:"查看桌面",run:viewDesktopGroup});
      }
    }
    changed = true;
  } catch (error) {
    showToast(readableError(error),"error");
    // A failed visibility change can leave a pending snapshot. Keep its
    // recovery control available even if the commit response was lost.
    changed = true;
  } finally {
    state.desktopOperation = "";
    if (changed) {
      await syncScannedLibrary().catch(error=>showToast(readableError(error),"error"));
      await refreshAll();
    } else if (state.view === "scan") {
      const action = document.querySelector("#migrateDesktop");
      if (action) {
        action.disabled = false;
        action.querySelector("span").textContent = "迁移桌面";
      }
      syncDesktopVisibility();
      syncScanSources();
      syncScanToolbar();
    }
  }
}

// 结果列表单独滚动，保留底部加入和生成操作。
function scanView() {
  const scope = scanScope(state.scanResults, state);
  const locked = state.busy || state.scanWriting;
  const snapshot = state.overview?.desktop;
  const migrating = Boolean(state.desktopOperation);
  const migrateButton = snapshot?.active ? "" : `<button class="ghost" id="migrateDesktop" title="预览并迁移整个 Windows 桌面" ${locked || migrating ? "disabled" : ""}>
    <i data-lucide="monitor-down"></i><span>${migrating ? state.desktopOperation : "迁移桌面"}</span></button>`;
  const sources = [
    ["scanStartMenu", "开始菜单", "layout-grid", state.includeStartMenu],
    ["scanDesktop", "桌面快捷方式", "monitor", state.includeDesktop],
    ["scanUWP", "应用商店", "app-window", state.includeUWP],
  ];
  const runButton = state.busy
    ? `<button class="ghost" id="stopScan" ${state.scanStopping ? "disabled" : ""}><i data-lucide="x"></i><span>${state.scanStopping ? "停止中" : "停止扫描"}</span></button>`
    : `<button class="primary" id="scanButton"><i data-lucide="scan-search"></i><span>${state.scanFinished ? "重新扫描" : "开始扫描"}</span></button>`;
  return `
    ${header("扫描程序", "", `<button type="button" class="scan-tool" data-settings-view="rules" title="扫描规则" aria-label="扫描规则"><i data-lucide="sliders-horizontal"></i></button>${migrateButton}${runButton}`)}
    ${snapshot?.active ? `<div class="migration-status" role="status">
      <i data-lucide="history"></i>
      <div><strong>${snapshot.pending ? "桌面迁移未完成" : "桌面快照"} · ${snapshot.total} 项</strong>
        <span>${esc(new Date(snapshot.createdAt).toLocaleString("zh-CN",{hour12:false}))} · 新增 ${snapshot.added} 项</span></div>
      ${desktopVisibilityMarkup(true)}
      <button id="refreshDesktopIcons" class="scan-tool" title="刷新桌面快捷方式图标" aria-label="刷新桌面快捷方式图标" ${migrating || !snapshot.available ? "disabled" : ""}><i data-lucide="refresh-cw"></i></button>
      <button id="viewDesktopGroup" class="ghost" ${migrating ? "disabled" : ""}>查看分类</button>
      <button id="restoreDesktop" class="ghost" title="恢复迁移前的显示状态，撤销本次新增的 ${snapshot.added} 个入口" ${locked || migrating ? "disabled" : ""}><i data-lucide="rotate-ccw"></i><span>${migrating ? state.desktopOperation : "一键恢复"}</span></button>
    </div>` : ""}
    <div class="scan-sources">
      <div class="scan-source-options" role="group" aria-label="扫描来源">
        ${sources.map(([id,label,icon,on]) => `<label class="scan-source" ${id === "scanDesktop" ? 'title="只查找桌面的程序快捷方式，不隐藏图标"' : ""}>
          <input type="checkbox" id="${id}" ${on ? "checked" : ""} ${locked ? "disabled" : ""}>
          <i data-lucide="${icon}"></i><span>${label}</span><i data-lucide="check"></i>
        </label>`).join("")}
        <span id="scanSummary" role="status">${esc(state.scanSummary)}</span>
      </div>
      <div class="scan-path-line">
        <div class="scan-location">
          <button type="button" id="pickScanPath" class="scan-tool" title="浏览文件夹" aria-label="浏览文件夹" ${locked ? "disabled" : ""}><i data-lucide="folder-open"></i></button>
          <input id="scanPath" aria-label="扫描目录" value="${esc(state.scanPath || "")}" placeholder="添加扫描目录" spellcheck="false" autocomplete="off" ${locked ? "disabled" : ""}>
          <button class="scan-tool" id="clearScanPath" title="移除扫描目录" aria-label="移除扫描目录" ${locked ? "disabled" : ""}><i data-lucide="x"></i></button>
        </div>
        <label class="scan-option" title="在自选目录中同时查找 .lnk 快捷方式">
          <input type="checkbox" id="scanLinks" ${state.includeLinks ? "checked" : ""}>包含快捷方式
        </label>
      </div>
      ${state.busy ? `<div class="scan-progress" id="scanProgress"><span class="scan-progress-text" id="scanProgressText">${esc(scanProgressLabel(state.scanProgress))}</span></div>` : ""}
    </div>
    <section class="panel scan-panel" aria-label="发现结果">
      <div class="scan-results-heading" ${state.scanResults.length ? "" : "hidden"}>
        <div class="scan-tabs" role="group" aria-label="结果状态">
        ${[["all","全部"],["fresh","新增"],["existing","已存在"],["selected","已选"]].map(([key,label]) =>
          `<button type="button" data-scan-status="${key}" aria-pressed="${state.scanStatus===key}">${label}<span>${scope.stats[key]}</span></button>`).join("")}
        </div>
        <div class="scan-query">
          <select id="scanSource" aria-label="按来源筛选">${scanSourceOptions()}</select>
          <div class="scan-find"><i data-lucide="search"></i><input id="scanFilter" type="search" value="${esc(state.scanFilter)}" placeholder="搜索名称、分类或路径" autocomplete="off" spellcheck="false" aria-label="过滤扫描结果"></div>
        </div>
      </div>
      <div class="scan-selection" ${state.scanResults.length ? "" : "hidden"}>
        <input id="scanSelectVisible" type="checkbox" aria-label="选择当前筛选的所有结果" title="全选或取消当前筛选结果">
        <button data-scan-select-all>全选新增</button>
        <button data-scan-unselect>取消勾选</button>
        <button class="scan-tool" data-scan-category="-1" title="批量设置分类" aria-label="批量设置分类"><i data-lucide="folder-input"></i></button>
        ${toolOn("ai") ? '<button class="scan-tool" data-ai-review title="AI 检查已选项" aria-label="AI 检查已选项"><i data-lucide="brain-circuit"></i></button>' : ""}
        <span id="scanResultCount" aria-live="polite"></span>
        <div class="scan-pager">
          <button class="scan-tool" data-scan-page="-1" title="上一页" aria-label="上一页"><i data-lucide="chevron-left"></i></button>
          <span></span>
          <button class="scan-tool" data-scan-page="1" title="下一页" aria-label="下一页"><i data-lucide="chevron-right"></i></button>
        </div>
        <button class="scan-tool" data-scan-clear title="清空本次扫描结果" aria-label="清空结果"><i data-lucide="trash-2"></i></button>
      </div>
      <div class="scan-advice" aria-live="polite"></div>
      <div id="scanResultsBody" aria-busy="${state.busy}">${scanTable(scope)}</div>
      <div class="scan-footer-actions" ${state.scanResults.length ? "" : "hidden"}>
        <button type="button" class="scan-output-link" id="outputToggle" title="${esc(outputDirLabel())}" aria-label="文件输出设置"><i data-lucide="folder-open"></i><span>${esc(outputDirLabel())}</span></button>
        <span class="scan-footer-spacer"></span>
        <button class="ghost" id="generateButton"><i data-lucide="file-output"></i><span>生成快捷方式</span></button>
        <button class="primary" id="addScanButton"><i data-lucide="layout-grid"></i><span>加入启动页</span></button>
      </div>
    </section>
    <details class="panel output-panel" id="outputSection">
      <summary class="output-summary">
        <span class="panel-icon"><i data-lucide="file-output"></i></span>
        <div><h2>文件输出设置</h2></div>
        <i class="output-summary-chevron" data-lucide="chevron-down"></i>
      </summary>
      <div class="output-section-body" id="outputSectionBody">${outputSectionBody()}</div>
    </details>
  `;
}

function scanSourceOptions() {
  const sources = [...new Set(state.scanResults.map(item => item.sourceType))].sort();
  return `<option value="">全部来源</option>` + sources.map(source => `<option value="${esc(source)}" ${source === state.scanSource ? "selected" : ""}>${esc(sourceLabel(source))}</option>`).join("");
}

// outputDirLabel 是扫描页脚上显示的输出目录：没设过就是默认的那个；太长时只留最后两级。
function outputDirLabel() {
  const path = String(state.outputPath || state.settings?.settings?.output_path || "").trim();
  if (!path) return "桌面 MyTestShortcuts";
  const parts = path.split(/[\\/]+/).filter(Boolean);
  return parts.length > 2 ? `…\\${parts.slice(-2).join("\\")}` : path;
}

// 扫描页脚和输出目录那一块的输入框跟着新的目录走，不重画整页（重画会把刚展开的那一块收起来）。
function syncOutputLabels() {
  const label = document.querySelector("#outputToggle span");
  if (label) {
    label.textContent = outputDirLabel();
    label.parentElement.title = outputDirLabel();
  }
  const input = document.querySelector("#outputPathInput");
  if (input) input.value = state.outputDraft ?? state.outputPath;
}

// 输出目录那一块的内容（在扫描页最下面，默认收起）。
function outputSectionBody() {
  return `
    <label class="scan-option scan-add-option"><input id="scanAlsoAdd" type="checkbox" ${state.scanAlsoAdd ? "checked" : ""}>生成文件时同时加入启动页</label>
    <div class="scan-controls output-controls">
      <label class="field-grow">输出目录
        <input id="outputPathInput" value="${esc(state.outputDraft ?? state.outputPath)}" placeholder="留空则用桌面上的 MyTestShortcuts" spellcheck="false">
      </label>
      <button class="ghost" id="outputResolve" title="填回默认的输出目录（桌面上的 MyTestShortcuts），点「保存目录」才生效"><i data-lucide="folder-open"></i><span>用默认目录</span></button>
      <button class="ghost" id="pickOutputFolder"><i data-lucide="folder-input"></i><span>浏览…</span></button>
      <button class="primary" id="outputSave"><i data-lucide="check"></i><span>保存目录</span></button>
      <button class="ghost compact" id="outputPreviewBtn" title="重新读一遍这个目录里已经有哪些 .lnk"><i data-lucide="refresh-cw"></i><span>刷新</span></button>
    </div>
    <div class="output-preview">${outputPreviewMarkup()}</div>
  `;
}

function scanTable(scope) {
  if (!scope.rows.length) {
    const filtered = state.scanResults.length > 0;
    const label = filtered ? "没有匹配的结果" : state.busy ? "正在查找程序" : state.scanFinished ? "未发现符合规则的程序" : "还没有扫描结果";
    return `<div class="scan-list scan-list-empty">
      <div class="empty empty-scan">
        <div class="empty-symbol"><i data-lucide="${filtered ? "search" : "scan-search"}"></i></div>
        <strong>${label}</strong>
        ${filtered ? `<button type="button" class="ghost" data-scan-reset>清除筛选</button>` : ""}
      </div>
    </div>`;
  }
  const locked = state.busy || state.scanWriting;
  return `<div class="scan-list" role="list" aria-label="扫描发现结果">
    ${scope.slice.map(({ item, index }) => {
      const path = scanPathLabel(item);
      const detail = item.args && item.sourceType !== "uwp" ? path + " " + item.args : path;
      const tag = item.category || "默认";
      const alternatives = item.allExes?.length || 0;
      return `<article class="scan-result-item ${item.selected ? "is-selected" : ""}" role="listitem" data-scan-index="${index}">
        <input type="checkbox" data-scan-index="${index}" ${item.selected ? "checked" : ""} ${locked ? "disabled" : ""} aria-label="选择 ${esc(item.name)}">
        ${scanRowIcon(item,index)}
        <div class="scan-result-copy">
          <div class="scan-name-line">
            <strong title="${esc(item.name)}">${esc(item.name)}</strong>
            ${alternatives>1 ? `<button type="button" class="scan-candidate-trigger" data-scan-candidates="${index}" ${locked ? "disabled" : ""} title="选择主程序">${alternatives} 个候选</button>` : ""}
          </div>
          <span class="scan-result-path" title="${esc(detail)}">${esc(detail)}</span>
        </div>
        <span class="scan-result-source">${esc(sourceLabel(item.sourceType))}</span>
        <button type="button" class="scan-category" data-scan-category="${index}" title="分类：${esc(tag)}" ${locked || item.status !== "新增" ? "disabled" : ""}><span>${esc(tag)}</span>${item.status === "新增" ? '<i data-lucide="chevron-down"></i>' : ""}</button>
        ${status(item.status)}
      </article>`;
    }).join("")}
  </div>`;
}
function outputPreviewMarkup() {
  if (!state.outputPreview.length) {
    return `<div class="output-empty">
      <div class="empty-symbol"><i data-lucide="file-output"></i></div>
      <strong>这个目录里还没有 .lnk 文件</strong>
    </div>`;
  }
  return `
    <div class="output-list-heading"><h2>已有的快捷方式文件</h2><span>共 ${state.outputPreview.length} 个</span></div>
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

function aiView() {
  const ai = state.ai;
  const configured = Boolean(ai.baseUrl && ai.model);
  return `
    ${header("AI 模型")}
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="cable"></i></span><div><h2>模型连接</h2><p>支持兼容 OpenAI 接口的云端服务和本地模型。</p></div></div>
      <div class="scan-controls ai-fields">
        <label class="field-grow">接口地址
          <input id="aiBaseUrl" value="${esc(ai.baseUrl)}" placeholder="https://api.deepseek.com/v1" autocomplete="off" spellcheck="false" aria-label="接口地址">
          <span class="field-hint">仅填写域名时自动补全 /v1</span>
        </label>
        <label class="field-grow">模型名称
          <input id="aiModel" value="${esc(ai.model)}" placeholder="deepseek-chat" autocomplete="off" spellcheck="false" aria-label="模型名称">
          <span class="field-hint">与服务端的模型 ID 一致</span>
        </label>
        <label class="field-grow">API Key
          <span class="ai-key-row">
            <input id="aiApiKey" type="password" placeholder="${ai.hasKey ? "留空则不修改" : "云端服务必填，本机服务可留空"}" autocomplete="new-password" spellcheck="false" aria-label="API Key">
            <button type="button" class="ghost compact" id="aiToggleKey" title="显示 / 隐藏" aria-label="显示或隐藏密钥"><i data-lucide="eye"></i></button>
            ${ai.hasKey ? `<button type="button" class="ghost compact" id="aiClearKey" title="删除已保存的密钥" aria-label="删除已保存的密钥"><i data-lucide="trash-2"></i></button>` : ""}
          </span>
          <span class="field-hint">${ai.hasKey ? `已保存 ${esc(ai.keyHint)}。` : ""}密钥仅保存在本机 config/config.ini，不随数据导出。</span>
        </label>
      </div>
      <div class="ai-actions">
        <span class="ai-status" id="aiStatus" role="status">${configured ? `当前：${esc(ai.model)}` : "尚未配置"}</span>
        <button class="ghost" id="aiTest"><i data-lucide="plug"></i><span>测试连接</span></button>
        <button class="primary" id="aiSave"><i data-lucide="check"></i><span>保存</span></button>
      </div>
    </section>
    <div data-ai-options></div>
    <section class="panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="brain-circuit"></i></span><div><h2>AI 智能分类</h2><p>把全部快捷方式交给模型，重新归入现有分类。</p></div><button class="primary" id="aiClassify" ${configured ? "" : "disabled"} title="${configured ? "" : "先保存模型连接"}"><i data-lucide="brain-circuit"></i><span>开始分类</span></button></div>
      <p class="field-hint">只发送名称、程序文件名和现有分类，不发送完整路径。识别成功的条目会更新分类，未识别的保留原分类。</p>
    </section>
  `;
}

// 「清理去重」。分析出来的每一组默认都勾着待清理，所以判定宁可漏报也不能误报（见后端 looksSimilar）。
function dedupView() {
  return `
    ${header("清理去重")}
    <section class="panel">
      <div class="scan-controls">
        <label class="field-grow dedup-threshold">名称相似度
          <span class="range-line"><input id="dedupThreshold" type="range" min="0.1" max="1" step="0.05" value="${state.dedupThreshold}"><output id="dedupThresholdValue">${state.dedupThreshold}</output></span>
          <small class="field-hint">默认 0.6，数值越高匹配越严格。</small>
        </label>
        <button class="primary" id="dedupAnalyze" ${state.dedupBusy ? "disabled" : ""}><i data-lucide="copy-check"></i><span>${state.dedupBusy ? "分析中…" : "开始分析"}</span></button>
      </div>
      ${state.dedupGroups.length ? dedupGroupsMarkup() : dedupEmpty()}
    </section>
    ${state.dedupGroups.length ? dedupDockMarkup() : ""}
  `;
}

// 去重的操作条钉在窗口底下：结果动辄几十组、几千像素长，翻到哪儿都能直接清理。
function dedupDockMarkup() {
  const suggested = dedupSuggestedCount();
  const checked = state.dedupChecked.size;
  return `
    <div class="action-dock dedup-dock" aria-live="polite">
      <span class="action-dock-text">发现 <strong>${state.dedupGroups.length}</strong> 组，建议清理 <strong>${suggested}</strong> 项，已勾选 <strong id="dedupCheckedCount">${checked}</strong> 项</span>
      <div class="action-dock-actions">
        <button class="ghost compact" data-dedup-preset="suggested"><i data-lucide="copy-check"></i><span>按建议勾选</span></button>
        <button class="ghost compact" data-dedup-preset="none"><i data-lucide="x"></i><span>全不选</span></button>
        <button class="danger" id="dedupClean" ${checked ? "" : "disabled"}><i data-lucide="trash-2"></i><span>清理勾选项</span></button>
      </div>
    </div>`;
}

function dedupGroupsMarkup() {
  const suggested = dedupSuggestedCount();
  const checked = state.dedupChecked;
  const isChecked = (item) => checked.has(Number(item.id));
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
        <span class="dedup-group-keep" title="保留分 = 启动次数 + 来源权重；分数最高的一项被建议保留">${group.items.map((item) => `${item.keep ? "保留分 " + item.score : ""}`).filter(Boolean)[0] || ""}</span>
        <span class="dedup-group-count">${group.items.length} 项 · 建议清理 ${group.items.filter((item) => !item.keep).length} 项</span>
      </button>
      <div class="dedup-items">
        ${group.items.map((item) => `
          <div class="dedup-item ${isChecked(item) ? "is-remove" : "is-keep"}">
            <label class="scan-check" title="勾选后点击「清理勾选项」移除">
              <input class="dedup-del" data-id="${item.id}" type="checkbox" ${isChecked(item) ? "checked" : ""} aria-label="清理 ${esc(item.name)}">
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
    <p class="field-hint dedup-legend">每一组建议保留得分最高的一项（保留分 = 启动次数 + 来源权重），点组名可以折叠。</p>
    ${groups}
  `;
}

function dedupEmpty() {
  return `<div class="empty empty-scan">
    <div class="empty-symbol"><i data-lucide="copy-check"></i></div>
    <strong>尚未分析</strong>
  </div>`;
}

function dedupSuggestedCount() {
  return state.dedupGroups.reduce((total, group) => total + group.items.filter((item) => !item.keep).length, 0);
}

function findDedupItem(id) {
  return state.dedupGroups.flatMap((group) => group.items).find((item) => Number(item.id) === id);
}

// 勾选状态只落在 DOM 上，这里同步勾选集合、行高亮和汇总（计数 / 清理按钮），不整页重绘。
function syncDedupRow(row) {
  const box = row?.querySelector(".dedup-del");
  if (!row || !box) return;
  const id = Number(box.dataset.id);
  if (box.checked) state.dedupChecked.add(id);
  else state.dedupChecked.delete(id);
  row.classList.toggle("is-remove", box.checked);
  row.classList.toggle("is-keep", !box.checked);
  const count = document.querySelector("#dedupCheckedCount");
  if (count) count.textContent = String(state.dedupChecked.size);
  const clean = document.querySelector("#dedupClean");
  if (clean) clean.disabled = !state.dedupChecked.size;
}

// 「扫描规则」。三个独立的开关排一行；四个名单各自带着管它的开关（以前开关在上面、名单在下面，隔着一屏）。
// 改了什么先记在 state.rulesDraft 里：切主题、窗口重新获得焦点都会重画页面，没保存的修改不能因此丢了。
function rulesView() {
  const bundle = state.settings || { rules: {}, lists: {} };
  const switches = [
    ["enable_size_filter", "文件大小过滤", "跳过体积异常的可执行文件。", "hard-drive"],
    ["enable_deduplication", "扫描时去重", "合并目标和启动参数相同的入口。", "copy-check"],
    ["enable_smart_root", "识别主程序", "合并同目录中的候选程序。", "scan-search"],
  ];
  const lists = [
    ["blocklist", "文件黑名单", "shield-check", "enable_blacklist", "启用黑名单", "扫描时跳过名单里的文件名。"],
    ["ignored_dirs", "忽略目录", "folder-open", "enable_ignored_dirs", "忽略这些目录", "跳过依赖、缓存等干扰目录。"],
    ["prog_runtimes", "运行时程序", "monitor", "enable_prog_filter", "过滤编程运行时", "跳过 python、node、java 等解释器本体。"],
    ["bad_path_keywords", "低质量路径关键词", "alert-triangle", "enable_bad_path", "排除低质量路径", "过滤卸载器、临时目录等低价值目标。"],
  ];
  return `
    ${header("扫描规则", "", `<button class="ghost" data-settings-view="scan"><i data-lucide="scan-search"></i><span>扫描程序</span></button>`)}
    <section class="settings-grid rules-switches">
      ${switches.map(([key, label, description, icon]) => ruleSwitch(key, label, description, icon)).join("")}
    </section>
    <section class="scan-rule-options">
      <div class="scan-size-limits" ${ruleEnabled("enable_size_filter") ? "" : "hidden"}>
        <span>文件大小</span>
        <label>最小<input type="number" data-rule-size="min_kb" min="0" max="2147483647" required step="1" value="${esc(ruleSize("min_kb"))}"> KB</label>
        <label>最大<input type="number" data-rule-size="max_mb" min="0" max="2147483647" required step="1" value="${esc(ruleSize("max_mb"))}"> MB</label>
        <small>上限 0 表示不限</small>
      </div>
      <div class="scan-selection-defaults">
        <span>默认勾选</span>
        ${[["default_check_new","新增程序"],["default_check_existing","已存在的程序"]].map(([key,label])=>`<label><input type="checkbox" data-rule="${key}" ${ruleEnabled(key) ? "checked" : ""}>${label}</label>`).join("")}
        <label class="scan-rule-exclude"><input type="checkbox" data-rule="exclude_uninstallers" ${ruleEnabled("exclude_uninstallers") ? "checked" : ""}>过滤卸载入口</label>
      </div>
    </section>
    <section class="settings-grid rules-lists">
      ${lists.map(([key, label, icon, rule, ruleLabel, ruleDescription]) => listEditor(key, label, icon, bundle.lists?.[key], ruleSwitchControl(rule, ruleLabel, ruleDescription))).join("")}
    </section>
    <div class="action-dock rules-dock" id="rulesDock" ${rulesDirty() ? "" : "hidden"}>
      <span class="action-dock-text"><i data-lucide="pencil"></i>规则尚未保存</span>
      <div class="action-dock-actions">
        <button class="ghost compact" id="rulesRevert">放弃修改</button>
        <button class="primary compact" id="saveRules"><i data-lucide="check"></i><span>保存规则</span></button>
      </div>
    </div>
  `;
}

// ruleSwitch 是一张开关卡片：图标、名字、一句话说明，下面一枚开关。
function ruleSwitch(key, label, description = "", icon = "sliders-horizontal") {
  const checked = ruleEnabled(key);
  return `<div class="panel rule-card">
    <div class="panel-heading"><span class="panel-icon"><i data-lucide="${icon}"></i></span><div><h2>${esc(label)}</h2>${description ? `<p>${esc(description)}</p>` : ""}</div></div>
    <label class="checkline rule-toggle"><input data-rule="${key}" type="checkbox" ${checked ? "checked" : ""}> <span>${checked ? "已启用" : "已停用"}</span></label>
  </div>`;
}

// ruleSwitchControl 只是开关本身加旁边那句「已启用 / 已停用」，放在名单卡片的标题栏右边。
function ruleSwitchControl(key, _label, description) {
  const checked = ruleEnabled(key);
  return `<label class="checkline rule-toggle list-editor-switch" title="${esc(description || "")}"><input data-rule="${key}" type="checkbox" ${checked ? "checked" : ""}> <span>${checked ? "已启用" : "已停用"}</span></label>`;
}

// ruleEnabled 读一个开关：没保存的修改优先，其次是存下来的值，再没有按启用算。
function ruleEnabled(key) {
  if (state.rulesDraft?.rules && key in state.rulesDraft.rules) return state.rulesDraft.rules[key];
  return savedRule(key);
}

function savedRule(key) {
  return (state.settings?.rules?.[key] ?? (key === "default_check_existing" || key === "enable_size_filter" ? "false" : "true")) === "true";
}

function ruleSize(key) {
  return state.rulesDraft?.sizes?.[key] ?? state.settings?.rules?.[key] ?? (key === "min_kb" ? "50" : "200");
}

function listEditor(key, label, icon, values = [], control = "") {
  const saved = (values || []).join("\n");
  const content = state.rulesDraft?.lists && key in state.rulesDraft.lists ? state.rulesDraft.lists[key] : saved;
  return `
    <div class="panel list-editor-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="${icon}"></i></span><div><h2>${esc(label)}</h2><p>每行一条，保存后生效。</p></div>${control}</div>
      <textarea class="list-editor" data-list="${key}" rows="8" spellcheck="false">${esc(content)}</textarea>
    </div>
  `;
}

// captureRulesDraft 把页面上的开关和名单原样记下来（还没保存）：之后不管重画几次，看到的都是自己改过的。
function captureRulesDraft() {
  const draft = { rules: {}, lists: {}, sizes: {} };
  document.querySelectorAll("[data-rule-size]").forEach((item) => { draft.sizes[item.dataset.ruleSize] = item.value; });
  document.querySelectorAll("[data-rule]").forEach((item) => { draft.rules[item.dataset.rule] = item.checked; });
  document.querySelectorAll(".list-editor").forEach((item) => { draft.lists[item.dataset.list] = item.value; });
  state.rulesDraft = draft;
  syncRulesDock();
}

// 规则有没有改动：和存下来的值比一遍。只动了光标、内容没变不算。
function rulesDirty() {
  if (!state.rulesDraft) return false;
  const rules = state.settings?.rules || {};
  const lists = state.settings?.lists || {};
  return Object.entries(state.rulesDraft.rules).some(([key, value]) => savedRule(key) !== value)
    || Object.entries(state.rulesDraft.sizes).some(([key, value]) => value !== (rules[key] ?? (key === "min_kb" ? "50" : "200")))
    || Object.entries(state.rulesDraft.lists).some(([key, value]) => value !== (lists[key] || []).join("\n"));
}

function syncRulesDock() {
  const dock = document.querySelector("#rulesDock");
  if (dock) dock.hidden = !rulesDirty();
}

// 「数据管理」：备份、维护、迁移。每个动作只出现一次（以前「检测失效条目」「整理数据库」各有两个入口）。
function dataView() {
  const total = state.overview?.total ?? 0;
  const categoryCount = Math.max(0, (state.overview?.categories?.length ?? 1) - 1);
  return `
    ${header("数据管理", "", `<button class="ht-revert" id="refreshData" title="刷新数据和备份列表" aria-label="刷新数据和备份列表"><i data-lucide="refresh-cw"></i></button>`)}
    <section class="panel data-panel">
      <dl>
        <dt>快捷方式</dt><dd class="data-strong">${Number(total)} 项 · ${categoryCount} 个分类</dd>
        <dt>项目目录</dt><dd class="data-path">${esc(state.settings?.paths?.projectRoot || "")}${copyButton(state.settings?.paths?.projectRoot)}</dd>
        <dt>数据库</dt><dd class="data-path">${esc(state.overview?.dbPath || state.settings?.paths?.userDB || "")}${copyButton(state.overview?.dbPath || state.settings?.paths?.userDB || "")}</dd>
        <dt>占用</dt><dd class="data-strong">${state.dataStats ? `${formatSize(state.dataStats.dbSize)} · 图标缓存 ${Number(state.dataStats.iconCacheRows)} 条` : "—"}</dd>
        <dt>配置文件</dt><dd class="data-path">${esc(state.settings?.paths?.configFile || "")}${copyButton(state.settings?.paths?.configFile)}</dd>
        <dt>输出目录</dt><dd class="data-path">${esc(state.settings?.settings?.output_path || "桌面 MyTestShortcuts")}${copyButton(state.settings?.settings?.output_path)}</dd>
      </dl>
      <div class="button-row">
        <button class="primary" id="backupData"><i data-lucide="hard-drive"></i><span>备份数据库</span></button>
        <button class="ghost" id="exportData"><i data-lucide="file-output"></i><span>导出数据</span></button>
        <button class="ghost" id="importData"><i data-lucide="folder-input"></i><span>导入数据</span></button>
      </div>
    </section>
    ${brokenSection()}
    ${backupSection()}
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="shield-check"></i></span><div><h2>维护</h2></div></div>
      <div class="button-row">
        <button class="ghost" id="vacuumDB"><i data-lucide="database"></i><span>整理数据库</span></button>
        <button class="ghost" id="resetWindowPos"><i data-lucide="maximize-2"></i><span>重置窗口位置</span></button>
        <button class="ghost" id="openLogsDir"><i data-lucide="folder-open"></i><span>打开日志目录</span></button>
        <button class="ghost" id="openConfigDir"><i data-lucide="folder-input"></i><span>打开配置目录</span></button>
      </div>
      <div class="reset-data-row">
        <button class="danger" id="resetData"><i data-lucide="trash-2"></i><span>重置数据库</span></button>
      </div>
    </section>
  `;
}

function brokenSection() {
  const broken = state.broken;
  // 三类分开报：应用入口已不存在（应用卸载 / 升级后入口变了）、路径为空（多半是导入来的残缺条目）、文件真的丢了。
  const emptyTarget = broken ? broken.items.filter((item) => !(item.exePath || item.lnkPath)).length : 0;
  const gone = broken ? broken.gone || 0 : 0;
  const parts = [];
  if (gone) parts.push(`${gone} 项的应用入口已不存在`);
  if (emptyTarget) parts.push(`${emptyTarget} 项连目标路径都没有`);
  const detail = parts.length ? `（其中 ${parts.join("，")}）` : "";
  const summary = broken
    ? broken.total
      ? `检测完成：${broken.total} 项失效${detail}。`
      : "没有失效条目，一切正常。"
    : "检测已移动、删除或卸载的目标。清理后可撤销。";
  return `
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="alert-triangle"></i></span><div><h2>失效条目</h2><p>${summary}</p></div>
      ${broken && broken.total
        ? `<button class="danger compact" id="cleanBroken"><i data-lucide="trash-2"></i><span>清理 ${broken.total} 项</span></button>`
        : broken ? "" : `<button class="ghost compact" id="checkBroken" ${state.brokenScanning ? "disabled" : ""}><i data-lucide="scan-search"></i><span>${state.brokenScanning ? "检测中…" : "开始检测"}</span></button>`}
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
      ${backups.length ? `<div class="backup-list database-backups" role="list">
        ${backups.map((file, index) => `
          <div class="backup-item" role="listitem">
            <span class="backup-name" title="${esc(file.path)}">${esc(file.name)}</span>
            <span class="backup-meta">${formatSize(file.size)} · ${esc(file.modified)}</span>
            <span class="backup-kind">${index === 0 ? `<span class="backup-latest">最新</span>` : file.name.startsWith("auto_") ? `<span class="backup-auto">自动</span>` : ""}</span>
            <button type="button" class="ghost compact" data-restore-backup="${esc(file.path)}" title="恢复 ${esc(file.name)}" aria-label="恢复 ${esc(file.name)}" ${state.brokenScanning ? "disabled" : ""}>恢复</button>
          </div>
        `).join("")}
      </div>` : ""}
    </section>
  `;
}

// ---------- 设置：桌面格子和小组件 ----------
// 桌面格子的种类和标题，和后端的 fenceKinds 一致；顺序就是桌面上的排列顺序。
const FENCE_KINDS = { shortcut: "快捷方式", folder: "文件夹", file: "文件", system: "系统" };
const FENCE_KIND_ORDER = ["shortcut", "folder", "file", "system"];

function fenceKindList(fence) {
  return FENCE_KIND_ORDER.filter((kind) => (fence?.kinds || {})[kind] > 0);
}

function fenceKindsText(fence) {
  return fenceKindList(fence).map((kind) => `${FENCE_KINDS[kind]} ${fence.kinds[kind]} 个`).join("，");
}

function syncToolSort() {
  const saved = state.settings?.settings?.launcher_sort_by;
  if (["smart","recent"].includes(saved)) state.sortBy = toolOn("insights") ? saved : "name";
}

async function loadPlugins({styles = true} = {}) {
  try {
    state.plugins = (await ListPlugins()) || [];
    state.pluginError = "";
  } catch (error) {
    state.plugins = [];
    state.pluginError = readableError(error);
  }
  try {
    await Promise.all([extensions.sync(), styles ? loadStyles() : null]);
    syncToolSort();
  } catch (error) {
    state.pluginError = readableError(error);
  }
}

async function pluginAction(action, id = "") {
  if (state.pluginBusy) return;
  const en = state.lang === "en-US";
  const t = (zh,english) => en ? english : zh;
  const pkg = state.plugins?.find(item => item.info.id === id);
  const update = action === "update";
  let info = update ? pkg?.update : pkg?.info;
  let reveal = false;
  try {
    if (action === "import") {
      info = await withNativeDialog(() => PreviewPluginFile());
      if (!info?.id) return;
      id = info.id;
    }
    if (["import", "install", "details", "update"].includes(action)) {
      const details = action === "details";
      const local = action === "import";
      const version = update ? `v${pkg.info.version} → v${info.version}` : "v"+info.version;
      const description = [info.author, version, info.id].join(" · ");
      const name = pluginName(info,state.lang);
      const source = local ? t("本地文件","Local file") : pkg.catalog ? (pkg.offline ? t("本地发行包","Included package") : "GitHub") : t("本地插件","Local plugin");
      const accept = update ? t("确认更新","Update") : pkg?.issue ? t("重新安装","Reinstall") : local || pkg?.offline ? t("安装并启用","Install and enable") : t("下载并启用","Download and enable");
      const confirm = await openShortcutDialog({
        title: details ? name : en ? `${update ? "Update" : "Install"} ${name}?` : `${update ? "更新" : "安装"}「${name}」？`,
        message: [description, t("来源：","Source: ") + source, t("内容：","Features: ") + pluginFeatures(info,state.lang),
          t("权限：","Permissions: ") + pluginPermissionText(info,state.lang)].join("\n"),
        icon: pluginIcon(info.id), confirmLabel: details ? t("知道了","OK") : accept,
      });
      if (!confirm || details) return;
    }
    if (action === "uninstall" && !(await openShortcutDialog({
      title: en ? `Uninstall ${pluginName(info,state.lang)}?` : `卸载「${info.name}」？`,
      message: t("将移除插件入口并停止相关功能。已保存的数据、设置和原始快捷方式会保留。","Removes the plugin and stops its features. Saved data, preferences and original shortcuts are kept."),
      icon: "trash-2", confirmLabel: t("卸载","Uninstall"), danger: true,
    }))) return;
    state.pluginBusy = id || action;
    state.pluginError = "";
    if (state.view === "plugins") render();
    if (action === "refresh") await RefreshPluginCatalog();
    else await ManagePlugin(id,action,["install","import","update"].includes(action) ? info.sha256 : "");
    await loadPlugins({styles:id === "ggdesk.customize"});
    if (id === "ggdesk.system") await loadSystemCommands();
    if (id === "ggdesk.web") await loadWebSearches();
    if (action === "refresh" && !state.pluginError) showToast(t("插件目录已更新","Catalog updated"));
    else if (action !== "refresh") {
      state.fence = null;
      if (["install","import"].includes(action) && !state.pluginError) {
        state.pluginFilter = "installed";
        state.pluginStatus = state.pluginGroup = "all";
        state.pluginQuery = "";
        reveal = true;
      }
      const verb = en ? {install:"installed",import:"installed",update:"updated",enable:"enabled",disable:"disabled",uninstall:"uninstalled"}
        : {install:"已安装",import:"已安装",update:"已更新",enable:"已启用",disable:"已停用",uninstall:"已卸载"};
      showToast(pluginName(info,state.lang) + (en ? " " : "") + verb[action]);
    }
  } catch (error) {
    state.pluginError = readableError(error);
    if (state.view !== "plugins") showToast(state.pluginError,"error");
  } finally {
    state.pluginBusy = "";
    if (state.view === "plugins") {
      render();
      if (reveal) {
        const row = [...app.querySelectorAll(".ext-row")].find(el => el.dataset.pluginId === id);
        row?.scrollIntoView({block:"nearest"});
        row?.querySelector(".ext-open")?.focus({preventScroll:true});
      }
    }
    else if (state.view === "quick") await loadShortcuts({quiet:true});
    else if ((isPluginView() || state.view === "tool") && !currentPlugin()) await setView("plugins");
  }
}

function smartPanelList(fence, ready, entry) {
  const source = (entry.info.id === PANEL_PLUGIN ? fence?.panels?.source : fence?.panels?.sources?.[entry.info.id]) || "";
  const specs = entry.tiles || [];
  const fileTiles = specs.filter(t => ["files","folders"].includes(t.type));
  const otherTiles = specs.filter(t => !fileTiles.includes(t));
  const disabled = !ready || state.fenceBusy;
  const row = ({ id, title, type }) => {
    const kind = entry.info.id === PANEL_PLUGIN ? id : entry.info.id + ":" + id;
    const icon = SMART_PANELS[kind]?.[1] || ({metrics:"activity",notes:"notebook-pen",tasks:"list-checks",clock:"clock",calendar:"calendar-days",countdown:"calendar-days",recent:"history",pinned:"pin",folders:"folder"})[type] || "file-text";
    const visible = Boolean(fence?.panels?.tiles?.[kind]?.visible);
    const missing = visible && !fence?.widgets?.some(item => item.kind === kind);
    const issue = fence?.panelErrors?.[kind] || "";
    const count = Number(fence?.panelCounts?.[kind] || 0);
    return `<div class="smart-tile-row ${visible ? "is-visible" : ""}" data-smart-kind="${kind}">
      <label class="checkline rule-toggle">
        <input type="checkbox" data-panel-visible="${kind}" aria-label="${esc(title)}：显示在桌面" ${visible ? "checked" : ""} ${disabled ? "disabled" : ""}>
        <i data-lucide="${icon}"></i>
        <span title="${esc(title)}">${esc(title)}</span>
        ${visible && !missing && !["metrics","countdown","clock","calendar"].includes(type) ? `<small class="${issue ? "tile-warning" : ""}" title="${esc(issue || count + " 项")}">${esc(issue || String(count))}</small>` : ""}
      </label>
      ${missing && !showingFencePlan(fence) ? `<button class="place-tile" data-place-tile="${kind}" aria-pressed="false" title="桌面空间不足，选择预览中的位置">手动放置</button>` : ""}
      ${tilePositionButtons(fence,kind,title,disabled || !visible)}
    </div>`;
  };
  return `<section class="smart-tile-list" aria-label="智能格子">
    <h2>${entry.info.id === PANEL_PLUGIN ? "智能格子" : "桌面图块"}</h2>
    ${otherTiles.map(row).join("")}
    ${fileTiles.length ? `
    <div class="smart-source">
      <i data-lucide="folder-open"></i>
      <span title="${esc(source || "个人和公共桌面")}">${esc(source || "桌面文件")}</span>
      <button id="panelPickSource" title="选择识别目录" aria-label="选择识别目录" ${disabled ? "disabled" : ""}><i data-lucide="folder-input"></i></button>
      ${source ? `<button id="panelClearSource" title="恢复桌面目录" aria-label="恢复桌面目录"><i data-lucide="rotate-ccw"></i></button>` : ""}
    </div>
    ${fileTiles.map(row).join("")}` : ""}
  </section>`;
}

function desktopView() {
  const entry = currentPlugin();
  if (!entry) return pluginStorePage(state, esc);
  const providers = (entry.searches || []).map(item => `<div class="provider-row" translate="no">
    <i data-lucide="globe"></i><strong>${esc(item.title)}</strong><code>${esc(item.keyword)}</code>
    <span>${esc(new URL(item.url).hostname)}</span></div>`).join("");
  const searches = providers ? `<section class="provider-list">${providers}</section>` : "";
  if (searches && !entry.tiles?.length) {
    return `<header class="ext-header">
      <button class="plugin-icon" data-settings-view="plugins" title="返回插件" aria-label="返回插件"><i data-lucide="arrow-left"></i></button>
      <h1 translate="no">${esc(entry.info.name)}</h1><div class="ext-header-tools"></div>${pluginPin(state,entry.info,esc)}</header>${searches}`;
  }
  const fence = state.fence;
  const widgetPage = state.view === WIDGET_VIEW;
  const busy = state.fenceBusy;
  const ready = Boolean(fence?.supported && !fence.error);
  const laidOut = ready && fence.hasLayout;
  const action = fencePrimaryAction(fence, Boolean(busy));
  const canPlan = !laidOut && fence?.plan?.length > 0;
  const current = fence?.widgets || [];
  return `
    <header class="desktop-heading">
      <button class="plugin-icon" data-settings-view="plugins" title="返回插件" aria-label="返回插件"><i data-lucide="arrow-left"></i></button>
      <h1 translate="no">${esc(pluginName(entry.info,state.lang))}</h1>
      <div class="desktop-tools">
        ${pluginPin(state,entry.info,esc)}
        <button id="fenceRefresh" title="刷新桌面" aria-label="刷新桌面" ${busy ? "disabled" : ""}><i data-lucide="refresh-cw"></i></button>
        <button id="fencePeek" title="查看桌面" aria-label="查看桌面"><i data-lucide="monitor-down"></i></button>
      </div>
    </header>
    ${searches}
    ${ready ? materialBar(fence,entry,esc) : ""}
    ${widgetPage ? widgetsPanel(fence, ready, current) : ""}
    <div class="desktop-workspace ${widgetPage ? "widget-stage" : ""}">
      ${widgetPage ? "" : smartPanelList(fence, ready, entry)}
      <section class="desktop-stage" aria-label="桌面布局">
        <div class="desktop-stage-head"><h2>桌面布局</h2><span>已显示 ${current.length} 项</span></div>
        <div class="desktop-map-panel">${desktopMapMarkup(fence)}</div>
      </section>
    </div>
    ${state.view === DESKTOP_VIEW ? `<details class="desktop-advanced" id="fenceAdvanced" ${state.fenceAdvanced ? "open" : ""}>
      <summary><i data-lucide="grid-3x3"></i>高级：整理 Windows 桌面图标<i data-lucide="chevron-down"></i></summary>
      ${busy ? `<div class="scan-progress" id="fenceProgress"><span class="scan-progress-text" id="fenceProgressText">${esc(fenceProgressLabel(busy))}</span></div>` : ""}
      <div class="desktop-tools">
        ${canPlan ? `<div class="desktop-mode" role="group" aria-label="布局预览">
          <button data-fence-preview="current" aria-pressed="${!state.fencePreview}">当前</button>
          <button data-fence-preview="plan" aria-pressed="${state.fencePreview}">整理后</button>
        </div>` : ""}
        ${laidOut ? `<button id="fenceRestore" ${fence.hasBackup && !busy ? "" : "disabled"} title="${esc(fenceRestoreHint(fence, laidOut, busy))}" aria-label="恢复整理前的位置"><i data-lucide="rotate-ccw"></i><span>恢复原位</span></button>` : ""}
        <button class="primary" id="${action.id}" ${action.enabled ? "" : "disabled"} title="${esc(action.hint || "")}"><i data-lucide="${action.icon}"></i><span>${action.label}</span></button>
      </div>
      <section class="desktop-config" aria-label="图标整理设置">
        <div class="desktop-config-head">
          <label class="checkline rule-toggle" title="在桌面上显示格子">
            <span>显示图标分组背景</span>
            <input id="settingFenceEnabled" type="checkbox" ${fence?.enabled ? "checked" : ""} ${busy || !ready ? "disabled" : ""}>
          </label>
          <label class="desktop-columns" title="下次整理时生效，空间不足时自动调整">
            首选列数
            <select id="settingFenceColumns" ${busy || !ready ? "disabled" : ""}>
              ${Array.from({ length: 9 }, (_, index) => index + 2).map((option) => `<option value="${option}" ${option === (Number(fence?.columns) || 5) ? "selected" : ""}>${option} 列</option>`).join("")}
            </select>
          </label>
        </div>
        ${fenceGroupsMarkup(fence, laidOut)}
        ${ready && fence.autoArrange ? `<p class="desktop-note">自动排列由 Windows 管理，暂时无法整理图标。</p>` : ""}
        ${ready && !fence.iconCount ? `<p class="desktop-note">桌面上没有图标</p>` : ""}
      </section>
    </details>` : ""}
  `;
}

// fencePrimaryAction 是这一页最主要的那颗按钮：没整理过是「整理桌面图标」，整理过、有图标掉在外面是「归位」，其余时候是次要的「重新排列」。
function fencePrimaryAction(fence, busy) {
  const disabled = { id: "fenceOrganize", label: "整理桌面图标", kind: "primary", icon: "grid-3x3", enabled: false };
  if (!fence?.supported || fence.error) return { ...disabled, hint: fence?.error || "这个系统上没有桌面格子" };
  if (fence.autoArrange) return { ...disabled, hint: "桌面开着「自动排列图标」：在桌面空白处右键 → 查看，取消勾选它，再来整理" };
  if (!fence.iconCount) return { ...disabled, hint: "桌面上没有图标" };
  if (!fence.hasLayout) return { id: "fenceOrganize", label: "整理桌面图标", kind: "primary", icon: "grid-3x3", enabled: !busy };
  if (Number(fence.stray) > 0) return { id: "fenceTidy", label: `归位 ${Number(fence.stray)} 个新图标`, kind: "primary", icon: "grid-3x3", enabled: !busy };
  return { id: "fenceTidy", label: "重新排列", kind: "primary", icon: "arrow-down-up", enabled: !busy };
}

function fenceRestoreHint(fence, laidOut, busy) {
  if (busy) return "正在挪图标，等它做完";
  if (!laidOut) return "还没整理过，没有要恢复的位置";
  if (!fence.hasBackup) return "整理前的那份备份不见了，恢复不了";
  return "把图标放回最初整理之前的位置，格子随之撤掉";
}

function showingFencePlan(fence) {
  return state.view === DESKTOP_VIEW && state.fencePreview && !fence?.hasLayout && fence?.plan?.length > 0;
}

function desktopPreviewWidgets(fence) {
  return (showingFencePlan(fence) ? fence.planWidgets : fence?.widgets) || [];
}

// 两种视图各自使用一整套坐标。预览模式不向桌面发送移动指令。
function desktopMapMarkup(fence) {
  if (!fence?.supported || fence.error) {
    return `<div class="desktop-map-error"><i data-lucide="monitor"></i>${esc(!fence ? "正在读取桌面…" : fence.error || "当前系统不支持桌面格子")}</div>`;
  }
  const grid = fence.grid || {};
  const width = Number(grid.width) || 1920;
  const height = Number(grid.height) || 1080;
  const pct = (value, base) => Math.round((Number(value) / base) * 10000) / 100;
  const plan = showingFencePlan(fence);
  const boxes = plan ? fence.plan : fence.enabled ? fence.boxes || [] : [];
  const icons = plan ? fence.planIcons : fence.icons;
  const widgets = desktopPreviewWidgets(fence);
  const outside = new Set(fenceStrayIndices(fence));
  return `
    <div class="desktop-map${state.systemTheme === "dark" ? " is-dark" : ""}" style="--map-ratio:${width} / ${height};--cw:${pct(Number(grid.spacingX) || 76, width)}%;--ch:${pct(Number(grid.spacingY) || 84, height)}%">
      <div class="desktop-map-screen ${plan ? "is-plan" : ""}">
        ${widgetsMapMarkup(widgets, { width, height })}
        ${boxes.map((box) => `
          <div class="desktop-map-box kind-${FENCE_KINDS[box.kind] ? box.kind : "system"}" style="--x:${pct(box.x, width)}%;--y:${pct(box.y, height)}%;--w:${pct(box.w, width)}%;--h:${pct(box.h, height)}%;--bar:${pct((grid.spacingX || 76) * 26 / 76, box.h)}%" title="${esc(`${box.title} · ${Number(box.count) || 0} 个图标`)}"></div>
        `).join("")}
        ${(icons || []).map((icon) => `
          <i class="desktop-map-icon kind-${FENCE_KINDS[icon.kind] ? icon.kind : "system"}${outside.has(icon.index) ? " is-stray" : ""}" style="--x:${pct(icon.x, width)}%;--y:${pct(icon.y, height)}%" title="${esc(icon.name)}"></i>`).join("")}
      </div>
    </div>`;
}

// fenceIconGroups 把桌面上的图标分到各自的格子里（按格子框的位置算）。没整理过时按类型分。
function fenceIconGroups(fence) {
  const icons = fence?.icons || [];
  if (!fence?.hasLayout) {
    return FENCE_KIND_ORDER.map((kind) => ({ kind, title: FENCE_KINDS[kind], icons: icons.filter((icon) => icon.kind === kind) })).filter((group) => group.icons.length);
  }
  const inside = (icon, box) => icon.x >= box.x && icon.x < box.x + box.w && icon.y >= box.y && icon.y < box.y + box.h;
  return (fence.boxes || []).map((box, order) => ({
    kind: box.kind,
    title: box.title,
    order,
    icons: icons.filter((icon) => inside(icon, box)),
  }));
}

// fenceStrayIndices 是掉在自己格子外面的图标：整理过之后才存到桌面上的，或者被手动拖出去、放错了格子的。
function fenceStrayIndices(fence) {
  if (!fence?.hasLayout) return [];
  const strays = [];
  for (const icon of fence.icons || []) {
    const home = (fence.boxes || []).some((box) => box.kind === icon.kind
      && icon.x >= box.x && icon.x < box.x + box.w && icon.y >= box.y && icon.y < box.y + box.h);
    if (!home) strays.push(icon.index);
  }
  return strays;
}

// 格子内容：每个格子一条，点开看里面有哪些图标；掉在外面的那一条默认展开。
function fenceGroupsMarkup(fence, laidOut) {
  if (!fence?.supported || fence.error || !fence.iconCount) return "";
  const outside = new Set(laidOut ? fenceStrayIndices(fence) : []);
  const groups = fenceIconGroups(fence).map((group) => ({ ...group, icons: group.icons.filter((icon) => !outside.has(icon.index)) }));
  const loose = (fence.icons || []).filter((icon) => outside.has(icon.index));
  // 掉在外面的那一条默认展开，其余默认收起；用户点开 / 收起过的照用户的意思来。
  const symbols = { shortcut: "layout-grid", folder: "folder", file: "file-text", system: "monitor", stray: "alert-triangle" };
  const row = (kind, title, icons, columns) => `
    <details class="fence-group kind-${kind}" data-fence-group="${esc(kind)}" ${(state.fenceGroupState[kind] ?? kind === "stray") ? "open" : ""}>
      <summary>
        <i data-lucide="${symbols[kind]}"></i>
        <strong>${esc(title)}</strong>
        <span class="fence-group-sample">${esc(icons.slice(0, 3).map((item) => item.name).join("、"))}</span>
        <span class="fence-group-count">${columns > fence.columns ? `<small>${laidOut ? "" : "预计 "}${columns} 列</small>` : ""}${icons.length}</span>
        <i class="output-summary-chevron" data-lucide="chevron-down"></i>
      </summary>
      <div class="fence-group-icons">${icons.length ? icons.map((icon) => `<span class="fence-icon" title="${esc(icon.name)}">${esc(icon.name)}</span>`).join("") : `<span>暂无图标</span>`}</div>
    </details>`;
  return `
    <div class="fence-groups">
      ${loose.length ? row("stray", "待归位", loose) : ""}
      ${groups.map((group) => {
        const box = laidOut ? fence.boxes[group.order] : fence.plan?.find(box => box.kind === group.kind);
        return row(group.kind, group.title, group.icons, Number(box?.cols));
      }).join("")}
    </div>`;
}

function updateDesktopMap() {
  const map = document.querySelector(".desktop-map-panel");
  if (!map) return;
  map.innerHTML = desktopMapMarkup(state.fence);
  drawActionIcons();
}

async function updateDesktopPosition() {
  if ((!isPluginView() && !hasToolTiles()) || state.fenceBusy) return;
  await loadFenceState();
  if (hasToolTiles()) return drawToolTiles();
  if (!isPluginView()) return;
  updateDesktopMap();
  document.querySelectorAll("[data-position-action='reset']").forEach(button => {
    button.disabled = !state.fence?.panels?.tiles?.[button.dataset.tile]?.placed;
  });
}

async function chooseTileColor(key, initial) {
  const entry = currentPlugin();
  if (!entry || state.fenceBusy || state.fence?.widgetsBusy) return;
  const en = state.lang === "en-US";
  const value = isTileColor(initial) ? initial : "#b8ddf5";
  const title = en ? "Tile color" : "图块颜色";
  const pending = openShortcutDialog({
    title, icon:"palette", confirmLabel:en ? "Apply" : "应用",
    message: key.startsWith("plugin:") ? (en ? "Apply to all tiles in this plugin" : "将应用到此插件的所有图块") : "",
    fields:[{key:"tint",label:en ? "Color" : "颜色",value,required:true,maxlength:7}],
  });
  const field = document.querySelector('[data-dialog-field="tint"]');
  if (!field) return;
  const row = field.closest(".dialog-field-row");
  const picker = document.createElement("input");
  picker.type = "color";
  picker.value = value;
  picker.setAttribute("aria-label",title);
  picker.title = title;
  const sample = document.createElement("span");
  sample.className = "tile-color-sample";
  sample.textContent = "Aa";
  sample.setAttribute("aria-hidden","true");
  field.pattern = "#?[a-fA-F0-9]{6}";
  field.placeholder = "#B8DDF5";
  row.prepend(picker);
  row.append(sample);
  const preview = () => {
    const color = "#" + field.value.replace(/^#/,"");
    sample.style.cssText = tileColorVars(color);
    if (isTileColor(color)) picker.value = color;
  };
  picker.oninput = () => { field.value = picker.value; preview(); };
  field.oninput = preview;
  preview();
  field.select();
  const result = await pending;
  if (!result || entry !== currentPlugin()) return;
  const style = "#" + result.tint.replace(/^#/,"");
  if (isTileColor(style)) await updateDesktopTile(() => SetDesktopTileStyle(key,style.toLowerCase()));
}

async function updateDesktopTile(action) {
  if (state.fenceBusy || state.fence?.widgetsBusy) return;
  const controls = document.querySelectorAll(".smart-tile-list button, .smart-tile-list input, .position-actions button, [data-tile-style], [data-tile-scale], .material-options button[data-material], [data-widget-toggle]");
  controls.forEach(control => { control.disabled = true; });
  try {
    await action();
  } catch (error) {
    showToast(readableError(error), "error");
  } finally {
    await loadFenceState();
    paintFence();
  }
}

async function loadFenceState() {
  try {
    state.fence = await GetDesktopFenceState();
  } catch (error) {
    state.fence = { supported: false, enabled: false, columns: 5, iconCount: 0, kinds: {}, boxes: [], icons: [], error: readableError(error) };
  }
}

function fenceProgressLabel(busy) {
  const what = busy.stage === "restore" ? "正在把图标放回原位" : "正在整理桌面图标";
  return busy.total ? `${what}：${Math.min(busy.done, busy.total)} / ${busy.total}` : `${what}…`;
}

// 进度事件来得勤（一步一个），只改那一行字，不重画整页。
function handleFenceProgress(progress) {
  if (!progress || typeof progress !== "object") return;
  state.fenceBusy = { stage: progress.stage, done: Number(progress.done) || 0, total: Number(progress.total) || 0 };
  if (!document.querySelector("#fenceProgressText")) return;
  updateFenceProgress();
}

function updateFenceProgress() {
  const label = document.querySelector("#fenceProgressText");
  if (!label || !state.fenceBusy) return;
  label.textContent = fenceProgressLabel(state.fenceBusy);
  document.querySelector("#fenceProgress")?.classList.toggle("is-done", Boolean(state.fenceBusy.total && state.fenceBusy.done >= state.fenceBusy.total));
}

// 第一次整理：同类的图标归进一个格子，从左上角起排。真的会挪桌面上的图标，先把会怎么挪说清楚。
async function organizeDesktopIconsAction() {
  const fence = state.fence;
  if (!fence || state.fenceBusy) return;
  const confirmed = await openShortcutDialog({
    title: "整理桌面图标？",
    message: `会把桌面上的 ${Number(fence.iconCount)} 个图标按类型归进格子：${fenceKindsText(fence)}。整理前的位置会先记下来，随时可以恢复。`,
    confirmLabel: "开始整理",
    icon: "grid-3x3",
  });
  if (!confirmed) return;
  await runFenceAction("organize", async () => {
    const report = await OrganizeDesktopIcons();
    return `已把 ${report.moved} 个图标归进 ${report.boxes} 个格子`;
  });
}

// 归位：整理之后又有图标掉在格子外（新存的文件、被拖出去的），把它们放回各自的格子，其余图标不动。
// 没有掉在外面的时它就是「重新排列」：换了列数之后再排一遍。两种都不动「整理前」那份备份。
async function tidyDesktopIconsAction() {
  const fence = state.fence;
  if (!fence || state.fenceBusy) return;
  const stray = Number(fence.stray) || 0;
  const confirmed = await openShortcutDialog({
    title: stray ? `归位 ${stray} 个图标？` : "重新排列？",
    message: stray
      ? `有 ${stray} 个图标不在它该在的格子里。会把它们归进各自的格子，已经在格子里的图标不动。`
      : "会按现在的列数把格子里的图标再排一遍。整理前的位置仍然留着，随时可以恢复。",
    confirmLabel: stray ? "归位" : "重新排列",
    icon: "grid-3x3",
  });
  if (!confirmed) return;
  await runFenceAction("organize", async () => {
    const report = await OrganizeDesktopIcons();
    return stray ? `已归位，挪动了 ${report.moved} 个图标` : "已经重新排好";
  });
}

async function restoreDesktopIconsAction() {
  if (!state.fence || state.fenceBusy) return;
  await runFenceAction("restore", async () => {
    const count = await RestoreDesktopIconLayout();
    return count ? `已把 ${count} 个图标放回整理前的位置` : "图标已经在整理前的位置上了";
  });
}

// runFenceAction 是三个动作共用的外壳：画进度，做完重读一遍桌面，提示里带一个「看看桌面」。
async function runFenceAction(stage, task) {
  state.fenceBusy = { stage, done: 0, total: 0 };
  paintFence();
  try {
    const message = await task();
    showToast(message, "success", { label: "看看桌面", run: () => peekDesktopAction() });
  } catch (error) {
    showToast(readableError(error), "error");
  } finally {
    state.fenceBusy = null;
    await loadFenceState();
    paintFence();
  }
}

function paintFence() {
  if (hasToolTiles()) return drawToolTiles();
  if (isPluginView()) render();
}

// 「查看桌面」：收起 GGDesk，把别的窗口都最小化。整理完总得看一眼效果。
async function peekDesktopAction() {
  try {
    await PeekDesktop();
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

// ---------- 搜索框里的 GGDesk 自己的动作 ----------
// 打「整理桌面」「桌面格子」直接出动作，和算式、网址那些直达结果一样，不用记着去哪儿点。
const QUICK_APP = { organize: -11, desktop: -12, restore: -13, widgets: -14, plugins: -15 };
const APP_ACTIONS = [
  { action: "organize", label: "整理桌面图标", detail: "把桌面上的图标按类型归进格子", icon: "grid-3x3",
    aliases: ["整理桌面", "桌面整理", "桌面图标", "归位桌面", "zhenglizhuomian", "zlzm", "organizedesktop", "tidydesktop"] },
  { action: "widgets", label: "桌面小组件", detail: "时钟、万年历、天气与蓝牙电量", icon: "layout-dashboard", aliases: ["小组件","桌面小组件","蓝牙","电量","bluetooth","widgets"] },
  { action: "plugins", label: "插件", detail: "浏览与管理插件", icon: "puzzle", aliases: ["插件","扩展","plugin"] },
  { action: "desktop", label: "桌面格子", detail: "管理智能格子和文件来源", icon: "grid-3x3",
    aliases: ["桌面格子", "桌面盒", "zhuomiangezi", "fence", "fences", "desktopfence"] },
  { action: "restore", label: "恢复桌面图标位置", detail: "把图标放回整理之前的位置", icon: "rotate-ccw",
    aliases: ["恢复桌面", "桌面恢复", "huifuzhuomian"] },
];

function appActionsFor(query) {
  const needle = String(query || "").trim().toLowerCase().replace(/\s+/g, "");
  if (!needle) return [];
  const fence = state.fence;
  return APP_ACTIONS.filter((action) => {
    if (action.action === "widgets" && !toolOn("widgets")) return false;
    if (["organize","desktop","restore"].includes(action.action) && !toolOn("panels")) return false;
    // 没什么可恢复的时候不出「恢复」。
    if (action.action === "restore" && !(fence?.hasLayout && fence.hasBackup)) return false;
    return action.aliases.some((alias) => alias.startsWith(needle) || needle.startsWith(alias));
  }).map((action) => ({
    id: QUICK_APP[action.action],
    name: action.label,
    detail: action.detail,
    tooltip: action.detail,
    symbol: action.icon,
    quick: { kind: "app", action: action.action },
  }));
}

async function runAppAction(action) {
  if (action === "plugins" || action === "widgets") return setView(action);
  state.fenceAdvanced = action !== "desktop";
  await setView(DESKTOP_VIEW);
  if (state.fenceAdvanced) document.querySelector("#fenceAdvanced")?.scrollIntoView({block: "start"});
}

// 鼠标边角：四个角和能选的动作，和后端的 hotCorners / cornerActions 一致。
const HOT_CORNERS = [["tl", "左上角"], ["tr", "右上角"], ["bl", "左下角"], ["br", "右下角"]];
const CORNER_ACTIONS = [["none", "不做任何事"], ["summon", "唤出 GGDesk"], ["toggle", "显示 / 隐藏 GGDesk"], ["settings", "打开设置"], ["desktop", "显示 / 还原桌面"], ["lock", "锁定电脑"]];
const CORNER_DELAYS = [100, 200, 300, 500, 800, 1200];

function cornerActionName(action) {
  return CORNER_ACTIONS.find(([id]) => id === action)?.[1] || action;
}

// 「鼠标边角」页。改哪一项都马上存、马上生效。
function cornerPanel() {
  const corner = state.corner || { enabled: false, delayMs: 300, actions: {} };
  const armed = HOT_CORNERS.filter(([id]) => corner.actions[id] && corner.actions[id] !== "none").length;
  // 存下来的停留时长不在候选项里时（老配置、手改的配置文件）也把它列进去，别让下拉显示成一个错的值。
  const delays = [...new Set([corner.delayMs, ...CORNER_DELAYS].filter((ms) => Number.isFinite(ms) && ms >= 0))].sort((a, b) => a - b);
  return `
    <section class="panel data-panel">
      <div class="corner-options">
        <label class="checkline rule-toggle setting-toggle">
          <input id="settingCornerEnabled" type="checkbox" ${corner.enabled ? "checked" : ""}> <span>启用边角触发</span>
        </label>
        <label title="鼠标在角里连续停够这么久才算触发；路过、甩过去都不算">
          停留时间
          <select id="settingCornerDelay">
            ${delays.map((ms) => `<option value="${ms}" ${ms === corner.delayMs ? "selected" : ""}>${ms} 毫秒</option>`).join("")}
          </select>
        </label>
      </div>
      <div class="corner-screen">
        <span class="corner-screen-hint"><i data-lucide="mouse-pointer-2"></i><span>${corner.enabled ? `已启用 ${armed} 个边角` : "边角触发已关闭"}</span></span>
      <div class="corner-grid">
        ${HOT_CORNERS.map(([id, title]) => `
          <label title="鼠标停到屏幕${title}上时做什么">
            ${title}
            <select id="settingCorner_${id}" data-corner="${id}">
              ${CORNER_ACTIONS.map(([action, name]) => `<option value="${action}" ${corner.actions[id] === action ? "selected" : ""}>${name}</option>`).join("")}
            </select>
          </label>
        `).join("")}
      </div>
      </div>
      <dl>
        <dt>触发条件</dt><dd>停留达到设定时间后触发一次，移开后可再次触发。拖动时暂停。</dd>
        <dt>多显示器</dt><dd>仅整个桌面最外侧的四个角生效。</dd>
      </dl>
    </section>
  `;
}

async function loadCornerSettings() {
  try {
    state.corner = await GetHotCornerSettings();
  } catch (error) {
    state.corner = { enabled: false, delayMs: 300, actions: {}, error: readableError(error) };
  }
}

// 表单上任何一项改了都整个存一次：开关、停留时长、四个角的动作是一起生效的。target 是刚改的那一项，用来拼提示。
async function saveCornerSettingsFromForm(target) {
  const actions = {};
  document.querySelectorAll("[data-corner]").forEach((select) => {
    actions[select.dataset.corner] = select.value;
  });
  const settings = {
    enabled: document.querySelector("#settingCornerEnabled")?.checked ?? Boolean(state.corner?.enabled),
    delayMs: Number(document.querySelector("#settingCornerDelay")?.value ?? state.corner?.delayMs ?? 300),
    actions,
  };
  let message = "鼠标边角设置已保存";
  if (target.id === "settingCornerEnabled") {
    message = settings.enabled
      ? (HOT_CORNERS.some(([id]) => actions[id] && actions[id] !== "none") ? "鼠标边角触发已开启" : "已开启：再给一个角挑个动作它才会生效")
      : "鼠标边角触发已关闭";
  } else if (target.id === "settingCornerDelay") {
    message = `在角上停留 ${settings.delayMs} 毫秒才算触发`;
  } else if (target.dataset.corner !== undefined) {
    const title = HOT_CORNERS.find(([id]) => id === target.dataset.corner)?.[1] || "";
    message = actions[target.dataset.corner] === "none" ? `${title}：不做任何事` : `${title}：${cornerActionName(actions[target.dataset.corner])}`;
  }
  try {
    await SaveHotCornerSettings(settings);
    state.corner = await GetHotCornerSettings();
    showToast(message);
    const status = document.querySelector(".corner-screen-hint span");
    if (status) {
      const count = Object.values(actions).filter(value => value && value !== "none").length;
      status.textContent = settings.enabled ? `已启用 ${count} 个边角` : "边角触发已关闭";
    }
  } catch (error) {
    showToast(readableError(error), "error");
    await loadCornerSettings();
    render();
  }
}

// 「关于」：是什么、哪一版、有没有更新。数据文件的位置在「数据管理」页，这里不再重复一遍。
const PROJECT_URL = "https://github.com/LceAn/GGDesk";

function aboutView() {
  const total = state.overview?.total ?? 0;
  const categoryCount = Math.max(0, (state.overview?.categories?.length ?? 1) - 1);
  return `
    ${header("关于")}
    <section class="panel about-panel">
      <div class="about-hero">
        ${brandLogo("full", "about-logo")}
        <div class="about-hero-copy">
          <div class="about-name">GGDesk Go</div>
          <div class="about-tag">以快捷启动为中心的 Windows 工具</div>
        </div>
        <span class="about-version">v${esc(state.overview?.version || "1.0.0")}</span>
      </div>
      <div class="about-grid">
        <div class="about-item"><div class="about-key">项目主页</div><div class="about-val about-links"><a href="${PROJECT_URL}" data-open-url="${PROJECT_URL}">github.com/LceAn/GGDesk<i data-lucide="external-link"></i></a></div></div>
        <div class="about-item"><div class="about-key">运行时</div><div class="about-val">Go + Wails v2 · WebView2</div></div>
        <div class="about-item"><div class="about-key">数据规模</div><div class="about-val">${Number(total)} 个快捷方式 · ${categoryCount} 个分类</div></div>
      </div>
      <div class="button-row about-actions">
        <button class="ghost" id="openLogsDir"><i data-lucide="folder-open"></i><span>打开日志目录</span></button>
        <button class="ghost" id="openConfigDir"><i data-lucide="folder-input"></i><span>打开配置目录</span></button>
        <button class="ghost about-quit" id="quitApp" title="退出 GGDesk：热键和托盘图标都会消失，下次开机自启或手动打开才回来"><i data-lucide="power"></i><span>退出程序</span></button>
      </div>
    </section>
    ${updatePanel()}
  `;
}

// ---------- 更新（v1.7.0） ----------

function updateBusy() {
  return ["checking", "downloading", "installing"].includes(state.update.status);
}

function updateVersion() {
  return state.update.current || state.update.info?.current || state.overview?.version || "";
}

function updateResultText() {
  const update = state.update;
  const info = update.info;
  switch (update.status) {
    case "idle": return "还没有检查过。";
    case "checking": return "正在检查…";
    case "current": return `已经是最新版本（v${info?.latest || updateVersion()}）。`;
    case "available": return `有新版本 v${info?.latest || ""}${info?.assetSize ? ` · 约 ${formatSize(info.assetSize)}` : ""}。`;
    case "staged": return `新版本${info?.latest ? ` v${info.latest}` : ""}已经下载好、校验通过，可以安装。`;
    case "downloading": return update.message || "正在下载…";
    case "installing": return "正在换上新版本，马上重新启动…";
    case "installed": return `刚从 v${update.installedFrom || "?"} 更新到 v${updateVersion()}。`;
    case "error": return update.message || "检查更新失败。";
    default: return "";
  }
}

function updateInstallLabel() {
  if (state.update.status === "downloading") return "正在下载…";
  if (state.update.status === "installing") return "正在安装…";
  if (state.update.staged) return "安装更新并重启";
  return "下载并安装更新";
}

// 「关于」页的更新一块：现在的版本、检查结果、下载并安装。
function updatePanel() {
  const update = state.update;
  const info = update.info;
  const busy = updateBusy();
  const canInstall = Boolean(info?.hasUpdate) && !busy;
  const progress = update.progress;
  return `
    <section class="panel data-panel">
      <div class="panel-heading"><span class="panel-icon"><i data-lucide="cloud-download"></i></span><div><h2>更新</h2><p>从 GitHub Releases 检查新版本；下载后先校验再安装，装好会自动重启。</p></div>
        <button class="ghost compact" id="updatePage" title="在浏览器里打开发布页面" ${info?.pageUrl && !busy ? "" : "disabled"}><i data-lucide="external-link"></i><span>发布页面</span></button>
      </div>
      <dl>
        <dt>当前版本</dt><dd class="data-strong">v${esc(updateVersion())}</dd>
        <dt>检查结果</dt><dd id="updateResult" class="${update.status === "error" ? "update-error" : ""}">${esc(updateResultText())}</dd>
      </dl>
      ${info?.hasUpdate && info.notes && update.status !== "installing" ? `<details class="update-notes"><summary>v${esc(info.latest)} 更新了什么</summary><pre>${esc(info.notes)}</pre></details>` : ""}
      ${update.status === "downloading" ? `<div class="scan-progress${progress?.total && progress.received >= progress.total ? " is-done" : ""}" id="updateProgress"><span class="scan-progress-text" id="updateProgressText">${esc(update.message || "正在下载…")}</span></div>` : ""}
      <div class="button-row">
        <button class="ghost" id="updateCheck" ${busy ? "disabled" : ""}><i data-lucide="refresh-cw"></i><span>${update.status === "checking" ? "正在检查…" : "检查更新"}</span></button>
        <button class="primary" id="updateInstall" ${canInstall ? "" : "disabled"}><i data-lucide="cloud-download"></i><span>${updateInstallLabel()}</span></button>
        ${toolOn("updates") ? `<label class="checkline rule-toggle setting-toggle update-toggle" title="启动一会儿后在后台看一眼有没有新版本；有也只提示，不会自己下载、自己装">
          <input id="settingUpdateCheck" type="checkbox" ${update.autoCheck ? "checked" : ""}> <span>启动后自动检查更新</span>
        </label>` : ""}
      </div>
      <p class="field-hint">只从 GitHub 上的 LceAn/GGDesk 下载，装之前核对 SHA-256 校验值。旧程序会留成 GGDeskGo.exe.old，新版本正常启动后自动清掉；要是新版本一启动就退出，把它改回 GGDeskGo.exe 就能回到更新之前。</p>
    </section>
  `;
}

async function loadUpdateState() {
  try {
    const current = await GetUpdateState();
    state.update = { ...state.update, current: current.current, staged: current.staged, autoCheck: current.autoCheck };
    if (current.staged && current.autoCheck && toolOn("updates") && !state.update.info) {
      await checkForUpdateAction(true);
    }
  } catch (error) {
    state.update = { ...state.update, message: readableError(error) };
  }
}

// 检查更新。quiet 为真时不弹提示（进页面时的自动检查）。
async function checkForUpdateAction(quiet = false) {
  if (updateBusy()) return;
  state.update = { ...state.update, status: "checking", message: "" };
  if (!quiet) render();
  let message = "";
  let failed = false;
  try {
    const info = await CheckForUpdate();
    state.update = { ...state.update, status: info.hasUpdate ? "available" : "current", info, current: info.current || state.update.current, message: "" };
    message = info.hasUpdate ? `发现新版本 v${info.latest}` : "已经是最新版本";
  } catch (error) {
    failed = true;
    message = readableError(error);
    state.update = { ...state.update, status: "error", message };
  }
  if (!quiet) showToast(message, failed ? "error" : "success");
  if (state.view === "about") render();
}

function handleUpdateProgress(progress) {
  if (progress.stage === "install") {
    state.update = { ...state.update, status: "installing", message: progress.message || "正在换上新版本，马上重新启动…" };
    const result = document.querySelector("#updateResult");
    if (result) result.textContent = updateResultText();
    return;
  }
  let message = progress.message || "正在下载…";
  if (progress.stage === "download" && progress.total) {
    message = `正在下载：${formatSize(progress.received)} / ${formatSize(progress.total)}`;
  }
  state.update = { ...state.update, status: "downloading", progress, message };
  const label = document.querySelector("#updateProgressText");
  if (label) label.textContent = message;
  document.querySelector("#updateProgress")?.classList.toggle("is-done", Boolean(progress.total && progress.received >= progress.total));
}

// 下载并安装：真的会换掉程序、重新启动，先让用户确认。
async function downloadAndInstallUpdateAction() {
  const info = state.update.info;
  if (!info?.hasUpdate || updateBusy()) return;
  const confirmed = await openShortcutDialog({
    title: `更新到 v${info.latest}？`,
    message: `会从 GitHub 下载新版本${info.assetSize ? `（约 ${formatSize(info.assetSize)}）` : ""}，校验通过后换掉现在的程序，然后自动重启 GGDesk。`,
    confirmLabel: "下载并安装",
    icon: "cloud-download",
  });
  if (!confirmed) return;
  state.update = { ...state.update, status: "downloading", progress: null, message: "准备下载…" };
  render();
  try {
    await DownloadUpdate();
    state.update.staged = true;
    // 装的时候程序会自己退出，这一步正常情况下不会返回。
    await InstallUpdate();
    state.update = { ...state.update, status: "staged", message: "" };
  } catch (error) {
    state.update = { ...state.update, status: "error", message: readableError(error) };
    showToast(readableError(error), "error");
  }
  render();
}

async function openUpdatePageAction() {
  const url = state.update.info?.pageUrl;
  if (!url) return;
  try {
    await OpenUpdatePage(url);
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

function errorView(message) {
  const damaged = /database disk image is malformed|file is not a database|SQLITE_(?:CORRUPT|NOTADB)/i.test(message);
  return `
    ${damaged
      ? header("快捷方式数据库损坏", "请保留原数据库，先检查本地备份。修复后重新启动 GGDesk。")
      : header("数据加载失败", "请重试，或查看日志了解具体原因。")}
    <section class="panel">
      <h2>错误信息</h2>
      <pre class="error-box">${esc(message)}</pre>
      <div class="button-row">
        ${damaged ? '<button class="primary" id="openBackupsDir"><i data-lucide="folder-open"></i><span>打开备份目录</span></button>' : ""}
        <button class="${damaged ? "ghost" : "primary"}" id="refreshData"><i data-lucide="refresh-cw"></i><span>重试</span></button>
        <button class="ghost" id="error-log-btn"><i data-lucide="folder-open"></i><span>打开日志目录</span></button>
      </div>
    </section>
  `;
}

let blankPress = null;
function isLauncherBlank(target) {
  return state.view === "quick" && target.matches(".main-quick, #view, .launcher-shell, .launcher-results, .launcher-tiles, .grid-separator");
}

async function handleClick(event) {
  if (homeTheme.previewing) return;
  if (event.button !== 0) return;
  const press = blankPress;
  blankPress = null;
  if (press && Math.hypot(event.clientX - press.x, event.clientY - press.y) < 5
      && isLauncherBlank(event.target) && state.hideOnBlank && !state.nativeDialogOpen
      && document.querySelector("#shortcutMenu")?.hidden && document.querySelector("#shortcutDialog")?.hidden
      && !document.querySelector(".is-dragging") && !state.busy) {
    WindowHide();
    return;
  }
  const scope = event.target.closest("[data-plugin-scope]");
  if (scope) {
    state.pluginFilter = scope.dataset.pluginScope;
    state.pluginStatus = state.pluginGroup = "all";
    render();
    app.querySelector(".settings-content").scrollTop = 0;
    app.querySelector('[data-plugin-scope][aria-pressed="true"]')?.focus({preventScroll:true});
    return;
  }
  const filter = event.target.closest("[data-plugin-filter]");
  if (filter) {
    state.pluginGroup = filter.dataset.pluginFilter;
    if (filter.hasAttribute("data-clear-filter")) {
      state.pluginFilter = "all";
      state.pluginStatus = "all";
      state.pluginQuery = "";
    }
    render();
    app.querySelector(".settings-content").scrollTop = 0;
    return;
  }
  const pin = event.target.closest("[data-plugin-pin]");
  if (pin) {
    const entry = state.plugins?.find(p => p.info.id === pin.dataset.pluginPin);
    if (!entry?.enabled || entry.issue || state.pluginBusy) return;
    const id = entry.info.id;
    const pins = new Set(state.pluginPins);
    if (pins.has(id)) pins.delete(id);
    else pins.add(id);
    try { localStorage.setItem("ggdesk.plugin-pins.v1", JSON.stringify([...pins])); }
    catch (error) { return showToast(readableError(error),"error"); }
    state.pluginPins = pins;
    const parent = pin.parentElement;
    pin.outerHTML = pluginPin(state,entry.info,esc);
    const links = app.querySelector(".pinned-plugins");
    if (links) links.innerHTML = pluginNav(state,esc);
    if (pins.has(id)) app.querySelector(".plugin-links").scrollTop = 0;
    const search = app.querySelector("#settingsSearch");
    if (search?.value) filterSettings(search);
    drawActionIcons();
    parent.querySelector("[data-plugin-pin]")?.focus({preventScroll:true});
    links?.querySelector(".active")?.scrollIntoView({block:"nearest"});
    return;
  }
  const row = event.target.closest(".ext-row");
  const pluginPage = event.target.closest("[data-plugin-page]") ||
    (!event.target.closest("button, input, label, .ext-actions") && !window.getSelection()?.toString() && row?.querySelector(".ext-open"));
  if (pluginPage && !pluginPage.disabled) {
    try { await openPlugin(pluginPage.dataset.pluginPage); }
    catch (error) { showToast(readableError(error),"error"); }
    return;
  }
  const pluginButton = event.target.closest("[data-plugin-action]");
  if (pluginButton) return pluginAction(pluginButton.dataset.pluginAction, pluginButton.closest("[data-plugin-id]")?.dataset.pluginId);
  // #app also carries data-material for the launcher. Only the explicit bulk
  // action may overwrite individual tile styles.
  const finish = event.target.closest(".material-options button[data-material]");
  if (finish && (isPluginView() || hasToolTiles()) && currentPlugin()) {
    if (finish.dataset.material === "pick") return chooseTileColor("plugin:" + state.pluginID,finish.dataset.tint);
    return updateDesktopTile(() => SetDesktopTileStyle("plugin:" + state.pluginID,finish.dataset.material));
  }
  const btPage = event.target.closest("[data-bt-page]");
  if (btPage) return nextBluetoothPage(btPage);
  const position = event.target.closest("[data-position-action]");
  if (position) {
    const {tile,positionAction} = position.dataset;
    await updateDesktopTile(() => SetDesktopTile(tile,positionAction,position.getAttribute("aria-pressed") !== "true"));
    return;
  }
  const choice = event.target.closest("[data-layout-choice]");
  if (choice) {
    const layout = choice.dataset.layoutChoice;
    try {
      await persistSetting("launcher_layout", layout);
      state.layout = layout;
      rememberEarlyPreferences();
      applyLauncherLayout();
      document.querySelectorAll("[data-layout-choice]").forEach(button =>
        button.setAttribute("aria-pressed", String(button.dataset.layoutChoice === layout)));
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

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
    const menu0 = document.querySelector("#shortcutMenu");
    const action0 = contextAction.dataset.contextAction;
    if (action0 === "desktop-visibility" || action0 === "desktop-refresh") {
      closeShortcutMenu();
      try {
        if (action0 === "desktop-refresh") await refreshDesktopIcons(contextAction);
        else {
          const visible = contextAction.dataset.visible === "true";
          await SetDesktopIconsVisible(visible);
          showToast(visible ? "已显示 Windows 桌面图标" : "已隐藏 Windows 桌面图标");
        }
      } catch (error) {
        showToast(readableError(error), "error");
      }
      return;
    }
    if (action0.startsWith("panel-")) {
      closeShortcutMenu();
      if (action0 === "panel-settings") await setView("settings");
      if (action0 === "panel-desktop") await setView("scan");
      if (action0 === "panel-appearance") await setView("appearance");
      if (action0 === "panel-search") openSearch();
      if (action0 === "panel-hide") WindowHide();
      return;
    }
    if (action0 === "reveal-scan") {
      const path0 = contextAction.dataset.revealPath || "";
      closeShortcutMenu();
      try {
        await RevealPath(path0);
      } catch (error) {
        showToast(readableError(error), "error");
      }
      return;
    }
    if (action0 === "cat-rename" || action0 === "cat-delete" || action0 === "cat-launch") {
      const category0 = menu0?.dataset.category || "";
      closeShortcutMenu();
      try {
        if (action0 === "cat-rename") {
          const nextName = await openShortcutDialog({
            title: "重命名分类",
            message: "保留各快捷方式的归属，只改分类名。",
            value: category0,
            confirmLabel: "保存",
            icon: "pencil",
          });
          if (nextName === null) return;
          const clean = String(nextName).trim();
          if (!clean || clean === category0) return;
          await RenameCategory(category0, clean);
          await refreshAll();
          showToast("分类已重命名");
        } else if (action0 === "cat-launch") {
          await launchCategoryAction(category0);
        } else {
          const count = category0 === "全部" ? 0 : (state.categoryCounts?.[category0] ?? 0);
          const confirmed = await openShortcutDialog({
            title: `删除分类“${category0}”？`,
            message: count ? `该分类有 ${count} 个快捷方式，删除后回到默认分类。` : "该分类当前没有快捷方式。",
            confirmLabel: "删除分类",
            danger: true,
            icon: "trash-2",
          });
          if (!confirmed) return;
          await DeleteCategory(category0);
          if (state.selectedCategory === category0) state.selectedCategory = "全部";
          await refreshAll();
          showToast("分类已删除");
        }
      } catch (error) {
        showToast(readableError(error), "error");
      }
      return;
    }
  }
  if (contextAction) {
    const menu = document.querySelector("#shortcutMenu");
    const id = Number(menu?.dataset.id);
    const item = state.shortcuts.find((shortcut) => Number(shortcut.id) === id);
    const action = contextAction.dataset.contextAction;
    if (action === "category-list" && item) {
      renderShortcutCategoryMenu(menu, item);
      return;
    }
    if (action === "copy-list" && item) {
      renderShortcutCopyMenu(menu, item);
      return;
    }
    if (action === "menu-back" && item) {
      renderShortcutMainMenu(menu, item);
      return;
    }
    closeShortcutMenu();
    // 空白处右键的「添加快捷方式」「添加网页搜索」「添加系统命令」不挂在任何条目上，没有 id；它们不需要 id，别被下面的判断吞掉。
    if (id || action === "add-manual" || action === "add-web" || action === "add-system") {
      try {
        await runShortcutAction(action, id);
      } catch (error) {
        showToast(readableError(error), "error");
      }
    }
    return;
  }

  // 扫描结果上的分类：点开是分类清单，选中的就是加入启动页时归进的分类。
  // 得排在下面那句 closeShortcutMenu() 前面：清单是记在菜单上的，菜单一关就找不着是给哪一条改分类了。
  const scanCategory = event.target.closest("[data-scan-category]");
  if (scanCategory) {
    openScanCategoryMenu(Number(scanCategory.dataset.scanCategory), scanCategory);
    return;
  }
  const scanCategoryPick = event.target.closest("[data-scan-category-pick]");
  if (scanCategoryPick) {
    const index = Number(document.querySelector("#shortcutMenu")?.dataset.scanIndex);
    const items = index === -1 ? scanScope(state.scanResults,state).selected.filter(item => item.status === "新增") : [state.scanResults[index]];
    closeShortcutMenu();
    if (items[0] && !state.busy && !state.scanWriting && scanCategoryPick.dataset.scanCategoryPick) {
      for (const item of items) {
        item.category = scanCategoryPick.dataset.scanCategoryPick;
        item.categoryEdited = true;
      }
      persistScanSession();
      renderScanResults();
    }
    return;
  }
  const externalLink = event.target.closest("[data-open-url]");
  if (externalLink) {
    event.preventDefault();
    try {
      await OpenURL(externalLink.dataset.openUrl);
    } catch (error) {
      showToast(readableError(error), "error");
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

  const tablePageButton = event.target.closest("[data-table-page]");
  if (tablePageButton) {
    state.tablePage += Number(tablePageButton.dataset.tablePage) || 0;
    renderShortcutTable();
    // 底部那条的「下一页」离表格开头有整整一页远，翻页后回到表格顶部。
    document.querySelector("#shortcutTableBody")?.scrollIntoView({ block: "start" });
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
    state.bufferOwnsQuery = false;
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
    // 收进托盘 = 把窗口藏起来：任务栏上不再有它，右下角的托盘图标还在，点图标或按全局热键唤回。
    if (windowButton.dataset.window === "min") return state.minimizeAction === "tray" ? WindowHide() : WindowMinimise();
    if (windowButton.dataset.window === "max") return WindowToggleMaximise();
    if (windowButton.dataset.window === "close") {
      // 关闭行为可配置：退出，或最小化到托盘。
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
      const target = settingsViewButton.dataset.settingsView;
      const query = settingsViewButton.closest(".settings-nav")?.querySelector("#settingsSearch")?.value.trim();
      if (target === "plugins" && query) {
        state.pluginQuery = filterPlugins(state.plugins, "all", query).length ? query : "";
        state.pluginFilter = "all";
        state.pluginStatus = state.pluginGroup = "all";
        state.pluginScroll = 0;
      } else if (target === "plugins" && settingsViewButton.closest(".settings-nav")) {
        state.pluginQuery = "";
        state.pluginFilter = "installed";
        state.pluginStatus = state.pluginGroup = "all";
        state.pluginScroll = 0;
      }
      await setView(target);
      if (target === "plugins" && query) app.querySelector("#pluginSearch")?.select();
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const categoryChip = event.target.closest("[data-category-filter]");
  if (categoryChip) {
    state.selectedCategory = categoryChip.dataset.categoryFilter;
    state.activeIndex = state.query.trim() ? 0 : -1;
    try {
      await loadShortcuts();
    } catch (error) {
      showToast(readableError(error), "error");
    }
    // 分类条超出可视宽度时，把激活的芯片滚进视野。
    document.querySelector(".filter-chip.active")?.scrollIntoView({ block: "nearest", inline: "nearest" });
    // 点完分类接着打字的概率很高：焦点留在结果区，走不经过输入法的输入即搜。
    state.bufferOwnsQuery = false;
    focusLauncherKeys();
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

  const scanTab = event.target.closest("[data-scan-status]");
  const page = event.target.closest("[data-scan-page]");
  if (scanTab || page || event.target.closest("[data-scan-reset]")) {
    if (page) state.scanPage += Number(page.dataset.scanPage);
    else if (scanTab) {
      state.scanStatus = scanTab.dataset.scanStatus;
      state.scanPage = 1;
    } else resetScanFilter();
    renderScanResults({resetScroll:true});
    return;
  }
  if (event.target.closest("[data-scan-select-all]")) return changeScanSelection("new");
  if (event.target.closest("[data-scan-unselect]")) return changeScanSelection("none");
  if (event.target.closest('[data-ai="close-review"]')) return closeScanReview();
  if (event.target.closest("[data-ai-review]")) return reviewSelectedScan();
  if (event.target.closest("[data-scan-clear]")) {
    if (state.busy || state.scanWriting) return;
    state.scanResults = [];
    state.scanSummary = "";
    state.scanFinished = false;
    resetScanFilter();
    persistScanSession(true);
    render();
    return;
  }
  const scanRow = event.target.closest(".scan-result-item");
  if (scanRow && !event.target.closest("button,input") && !window.getSelection()?.toString()) {
    scanRow.querySelector('input[type="checkbox"]')?.click();
    return;
  }

  // 只切换缩略图，保留其他设置和输入焦点。
  const previewMode = event.target.closest("[data-fence-preview]");
  if (previewMode) {
    cancelPlacement();
    state.fencePreview = previewMode.dataset.fencePreview === "plan";
    document.querySelectorAll("[data-fence-preview]").forEach((button) => {
      button.setAttribute("aria-pressed", String(button === previewMode));
    });
    document.querySelector(".desktop-map-panel").innerHTML = desktopMapMarkup(state.fence);
    const placed = new Set(desktopPreviewWidgets(state.fence).map((widget) => widget.kind));
    document.querySelectorAll("[data-widget-space]").forEach((note) => {
      note.hidden = placed.has(note.dataset.widgetSpace);
    });
    drawActionIcons();
    return;
  }
  const cityOption = event.target.closest?.("#widgetCityResults .widgets-city-option");
  if (cityOption) {
    try {
      await pickWidgetCity(cityOption.dataset.cityKey, cityOption.dataset.cityLabel || "");
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }

  const id = event.target.closest("[id]")?.id || event.target.id;
  try {
    if (id === "toggleTheme") {
      await toggleTheme();
    } else if (id === "openSearch") {
      openSearch();
    } else if (id === "clearSearch") {
      state.searchOpen = false;
      state.query = "";
      state.bufferOwnsQuery = false;
      state.activeIndex = -1;
      await loadShortcuts();
      focusLauncherKeys();
    } else if (id === "resetFilters") {
      state.searchOpen = false;
      state.query = "";
      state.bufferOwnsQuery = false;
      state.selectedCategory = "全部";
      state.activeIndex = -1;
      await loadShortcuts();
      focusLauncherKeys();
    } else if (id === "scanButton") await runScan();
    else if (id === "migrateDesktop") await changeDesktopMigration(false);
    else if (id === "restoreDesktop") await changeDesktopMigration(true);
    else if (id === "viewDesktopGroup") await viewDesktopGroup();
    else if (id === "refreshDesktopIcons") await refreshDesktopIcons(app.querySelector("#refreshDesktopIcons"));
    else if (id === "pickScanPath" || id === "clearScanPath") {
      const path = id === "pickScanPath" ? await withNativeDialog(() => PickDirectory("选择扫描目录")) : "";
      if (id === "pickScanPath" && !path) return;
      state.scanPath = path;
      const input = document.querySelector("#scanPath");
      if (input) input.value = path;
      syncScanSources();
      await persistSetting("last_scan_path",path);
    }
    else if (id === "outputToggle") {
      const section = document.querySelector("#outputSection");
      if (section) {
        section.open = true;
        section.scrollIntoView({ block: "nearest", behavior: "smooth" });
        document.querySelector("#outputPathInput")?.focus({ preventScroll: true });
      }
    }
    else if (id === "stopScan") await stopScan();
    else if (id === "addScanButton") await commitScan();
    else if (id === "generateButton") await commitScan(true);
    else if (id === "createCategory") await createCategory();
    else if (id === "renameCategory") await renameCategory();
    else if (id === "deleteCategory") await deleteCategoryAction();
    else if (id === "autoClassify") await autoClassify();
    else if (id === "aiTest") await testAIConnection();
    else if (id === "aiSave") await saveAIConnection();
    else if (id === "aiToggleKey") toggleAIKeyVisibility();
    else if (id === "aiClearKey") await clearAIKey();
    else if (id === "aiClassify") await runAIClassify();
    else if (id === "outputResolve") await resolveOutput();
    else if (id === "outputSave") await saveOutput();
    else if (id === "pickOutputFolder") await pickOutputFolder();
    else if (id === "outputPreviewBtn") await loadOutputPreview(true);
    else if (id === "dedupAnalyze") await analyzeDuplicates();
    else if (id === "dedupClean") await cleanDuplicates();
    else if (id === "saveRules") await saveRules();
    else if (id === "rulesRevert") {
      state.rulesDraft = null;
      render();
      showToast("已经放下了没保存的修改");
    }
    else if (id === "refreshData") await refreshAll();
    else if (id === "panelPickSource") {
      const path = await withNativeDialog(() => PickDirectory("选择自动识别文件的目录"));
      if (path) await updateDesktopTile(() => setTileSource(path));
    }
    else if (id === "panelClearSource") await updateDesktopTile(() => setTileSource(""));
    else if (id === "fenceOrganize") await organizeDesktopIconsAction();
    else if (id === "fenceTidy") await tidyDesktopIconsAction();
    else if (id === "fenceRestore") await restoreDesktopIconsAction();
    else if (id === "fencePeek") await peekDesktopAction();
    else if (id === "fenceRefresh") {
      await loadFenceState();
      if (isPluginView()) render();
    }
    else if (id === "widgetCitySearch") await searchWidgetCityAction();
    else if (id === "widgetWeatherRefresh") await refreshWidgetWeatherAction();
    else if (id === "backupData") await backupData();
    else if (id === "exportData") await exportData();
    else if (id === "importData") await importData();
    else if (id === "quitApp") await Quit();
    else if (id === "updateCheck") await checkForUpdateAction();
    else if (id === "updateInstall") await downloadAndInstallUpdateAction();
    else if (id === "updatePage") await openUpdatePageAction();
    else if (id === "resetData") await resetData();
    else if (id === "vacuumDB") await vacuumDB();
    else if (id === "checkBroken") await checkBroken();
    else if (id === "cleanBroken") await cleanBroken();
    else if (id === "openBackupsDir") await OpenBackupsDir();
    else if (id === "cleanBackups") await cleanBackups();
    else if (id === "resetWindowPos") await resetWindowPos();
    else if (id === "openLogsDir") await OpenLogsDir();
    else if (id === "openConfigDir") await OpenConfigDir();
    else if (id === "error-log-btn") await OpenLogsDir();
    else if (id === "empty-manual-add") await openManualAddDialog();
    else if (id === "empty-system-add") await addSystemCommandsAction();
    else if (id === "batchMove") await batchMoveSelected();
    else if (id === "batchDelete") await batchDeleteSelected();
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

// 进入扫描/去重页时恢复本会话的上次结果。
function setTileSource(path) {
  return state.pluginID === PANEL_PLUGIN ? SetDesktopPanelSource(path) : SetPluginSource(state.pluginID, path);
}

function restoreViewSession(view) {
  if ((view || "quick") === "scan") restoreScanSession();
  if ((view || "quick") === "dedup") {
    const hadGroups = Boolean(state.dedupGroups.length);
    restoreDedupSession();
    // 从会话缓存恢复出来的分组不带勾选状态，按建议重新初始化一次。
    if (!hadGroups && state.dedupGroups.length) resetDedupChecked();
  }
}

async function setView(view, {previewTheme = false} = {}) {
  const navigation = ++viewGeneration;
  homeTheme.preview(previewTheme);
  if (view === DESKTOP_VIEW) state.pluginID = PANEL_PLUGIN;
  if (view === WIDGET_VIEW) state.pluginID = WIDGET_PLUGIN;
  if (view !== DESKTOP_VIEW) state.fencePreview = false;
  if (isSettingsView(view) && (!state.plugins || view === "plugins")) await loadPlugins({styles: !state.plugins});
  if (navigation !== viewGeneration) return;
  if ((isPluginView(view) || view === "tool") && !currentPlugin() || ["ai","corners"].includes(view) && !toolOn(view)) {
    state.pluginFilter = "all";
    state.pluginStatus = state.pluginGroup = "all";
    state.pluginQuery = "";
    view = "plugins";
  }
  if (state.view === "plugins" && view !== "plugins") state.pluginScroll = app.querySelector(".settings-content")?.scrollTop || 0;
  state.pluginNavScroll = app.querySelector(".plugin-links")?.scrollTop ?? state.pluginNavScroll;
  restoreViewSession(view);
  // 切换视图必须立即生效：先切换 state.view 并重绘界面，
  // 再在后台刷新该视图所需的数据。这样即使后端取数报错或卡住，
  // 界面也一定会切过去，绝不会出现"点了没反应"。
  state.view = view || "quick";
  SetCompactPanel(state.view === "quick" && state.layout === "minimal").catch(reportFrontendError);
  if (state.view !== "quick") state.searchOpen = false;
  if (state.layout === "minimal" && state.view === "quick" && state.selectedCategory !== desktopCategory()) state.selectedCategory = "全部";
  // 上一页遗留的错误提示不带进新页面；取数真失败时加载函数会重新设置它。
  state.error = "";
  renderShell();

  // loadShortcuts / loadOutputPreview 结束时自己重绘；数据管理的三个加载函数不画，要在这里补一次。
  // 其余设置页没有异步加载，上面的 renderShell() 已经画好——别再画一遍：设置中心的大表画一次要上百毫秒，
  // 之前每进一个设置页都连画两遍。
  let needsPaint = state.view === "data" || isPluginView() || state.view === "ai" || state.view === "about" || state.view === "corners";
  try {
    if (hasToolTiles()) {
      await loadFenceState();
      drawToolTiles();
    } else if (state.view === "quick") {
      await loadShortcuts();
    } else if (state.view === "library") {
      await loadLibraryRows();
      needsPaint = true;
    } else if (state.view === "corners") {
      await loadCornerSettings();
    } else if (state.view === "ai") {
      await loadAISettings();
    } else if (state.view === "data") {
      state.broken = null;
      await Promise.all([loadOverview(), loadSettings(), loadBackups()]);
    } else if (isPluginView()) {
      await Promise.all([loadFenceState(), loadSystemTheme()]);
    } else if (state.view === "about") {
      await loadUpdateState();
    }
  } catch (error) {
    if (navigation !== viewGeneration) return;
    state.error = readableError(error);
    needsPaint = true;
  }
  if (navigation === viewGeneration && needsPaint) render();
}

async function loadBackups() {
  try {
    state.backups = await ListBackups() || [];
  } catch (_) {
    state.backups = [];
  }
  try {
    state.dataStats = await GetDataStats();
  } catch (_) {
    state.dataStats = null;
  }
}

async function handleChange(event) {
  const target = event.target;
  if (target.id === "desktopIconsVisible") {
    await changeDesktopVisibility(target);
  } else if (target.id === "settingShowLogo") {
    target.disabled = true;
    const previous = state.showLogo;
    state.showLogo = target.checked;
    syncBrand();
    try {
      await persistSetting("launcher_show_logo", String(state.showLogo));
    } catch (error) {
      state.showLogo = previous;
      showToast(readableError(error), "error");
    } finally {
      target.disabled = false;
      syncBrand();
      if (state.view === "quick") syncCategoryOverflow();
    }
  } else if (target.id === "pluginStatus") {
    state.pluginStatus = target.value;
    renderPluginRows();
  } else if (target.dataset.pluginToggle) {
    await pluginAction(target.checked ? "enable" : "disable",target.dataset.pluginToggle);
  } else if (target.dataset.tileScale) {
    await updateDesktopTile(() => api("SetDesktopTileScale",target.dataset.tileScale,Number(target.value)));
  } else if (target.dataset.tileStyle) {
    if (target.value === "pick") {
      target.value = tileMaterial(state.fence,target.dataset.tileStyle);
      return chooseTileColor(target.dataset.tileStyle,target.value);
    }
    await updateDesktopTile(() => SetDesktopTileStyle(target.dataset.tileStyle,target.value));
  } else if (target.id === "compactCategory") {
    state.selectedCategory = target.value;
    state.activeIndex = state.query.trim() ? 0 : -1;
    await loadShortcuts();
    focusLauncherKeys();
  } else if (target.id === "sortBy" || target.id === "settingSort") {
    const next = target.value;
    if (!validSort(next) || next === state.sortBy) return;
    target.disabled = true;
    try {
      await persistSetting("launcher_sort_by", next);
      state.sortBy = next;
    } catch (error) {
      target.value = state.sortBy;
      showToast(`排序未保存，${readableError(error)}`, "error");
      return;
    } finally {
      target.disabled = false;
    }
    state.activeIndex = 0;
    await loadShortcuts();
  } else if (target.matches?.("[data-panel-hotkey]")) {
    await saveHotkey(target);
  } else if (target.id === "scanSource") {
    state.scanSource = target.value;
    state.scanPage = 1;
    renderScanResults({resetScroll:true});
  } else if (target.id === "scanSelectVisible") {
    changeScanSelection(target.checked ? "all" : "none");
  } else if (target.id === "scanAlsoAdd") {
    state.scanAlsoAdd = target.checked;
    syncScanToolbar();
  } else if (target.dataset.scanIndex !== undefined) {
    syncScanSelection(target);
  } else if (target.matches("#scanStartMenu,#scanUWP,#scanDesktop,#scanLinks")) {
    const [field,key] = {
      scanStartMenu:["includeStartMenu","scan_include_start_menu"],
      scanUWP:["includeUWP","scan_include_uwp"],
      scanDesktop:["includeDesktop","scan_include_desktop"],
      scanLinks:["includeLinks","scan_include_links"],
    }[target.id];
    state[field] = target.checked;
    syncScanSources();
    try { await persistSetting(key,String(target.checked)); }
    catch (error) { showToast(readableError(error),"error"); }
  } else if (target.classList.contains("row-select")) {
    const id = Number(target.dataset.id);
    if (target.checked) state.rowSelection.add(id);
    else state.rowSelection.delete(id);
    target.closest("tr")?.classList.toggle("is-selected", target.checked);
    syncBatchBar();
  } else if (target.id === "selectAllRows") {
    // 「全选」选的是当前筛选出的全部条目，不分页；批量移动 / 移除针对的也是这份选择。
    const visible = filteredTableRows();
    if (target.checked) visible.forEach((item) => state.rowSelection.add(Number(item.id)));
    else state.rowSelection.clear();
    renderShortcutTable();
  } else if (target.classList.contains("dedup-del")) {
    syncDedupRow(target.closest(".dedup-item"));
  } else if (target.dataset.rule !== undefined) {
    if (target.dataset.rule === "enable_size_filter") document.querySelector(".scan-size-limits").hidden = !target.checked;
    // 只更新开关旁的状态文字；修改记进 rulesDraft，窗口底下的操作条跟着出来。
    const statusText = target.closest(".checkline")?.querySelector("span");
    if (statusText) statusText.textContent = target.checked ? "已启用" : "已停用";
    captureRulesDraft();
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
  } else if (target.id === "categoryManage") {
    // 分类下拉旁的数量提示（R70）。
    const count = state.categoryCounts?.[target.value] ?? 0;
    const hint = document.querySelector("#categoryManageHint");
    if (hint) hint.textContent = `${target.value} · ${count} 个快捷方式`;
    target.title = hint ? hint.textContent : target.title;
    // 鼠标正停在这个下拉上时，title 已交给玻璃提示层，提示文本要跟着更新。
    if (target.dataset.tip !== undefined) target.dataset.tip = target.title;
  } else if (target.id === "settingHideOnBlank") {
    state.hideOnBlank = target.checked;
    await persistSetting("hide_on_blank", String(target.checked));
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
    const hint = document.getElementById("closeActionHint");
    if (hint) hint.textContent = closeActionHintText();
    showToast(state.closeAction === "hide" ? "关闭按钮将把窗口收进托盘" : "关闭按钮将退出程序");
  } else if (target.id === "settingMinimizeAction") {
    state.minimizeAction = target.value === "tray" ? "tray" : "taskbar";
    await persistSetting("minimize_action", state.minimizeAction);
    showToast(state.minimizeAction === "tray" ? "最小化按钮将把窗口收进托盘" : "最小化按钮将缩到任务栏");
  } else if (target.id === "settingPopupPosition") {
    state.popupPosition = ["remember", "cursor", "center"].includes(target.value) ? target.value : "remember";
    await persistSetting("hotkey_position", state.popupPosition);
    const hint = document.getElementById("popupPositionHint");
    if (hint) hint.textContent = popupPositionHintText();
    showToast(state.popupPosition === "remember" ? "唤出时窗口留在上次的位置" : "下次按热键或点托盘图标生效");
  } else if (target.id === "settingSearchEngine") {
    state.searchEngine = SEARCH_ENGINES.some((engine) => engine.id === target.value) ? target.value : SEARCH_ENGINES[0].id;
    await persistSetting("search_engine", state.searchEngine);
    if (state.query) await loadShortcuts({ preserveLayout: true, quiet: true });
    showToast(`联网搜索将使用${searchEngineName(state.searchEngine)}`);
  } else if (target.id === "settingFocusRunning") {
    state.focusRunning = target.checked;
    await persistSetting("focus_running", state.focusRunning ? "true" : "false");
    showToast(state.focusRunning ? "已运行的程序会切到它的窗口" : "已关闭：照常再开一个");
  } else if (target.id === "settingKeepSearch") {
    try {
      await persistSetting("launcher_keep_search", String(target.checked));
      state.keepSearch = target.checked;
      rememberEarlyPreferences();
      applyLauncherLayout();
    } catch (error) {
      target.checked = state.keepSearch;
      showToast(readableError(error), "error");
    }
  } else if (target.id === "settingHideLabels") {
    state.hideLabels = target.checked;
    await persistSetting("launcher_hide_labels", state.hideLabels ? "true" : "false");
    applyLauncherSize();
    showToast(state.hideLabels ? "启动页只显示图标" : "启动页恢复显示名称");
  } else if (target.id === "settingHotkeyEnabled") {
    await saveHotkeyEnabled(target);
  } else if (target.id === "settingFenceEnabled") {
    try {
      await SetDesktopFenceEnabled(target.checked);
      if (state.fence) state.fence.enabled = target.checked;
      await loadFenceState();
      if (isPluginView()) render();
      showToast(target.checked
        ? (state.fence?.hasLayout ? "桌面格子已显示" : "桌面格子已打开：还没有整理过，点「整理桌面图标」把图标归进格子")
        : "桌面格子已隐藏");
    } catch (error) {
      target.checked = !target.checked;
      showToast(readableError(error), "error");
    }
  } else if (target.id === "settingUpdateCheck") {
    try {
      await persistSetting("auto_update_check", String(target.checked));
      state.update.autoCheck = target.checked;
      showToast(target.checked ? "启动后会自动检查更新" : "不再自动检查更新；仍然可以手动检查");
    } catch (error) {
      target.checked = state.update.autoCheck;
      showToast(readableError(error),"error");
    }
  } else if (target.id === "settingCornerEnabled" || target.id === "settingCornerDelay" || target.dataset.corner !== undefined) {
    await saveCornerSettingsFromForm(target);
  } else if (target.id === "settingFenceColumns") {
    try {
      await SetDesktopFenceColumns(Number(target.value));
      state.fencePreview = true;
      await loadFenceState();
      if (isPluginView()) render();
      showToast("下次整理时按新的列数排");
    } catch (error) {
      target.value = String(state.fence?.columns || 5);
      showToast(readableError(error), "error");
    }
  } else if (target.dataset.widgetToggle !== undefined) {
    const kind = target.dataset.widgetToggle;
    // 打开天气时顺手立刻取一次（写着「取天气中…」，取到了推 widgets:weather 事件）。
    await saveWidgetSettings({ [kind]: target.checked }, { waitWeather: kind === "weather" && target.checked });
  } else if (target.dataset.panelVisible) {
    await updateDesktopTile(() => SetDesktopTile(target.dataset.panelVisible, "visible", target.checked));
  }
}

async function handleInput(event) {
  if (event.target.id === "searchBox") {
    if (!state.searchOpen || !event.target.isConnected || event.target.value !== state.query) return;
    state.bufferOwnsQuery = false;
    // 搜索框清空之后不再选中任何一格（和一开始一样）；有搜索词时选中第一项。
    state.activeIndex = state.query.trim() ? 0 : -1;
    try {
      // 静默刷新：边打字边出结果，网格不闪骨架屏。
      await loadShortcuts({ preserveLayout: true, quiet: true });
    } catch (error) {
      showToast(readableError(error), "error");
    }
    syncSearchChrome();
  } else if (event.target.id === "tableFilter") {
    // 只重绘表格容器，保住输入框焦点和光标位置。筛选词一变就从第一页看起。
    state.tableQuery = event.target.value;
    state.tablePage = 1;
    renderShortcutTable();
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
      rememberEarlyPreferences();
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
  if (result && Number(result.dataset.id) > 0 && Number(result.dataset.id) !== state.dragId) {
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
    if (category === "全部" || category === desktopCategory()) return;
    try {
      await runShortcutAction("move", dragId, category);
    } catch (error) {
      showToast(readableError(error), "error");
    }
    return;
  }
  if (state.sortBy !== "custom") return;
  const result = event.target.closest(".launcher-result");
  if (result && Number(result.dataset.id) > 0 && Number(result.dataset.id) !== state.dragId) {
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
  if (homeTheme.previewing) return;
  if (!Array.isArray(paths) || !paths.length) return;
  if (state.view === "scan") {
    if (state.busy || state.scanWriting) return;
    if (paths.length !== 1) return showToast("请一次拖入一个扫描目录","error");
    const input = document.querySelector("#scanPath");
    if (input) {
      state.scanPath = input.value = paths[0];
      syncScanSources();
      input.focus();
    }
    return;
  }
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
  if (homeTheme.previewing) {
    event.preventDefault();
    return;
  }
  if (event.target.closest("#shortcutMenu")) {
    event.preventDefault();
    return;
  }
  const menu = document.querySelector("#shortcutMenu");

  // 扫描页右键：把干扰项快速加入黑名单/忽略目录，下次扫描生效。
  // 下标取自条目自身的 data-scan-index：过滤后 DOM 顺序与 state 顺序不再一致。
  const scanItem = event.target.closest(".scan-result-item");
  if (scanItem && state.view === "scan") {
    const item = state.scanResults[Number(scanItem.dataset.scanIndex)];
    if (!item || !menu) return;
    event.preventDefault();
    closeShortcutMenu();
    const isURL = item.sourceType === "url";
    // 应用商店条目的"文件名"约定为 AppID.exe（与黑名单匹配逻辑一致）；网址没有文件可屏蔽。
    const fileName = item.sourceType === "uwp"
      ? `${item.exePath}.exe`
      : baseName(item.exePath) || item.name;
    const dirName = item.canIgnoreDir ? baseName(item.rootPath || "") : "";
    // 网址和应用商店条目没有可定位的目标文件，只能定位生成出来的快捷方式文件。
    const revealPath = isURL || item.sourceType === "uwp" ? (item.lnkPath || "") : scanPathLabel(item);
    menu.dataset.id = "";
    menu.dataset.anchorX = String(event.clientX);
    menu.dataset.anchorY = String(event.clientY);
    menu.dataset.mode = "scan";
    menu.innerHTML = `
      <div class="shortcut-menu-name" title="${esc(item.name)}">${esc(item.name)}</div>
      <button type="button" role="menuitem" data-context-action="reveal-scan" data-reveal-path="${esc(revealPath)}" ${revealPath ? "" : "disabled"}>
        <span class="shortcut-menu-icon"><i data-lucide="folder-open"></i></span>
        <span>打开文件位置</span>
        <span></span>
      </button>
      ${isURL ? "" : `
      <button type="button" role="menuitem" data-scan-block="blocklist" data-scan-block-value="${esc(fileName)}">
        <span class="shortcut-menu-icon"><i data-lucide="shield-check"></i></span>
        <span>屏蔽文件 “${esc(fileName)}”</span>
        <span></span>
      </button>`}
      ${!isURL && item.sourceType !== "uwp" && dirName ? `
      <button type="button" role="menuitem" data-scan-block="ignored_dirs" data-scan-block-value="${esc(dirName)}">
        <span class="shortcut-menu-icon"><i data-lucide="folder-open"></i></span>
        <span>忽略目录 “${esc(dirName)}”</span>
        <span></span>
      </button>` : ""}
    `;
    showShortcutMenu(menu);
    return;
  }

  // 分类芯片右键：重命名 / 删除，把设置页的动作带到首页。
  const chip = event.target.closest(".filter-chip");
  if (chip && chip.dataset.categoryFilter && state.view === "quick") {
    event.preventDefault();
    closeShortcutMenu();
    const category = chip.dataset.categoryFilter;
    if (category === "全部") return;
    const menu = document.querySelector("#shortcutMenu");
    if (!menu) return;
    menu.dataset.id = "";
    menu.dataset.category = category;
    menu.dataset.anchorX = String(event.clientX);
    menu.dataset.anchorY = String(event.clientY);
    menu.dataset.mode = "chip";
    if (category === desktopCategory()) {
      menu.innerHTML = `
        <div class="shortcut-menu-name">${esc(category)} · ${state.overview.desktop.available} 项</div>
        ${contextMenuButton("desktop-visibility", "eye", "读取显示状态…", {disabled:true})}
        ${contextMenuButton("desktop-refresh", "refresh-cw", "刷新快捷方式图标", {disabled:!state.overview.desktop.available})}
        ${contextMenuButton("panel-desktop", "history", "桌面快照")}
      `;
      const toggle = menu.querySelector('[data-context-action="desktop-visibility"]');
      showShortcutMenu(menu);
      GetDesktopIconsVisible().then(visible => {
        if (!toggle.isConnected) return;
        toggle.dataset.visible = String(!visible);
        toggle.querySelector("span:nth-child(2)").textContent = visible ? "隐藏 Windows 桌面图标" : "显示 Windows 桌面图标";
        toggle.disabled = false;
      }).catch(() => {
        toggle.querySelector("span:nth-child(2)").textContent = "无法读取桌面显示状态";
      });
      return;
    }
    menu.innerHTML = `
      <div class="shortcut-menu-name" title="${esc(category)}">${esc(category)}</div>
      ${contextMenuButton("cat-launch", "play", `启动“${category}”里的全部应用`)}
      <div class="shortcut-menu-separator"></div>
      ${contextMenuButton("cat-rename", "pencil", "重命名分类")}
      ${contextMenuButton("cat-delete", "trash-2", "删除分类", { danger: true })}
    `;
    showShortcutMenu(menu);
    return;
  }
  // 右键网格空白处：手动添加快捷方式、系统命令的入口。
  // 搜索框等可编辑控件保留系统自带的剪切/粘贴菜单。
  const shell = event.target.closest(".main-quick");
  if (shell && !event.target.closest(".launcher-result, input, textarea, select, [contenteditable]") && state.view === "quick") {
    event.preventDefault();
    closeShortcutMenu();
    if (!menu) return;
    menu.dataset.id = "";
    menu.dataset.anchorX = String(event.clientX);
    menu.dataset.anchorY = String(event.clientY);
    menu.dataset.mode = "blank";
    menu.innerHTML = `
      <button type="button" role="menuitem" data-context-action="panel-search"><span class="shortcut-menu-icon"><i data-lucide="search"></i></span><span>搜索</span></button>
      <button type="button" role="menuitem" data-context-action="panel-appearance"><span class="shortcut-menu-icon"><i data-lucide="palette"></i></span><span>首页主题</span></button>
      <button type="button" role="menuitem" data-context-action="panel-settings"><span class="shortcut-menu-icon"><i data-lucide="settings"></i></span><span>设置</span></button>
      <button type="button" role="menuitem" data-context-action="panel-hide"><span class="shortcut-menu-icon"><i data-lucide="minus"></i></span><span>收起面板</span></button>
      <div class="shortcut-menu-separator"></div>
      <button type="button" role="menuitem" data-context-action="add-manual">
        <span class="shortcut-menu-icon"><i data-lucide="plus"></i></span>
        <span>添加快捷方式</span>
        <span></span>
      </button>
      ${toolOn("web") ? `<button type="button" role="menuitem" data-context-action="add-web">
        <span class="shortcut-menu-icon"><i data-lucide="globe"></i></span>
        <span>添加网页搜索…</span>
        <span></span>
      </button>` : ""}
      ${toolOn("system") ? `<button type="button" role="menuitem" data-context-action="add-system">
        <span class="shortcut-menu-icon"><i data-lucide="settings"></i></span>
        <span>添加系统命令…</span>
        <span></span>
      </button>` : ""}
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
  // 直达结果（算式、文件、窗口……）不是库里的条目，给它们自己的小菜单。
  if (item.quick) return renderQuickMenu(menu, item);
  const target = shortcutTarget(item);
  const fileTarget = String(item.exePath || item.lnkPath || "").trim();
  const isURL = item.sourceType === "url";
  const isFolder = item.sourceType === "folder";
  const isSystem = item.sourceType === "system";
  const shellItem = item.sourceType === "desktop_shell";
  const canElevate = Boolean(fileTarget) && !isURL && !isFolder && !isSystem && !shellItem;
  const canTaskbarPin = toolOn("taskbar") && canTaskbarPinItem(item);
  menu.dataset.mode = "main";
  menu.innerHTML = `
    <div class="shortcut-menu-name" title="${esc(item.name)}">${esc(item.name)}</div>
    ${contextMenuButton("launch", "play", isFolder ? "打开文件夹" : isSystem ? "执行" : shellItem || item.sourceType === "desktop_file" ? "打开" : "启动")}
    ${contextMenuButton("launch-admin", "shield-check", "以管理员身份运行", { disabled: !canElevate, title: canElevate ? "" : isURL ? "网页快捷方式不支持管理员启动" : isFolder ? "文件夹不支持管理员启动" : isSystem ? "系统命令不支持管理员启动" : "此快捷方式不支持管理员启动" })}
    ${toolOn("runas") && canElevate && item.sourceType !== "uwp" && /\.(exe|lnk)$/i.test(fileTarget)
      ? contextMenuButton("launch-as-user","user-round-cog",state.lang === "en-US" ? "Run as another user" : "以其他用户身份运行") : ""}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("locate", "folder-open", isFolder ? "定位文件夹" : "打开文件位置", { disabled: !fileTarget || isURL || isSystem || shellItem, title: isURL ? "网页快捷方式没有文件位置" : isSystem || shellItem ? "系统入口没有文件位置" : "" })}
    ${contextMenuButton("copy-list", "copy", "复制", { trailingIcon: "chevron-right" })}
    ${contextMenuButton("pin", item.pinned ? "pin-off" : "pin", item.pinned ? "取消固定" : "固定到最前")}
    ${toolOn("taskbar") ? contextMenuButton("taskbar-pin", "panel-bottom", "固定到任务栏", { disabled: !canTaskbarPin, title: canTaskbarPin ? "" : taskbarPinUnavailableTitle(item) }) : ""}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("category-list", "folder-input", "移动到分类", { trailingIcon: "chevron-right" })}
    ${contextMenuButton("rename", "pencil", "重命名")}
    ${contextMenuButton("alias", "tag", "设置别名…", { note: item.aliases || "未设置" })}
    ${contextMenuButton("edit-target", "file-output", "编辑目标路径", { disabled: !fileTarget || isSystem || shellItem })}
    ${toolOn("collections") ? contextMenuButton("edit-tags","tags",state.lang === "en-US" ? "Edit tags" : "编辑标签…") : ""}
    ${toolOn("customize") ? contextMenuButton("customize","image-plus",state.lang === "en-US" ? "Icon & working folder" : "图标与工作目录…") : ""}
    ${contextMenuButton("hotkey", "keyboard", "设置热键…", { note: item.hotkey || "未设置" })}
    ${contextMenuButton("properties", "info", "属性")}
    <div class="shortcut-menu-separator"></div>
    ${contextMenuButton("delete", "trash-2", "从快捷页移除", { danger: true })}
  `;
  showShortcutMenu(menu);
  // 这一项的文字要看它现在固定到任务栏上没有：菜单打开之后再去问，问到了就地改。
  if (canTaskbarPin) refreshTaskbarPinMenuItem(item);
}

// 固定到任务栏只对程序和应用的快捷方式有意义；网页、系统命令不行。应用列表里扫进来的条目（开始菜单）也可以，
// 能不能固定最后由后端说了算：不行的话它会把原因报回来，菜单上就地写明。
function canTaskbarPinItem(item) {
  return !["url", "system", "desktop_shell"].includes(item.sourceType);
}

function taskbarPinUnavailableTitle(item) {
  if (["system","desktop_shell"].includes(item.sourceType)) return "系统入口不支持固定到任务栏";
  return "网页不能固定到任务栏";
}

async function refreshTaskbarPinMenuItem(item) {
  let pinState;
  try {
    pinState = await GetTaskbarPinState(Number(item.id));
  } catch (_) {
    return;
  }
  // 问回来的时候菜单可能已经关了、或者换成了另一条的菜单。
  const menu = document.querySelector("#shortcutMenu");
  if (!menu || menu.hidden || menu.dataset.id !== String(item.id)) return;
  const button = menu.querySelector('[data-context-action="taskbar-pin"]');
  if (!button) return;
  if (button.children[1]) button.children[1].textContent = pinState.pinned ? "从任务栏取消固定" : "固定到任务栏";
  if (!pinState.canPin) {
    button.disabled = true;
    button.title = pinState.reason || "这个快捷方式不能固定到任务栏";
  }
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
          <span class="shortcut-menu-icon"><i data-lucide="${categoryIcon(category)}"></i></span>
          <span>${esc(category)}</span>
          ${item.category === category ? `<i class="shortcut-menu-check" data-lucide="check"></i>` : `<span></span>`}
        </button>
      `).join("") || `<div class="shortcut-menu-empty">暂无分类</div>`}
    </div>
  `;
  showShortcutMenu(menu);
}

// 右键菜单的「复制」子菜单：目标路径、名称。两项并成一项，菜单短一行——窗口拉到最矮时最后一项才不会被截掉。
function renderShortcutCopyMenu(menu, item) {
  if (!menu || !item) return;
  const target = shortcutTarget(item);
  const isSystem = item.sourceType === "system";
  menu.dataset.mode = "copy";
  menu.innerHTML = `
    <div class="shortcut-menu-subhead">
      <button type="button" class="shortcut-menu-back" data-context-action="menu-back" title="返回" aria-label="返回"><i data-lucide="arrow-left"></i></button>
      <span>复制</span>
    </div>
    ${contextMenuButton("copy-path", "copy", "目标路径", { disabled: !target || isSystem, title: isSystem ? "系统命令没有目标路径" : "" })}
    ${contextMenuButton("copy-name", "copy", "名称")}
  `;
  showShortcutMenu(menu);
}

function contextMenuButton(action, icon, label, options = {}) {
  const disabled = options.disabled ? "disabled" : "";
  const danger = options.danger ? " is-danger" : "";
  const title = options.title ? ` title="${esc(options.title)}"` : "";
  // 末尾一栏：箭头图标，或者一小段说明文字（比如这个快捷方式现在的热键）。
  const note = options.note ? `<span class="shortcut-menu-note">${esc(options.note)}</span>` : "";
  const trailing = options.trailingIcon
    ? `<i class="shortcut-menu-trailing" data-lucide="${options.trailingIcon}"></i>`
    : note || "<span></span>";
  return `
    <button type="button" role="menuitem" class="${danger}${note ? " has-note" : ""}" data-context-action="${action}" ${disabled}${title}>
      <span class="shortcut-menu-icon"><i data-lucide="${icon}"></i></span>
      <span>${label}</span>
      ${trailing}
    </button>
  `;
}

function showShortcutMenu(menu) {
  menu.hidden = false;
  menu.dataset.scrollTop = String(app.querySelector(".main-quick")?.scrollTop ?? 0);
  menu.style.visibility = "hidden";
  drawActionIcons();
  const margin = 8;
  const x = Number(menu.dataset.anchorX) || margin;
  const y = Number(menu.dataset.anchorY) || margin;
  // 量尺寸用 offsetWidth / offsetHeight：菜单刚出现时正处在入场动画的 scale(.96) 上，
  // getBoundingClientRect 量出来比真实高度少 4%，贴着窗口底部弹出时最后一项会被挤出窗口。
  const width = menu.offsetWidth;
  const height = menu.offsetHeight;
  menu.style.left = `${Math.max(margin, Math.min(x, window.innerWidth - width - margin))}px`;
  menu.style.top = `${Math.max(margin, Math.min(y, window.innerHeight - height - margin))}px`;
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
    menu.removeAttribute("data-scan-index");
  }
  document.querySelector(".launcher-result.context-open")?.classList.remove("context-open");
}

async function handleKeyDown(event) {
  // 输入法组合期间（选字/确认候选）不触发任何应用快捷键，
  // 否则回车确认中文候选会误启动第一个结果、↑↓选字会误移动选择。
  if (event.isComposing || event.keyCode === 229) return;
  if (homeTheme.previewing) {
    if (event.key === "Escape") {
      event.preventDefault();
      await setView("appearance");
    }
    return;
  }
  if (event.key === "Escape" && !event.defaultPrevented && app.querySelector(".scan-advice:not(:empty)") &&
      !app.querySelector("#shortcutDialog:not([hidden]), #shortcutMenu:not([hidden])")) {
    event.preventDefault();
    closeScanReview();
    return;
  }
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
  // 热键录制框（比如右键菜单的「设置热键…」对话框）：带修饰键的组合键直接录下来，退格清空，
  // 回车交给表单提交，Tab 照常移焦点。这个框里的按键不会被打成文字。
  if (event.target?.matches?.("[data-hotkey-record]")) {
    recordHotkeyField(event);
    return;
  }
  if (event.key === "Enter" && event.target?.id === "scanPath") {
    event.preventDefault();
    document.querySelector("#scanButton")?.click();
    return;
  }
  if (event.target?.id === "pluginSearch" && event.key === "Enter") {
    event.preventDefault();
    const rows = app.querySelectorAll(".ext-list .ext-row");
    if (rows.length === 1) rows[0].querySelector(".ext-open:enabled")?.click();
    else if (!rows.length) app.querySelector(".plugin-empty [data-plugin-scope]")?.click();
    return;
  }
  if (event.target?.id === "settingsSearch") {
    if (event.key === "Escape" && event.target.value) {
      event.preventDefault();
      event.target.value = "";
      filterSettings(event.target);
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      app.querySelector(".settings-group:not([hidden]) .settings-tab:not([hidden])")?.click();
      return;
    }
  }
  if (!event.defaultPrevented && event.ctrlKey && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "f"
      && isSettingsView(state.view) && !event.target?.matches?.("[data-panel-hotkey]")
      && !app.querySelector("#shortcutDialog:not([hidden]), #shortcutMenu:not([hidden])")) {
    const search = app.querySelector(".scan-results-heading:not([hidden]) #scanFilter") || app.querySelector("#pluginSearch, .ext-page input[type=search]") || app.querySelector("#settingsSearch");
    if (search) {
      event.preventDefault();
      search.focus();
      search.select();
      return;
    }
  }
  // 热键输入框：按下的组合键直接录制成 "Ctrl+Alt+G" 格式，回车或失焦提交。
  // 过滤框内 Esc：先清空过滤，再按一次才轮到全局 Esc 语义。
  if (event.key === "Escape" && (event.target?.id === "scanFilter" || event.target?.id === "tableFilter" || event.target?.id === "pluginSearch")) {
    if (event.target.value) {
      event.preventDefault();
      event.target.value = "";
      event.target.dispatchEvent(new Event("input", { bubbles: true }));
    }
    return;
  }
  if (event.target?.matches?.("[data-panel-hotkey]")) {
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
  // 对话框打开时，按键归对话框自己处理。
  if (!document.querySelector("#shortcutDialog")?.hidden) return;
  if (state.view !== "quick") return;

  const target = event.target;
  const isEditable = target?.matches?.("input, textarea, select");
  if ((event.key === "Enter" || event.key === " ") && target?.closest?.("button:not(.launcher-result)")) return;
  const key = String(event.key || "").toLowerCase();
  const settingsKey = event.code === "Comma" || key === "," || key === "，" || key === "i";
  if (event.ctrlKey && !event.altKey && !event.shiftKey && settingsKey && (!isEditable || target?.id === "searchBox")) {
    event.preventDefault();
    await setView("settings");
    return;
  }
  if ((event.ctrlKey && !event.altKey && key === "k") || (key === "/" && !isEditable)) {
    event.preventDefault();
    openSearch();
    return;
  }

  // 帮助浮层：F1 列出全部快捷键；搜索框里已经有内容时，Shift+/（?）也行。
  // 空着的时候 ? 是「找文件」的前缀（? 文件名），要当成搜索词接住。
  if (event.key === "F1" || (event.key === "?" && !isEditable && state.query)) {
    event.preventDefault();
    openHelpDialog();
    return;
  }

  // 输入即搜：焦点不在输入框里时，直接打字就搜索（PowerToys 式），空格/控制键除外。
  // 这里刻意不把焦点挪进搜索框：中文输入法会吞掉输入框里的字母（进候选词），
  // 页面连 keydown 都收不到，英文单词根本打不出来。焦点留在不可编辑区域时按键是原始按键、
  // 不经过输入法；要用中文搜索时点击搜索框或按 Ctrl+K，进入真正的输入框。
  if (!isEditable && !event.ctrlKey && !event.altKey && !event.metaKey && event.key.length === 1 && (event.key !== " " || bufferAllowsSpace(state.query))) {
    event.preventDefault();
    const base = state.bufferOwnsQuery ? state.query : "";
    state.bufferOwnsQuery = true;
    await typeToSearch(base + event.key);
    return;
  }
  // 退格删掉搜索词最后一个字（缓冲模式下光标总在末尾）。
  if (!isEditable && event.key === "Backspace" && state.query) {
    event.preventDefault();
    state.bufferOwnsQuery = true;
    await typeToSearch(state.query.slice(0, -1));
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
    const step = arrows[event.key];
    const last = state.shortcuts.length - 1;
    if (state.activeIndex < 0) {
      state.activeIndex = step > 0 ? 0 : last;
    } else if (vertical) {
      state.activeIndex = adjacentLauncherRow(state.activeIndex, step);
    } else {
      state.activeIndex = Math.min(last, Math.max(0, state.activeIndex + step));
    }
    // 键盘在主导航：透镜离开鼠标所在的那一格，滑到新的选中项上。
    lensFollowsPointer = false;
    updateLauncherSelection(target);
    if (inSearch) focusSearchEnd();
    ensureActiveVisible();
    return;
  }
  // Tab 在搜索框与网格选中项之间往返：键盘流不必伸手碰鼠标。
  if (event.key === "Tab" && (inSearch || target?.classList?.contains("launcher-result"))) {
    const result = document.querySelector(`.launcher-result[data-index="${state.activeIndex}"]`);
    if (!result) return;
    event.preventDefault();
    if (inSearch) result.focus();
    else focusSearchEnd();
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    if (state.query || state.searchOpen) {
      const reload = Boolean(state.query || state.loading);
      state.query = "";
      state.searchOpen = false;
      state.bufferOwnsQuery = false;
      state.activeIndex = -1;
      focusLauncherKeys();
      if (reload) await loadShortcuts({preserveLayout:true,quiet:true});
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
// 只认标题栏的空白处：搜索框里双击是选词，按钮上双击是连点。
function handleTitlebarDoubleClick(event) {
  if (event.target.closest("button, input, select, textarea, .launcher-search")) return;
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
    ["呼出与收起", [
      ...(state.hotkeyEnabled ? PANEL_HOTKEYS.map(([key,label,fallback]) => [state.settings?.settings?.[key] ?? fallback, label]).filter(([value]) => value) : [["已停用", "面板全局快捷键"]]),
      ["Esc", "关闭搜索，再按一次收起面板"],
      ["Ctrl+K 或 /", "把焦点放进搜索框，可以用输入法打中文"],
      ["直接打字", "输入即搜，中文名可以打拼音（wx 找微信）"],
      ["F1", "这份帮助"],
    ]],
    ["搜索框直达", [
      ["!", state.lang === "en-US" ? "Search enabled plugin pages" : "查找已启用的插件页面"],
      ...(toolOn("bookmarks") ? [[state.lang === "en-US" ? "# keyword" : "# 关键词", state.lang === "en-US" ? "Find bookmarks" : "查找浏览器书签"]] : []),
      ...(toolOn("collections") ? [[state.lang === "en-US" ? ": tag" : ": 标签", state.lang === "en-US" ? "Find tagged shortcuts" : "按标签查找快捷方式"]] : []),
      ...(toolOn("audio") ? [[state.lang === "en-US" ? "vol 40" : "音量 40", state.lang === "en-US" ? "Set volume to 40%" : "系统音量调至 40%"]] : []),
      ...(toolOn("calc") ? [["算式 / 单位换算", "直接出结果，回车复制（12*34、100+8%、10km to mi）"]] : []),
      ...(toolOn("web") ? [["网址", "回车用浏览器打开（example.com）"]] : []),
      ...(toolOn("web") ? [["关键字 内容", "直接在某个网站里搜（gh wails）"]] : []),
      ...(toolOn("command") ? [["> 命令", "在命令提示符里运行（> ipconfig /all）"]] : []),
      ...(toolOn("files") ? [["? 文件名", "找文件，回车打开（需要 Everything 在后台运行）"]] : []),
      ...(toolOn("switcher") ? [["@ 关键词", "列出开着的窗口，回车切过去"]] : []),
      ...(toolOn("panels") ? [["整理桌面", "GGDesk 自己的功能也能搜：整理桌面图标、打开桌面格子"]] : []),
    ]],
    ["图标与分类", [
      ["单击图标", "启动"],
      ["右键图标", toolOn("taskbar") ? "管理菜单：管理员运行、固定、任务栏、别名、热键……" : "管理菜单：管理员运行、固定、别名、热键……"],
      ["拖到分类上", "移动分类"],
      ["手动排序下拖拽", "调整顺序"],
      ["拖入 exe / lnk 文件", "直接加进启动页"],
      ["空白处右键", ["添加快捷方式", toolOn("web") && "网页搜索", toolOn("system") && "系统命令"].filter(Boolean).join("、")],
      ["右键分类名", "启动这个分类里的全部程序"],
    ]],
    ["键盘", [
      ["↑ ↓ ← →", "在网格里移动选中项"],
      ["Enter", "启动选中的那一项"],
      ["Ctrl+1..9", "直接启动当前排序的第 1～9 项"],
      ["Ctrl+, 或 Ctrl+I", "打开设置"],
      ["图标上：Delete / F2", "移除（可撤销）/ 重命名"],
      ["图标上：菜单键", "右键菜单"],
      ["双击标题栏", "最大化 / 还原"],
    ]],
  ];
  dialog.innerHTML = `
    <div class="shortcut-dialog-card is-wide is-help" role="dialog" aria-modal="true" aria-labelledby="helpTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="help-circle"></i></span>
        <div>
          <h2 id="helpTitle">快捷键</h2>
          <p>启动页可以全程用键盘操作。</p>
        </div>
      </div>
      <div class="help-groups">
        ${groups.map(([title, items], column) => `
          <section class="help-group help-col-${column % 2 === 0 ? "a" : "b"}">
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

// 从一次按键事件里拼出 "Ctrl+Alt+G" 这样的组合键；只按了修饰键、或者没带修饰键时返回空串。
// 主键优先看 event.code（KeyQ / Digit1 / F5）：按着 Shift 时 event.key 是上档后的符号（"!"、"*"），
// 中文输入法开着时 event.key 干脆是 "Process"，照它录会录出一个后端不认的组合。
function hotkeyComboFromEvent(event) {
  const key = String(event.key || "");
  if (["Control", "Alt", "Shift", "Meta"].includes(key)) return "";
  const mods = [];
  if (event.ctrlKey) mods.push("Ctrl");
  if (event.altKey) mods.push("Alt");
  if (event.shiftKey) mods.push("Shift");
  if (event.metaKey) mods.push("Win");
  if (!mods.length) return "";
  const code = String(event.code || "");
  const byCode = { Space: "Space", Enter: "Enter", NumpadEnter: "Enter", Escape: "Esc", Tab: "Tab" };
  let main = "";
  let match;
  if ((match = /^Key([A-Z])$/.exec(code)) || (match = /^Digit(\d)$/.exec(code))) {
    main = match[1];
  } else if ((match = /^F(\d{1,2})$/.exec(code)) && Number(match[1]) >= 1 && Number(match[1]) <= 24) {
    main = "F" + match[1];
  } else if (byCode[code]) {
    main = byCode[code];
  } else {
    main = key.length === 1 ? key.toUpperCase() : key;
    if (/^(Arrow|Page|Home|End|Insert|Delete|ContextMenu|CapsLock|NumLock|ScrollLock|Pause|Escape)/.test(main)) {
      main = { ArrowUp: "Up", ArrowDown: "Down", ArrowLeft: "Left", ArrowRight: "Right" }[main] || main;
    }
  }
  return [...mods, main].join("+");
}

// 录制热键：修饰键按住 + 主键落下时组装；只按修饰键不改写输入框。
function recordHotkeyKeystroke(event) {
  event.preventDefault();
  const input = event.target;
  if (event.key === "Escape") {
    input.blur();
    return;
  }
  if (event.repeat) return;
  const clear = ["Backspace", "Delete"].includes(event.key);
  const combo = clear ? "" : hotkeyComboFromEvent(event);
  if (!combo && !clear) return;
  input.value = combo || (input.dataset.panelHotkey === "hotkey" ? "Ctrl+Alt+G" : "");
  input.dispatchEvent(new Event("change", { bubbles: true }));
}

// 热键录制框（见 handleKeyDown 里的 data-hotkey-record）：这个框只收组合键。
function recordHotkeyField(event) {
  if (event.key === "Enter" || event.key === "Tab") return;
  if (event.key === "Backspace" || event.key === "Delete") {
    event.preventDefault();
    event.target.value = "";
    return;
  }
  const combo = hotkeyComboFromEvent(event);
  // 只按了修饰键（combo 为空但 key 是修饰键）也不往框里打字。
  if (combo || ["Control", "Alt", "Shift", "Meta"].includes(event.key)) event.preventDefault();
  if (combo) event.target.value = combo;
}

// 录制组合键期间暂停自己的全部热键。不暂停的话，按下一个已经被自己占用的组合键会被系统直接当成全局热键
// 触发（启动那一条快捷方式，或者把窗口藏起来），输入框里什么都录不到，想把一条的热键改给另一条就得先取消再设。
// 只在「窗口有焦点、并且正在录制」时暂停：切到别的程序就恢复，免得呼出 GGDesk 的热键在后台悄悄失灵。
// 后端按租约计时（15 秒），这里每 5 秒续一次；界面意外消失时没人续期，到期后热键自己恢复。
let hotkeyRecordersOpen = 0; // 开着几个录制组合键的对话框
let hotkeyPauseRenewal = null;

function hotkeyRecordingActive() {
  return document.hasFocus() && (hotkeyRecordersOpen > 0 || document.activeElement?.matches?.("[data-panel-hotkey]"));
}

function syncHotkeyPause() {
  if (!hotkeyRecordingActive()) {
    stopHotkeyPause();
    return;
  }
  if (hotkeyPauseRenewal) return;
  PauseHotkeys(true).catch(() => {});
  hotkeyPauseRenewal = setInterval(() => {
    if (!hotkeyRecordingActive()) {
      stopHotkeyPause();
      return;
    }
    PauseHotkeys(true).catch(() => {});
  }, 5000);
}

function stopHotkeyPause() {
  if (!hotkeyPauseRenewal) return;
  clearInterval(hotkeyPauseRenewal);
  hotkeyPauseRenewal = null;
  PauseHotkeys(false).catch(() => {});
}

// 启动前看一眼目标还在不在：文件丢了、应用卸载了，给出「目标已丢失」的引导，
// 而不是让系统报一句看不懂的错、或者资源管理器白弹一个窗口还报「已启动」。
// 查不了（后端出错）就放行，让启动结果自己说话。
async function targetLaunchable(id, item) {
  let check = null;
  try {
    check = await CheckShortcutTarget(id);
  } catch (_) {
    return true;
  }
  if (!check || check.ok) return true;
  // 一句建议占一行：路径有长有短，交给浏览器自动换行会把「移除」这类词从中间拆开。
  await openShortcutDialog({
    title: check.reason === "gone"
      ? "应用入口已不存在"
      : check.reason === "unsupported" ? "系统命令已不再支持" : "目标已丢失",
    message: check.reason === "gone"
      ? `“${item.name}”的应用入口已不存在，应用可能已被卸载或移走。\n可右键该图标选择「从快捷页移除」，\n或到「数据管理 → 检测失效条目」统一清理。`
      : check.reason === "unsupported"
      ? `“${item.name}”这条系统命令这一版已经不再提供（比如是从更新的版本导入的）。\n可右键该图标选择「从快捷页移除」，\n再在空白处右键「添加系统命令」重新挑选。`
      : `“${item.name}”指向的文件不存在（${item.exePath || item.lnkPath || "无路径"}）。\n可右键该图标选择「编辑目标路径」修正，\n或「从快捷页移除」。`,
    confirmLabel: "知道了",
    icon: "alert-triangle",
  });
  return false;
}

// 启动整个分类（分类芯片右键）：按手动排序逐个启动，结果一句话说清；要确认的系统命令后端会跳过。
async function launchCategoryAction(category) {
  if (!category) return;
  try {
    const report = (await LaunchCategory(category)) || {};
    const parts = [];
    if (report.launched) parts.push(`已启动 ${report.launched} 个`);
    if (report.skipped) parts.push(`跳过 ${report.skipped} 个需要确认的系统命令`);
    if (report.failed?.length) parts.push(`${report.failed.length} 个没启动成：${report.failed.join("；")}`);
    state.launchDirty = true;
    showToast(parts.join("；") || "这个分类里没有可启动的条目", report.failed?.length ? "error" : "success");
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

async function runShortcutAction(action, id, value = "", desktopItem = null) {
  const item = desktopItem || state.shortcuts.find((shortcut) => Number(shortcut.id) === id);
  // 搜索框的直达结果（计算结果 / 文件 / 窗口……）不是库里的条目。
  if (action === "launch" && id < 0) {
    await runQuickAction(item);
    return;
  }
  // 直达结果的右键菜单（打开 / 复制 / 定位）。
  if (item?.quick && QUICK_MENU_ACTIONS.includes(action)) {
    await runQuickMenuAction(action, item);
    return;
  }
  if (action === "edit-tags") return openPlugin("ggdesk.collections", id);
  if (action === "customize") return openPlugin("ggdesk.customize", id);
  if (["launch","launch-admin","launch-as-user"].includes(action)) {
    // 同一条目启动中不重复触发（双击/连按、键盘连按都会撞上）。
    if (state.launching.has(id)) return;
    state.launching.add(id);
    try {
      const command = systemCommandFor(item);
      if (item?.sourceType === "system" && !command) {
        showToast(state.lang === "en-US" ? "System action unavailable" : "系统命令不可用，请检查插件是否启用","error");
        return;
      }
      // 关机、重启、清空回收站这类会丢数据的系统命令：先问一句。单击就关机太容易误触。
      // （用热键执行是用户事先设好的，后端直接执行，不经过这里。）
      if (action === "launch" && command?.confirm) {
        const confirmed = await openShortcutDialog({
          title: `${command.name}？`,
          message: command.hint || `确定要${command.name}吗？`,
          confirmLabel: command.name,
          danger: true,
          icon: "alert-triangle",
        });
        if (!confirmed) return;
      }
      // 启动前校验目标：文件丢了、应用卸载了，给出引导而不是让系统报错或悄无声息地失败。
      // 先占住 launching 再等校验，否则等待期间连按回车会叠出第二个对话框。
      if (item && !(await targetLaunchable(id, item))) return;
      paintLaunching(id, true);
      let cancelled = false;
      try {
        if (action === "launch") {
          await LaunchShortcut(id);
        } else if (action === "launch-as-user") {
          await withNativeDialog(() => api("LaunchShortcutAsUser",id));
        } else {
          // UAC 提示会抢走窗口焦点，期间不能触发「失焦自动隐藏」。
          await withNativeDialog(() => LaunchShortcutAsAdmin(id));
        }
      } catch (error) {
        // 用户在 UAC 里点了「否」：不是故障，用普通提示带过，后端也不会计入启动次数。
        const text = readableError(error);
        if (!text.startsWith("已取消")) throw error;
        cancelled = true;
        showToast(text);
      }
      if (!cancelled) {
        await shortcutLaunched(item);
        // 报名字让连续启动不同应用时能分清是哪一个。
        const verb = action === "launch" ? (command ? "已执行" : "已启动") : action === "launch-as-user" ? "已请求以其他用户启动" : "已请求管理员启动";
        showToast(`${verb}“${item?.name || "应用"}”`);
      }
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
  } else if (action === "copy-name") {
    if (!item?.name) throw new Error("没有可复制的名称");
    const copied = await ClipboardSetText(item.name);
    if (!copied) throw new Error("写入剪贴板失败");
    showToast("名称已复制");
  } else if (action === "pin") {
    const next = !item?.pinned;
    await SetShortcutPinned(id, next);
    await loadShortcuts({ anchorId: id });
    showToast(next ? "已固定到最前" : "已取消固定");
  } else if (action === "move") {
    await UpdateShortcutCategory(id, value);
    await Promise.all([loadCategories(), loadOverview()]);
    await loadShortcuts({ anchorId: id });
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
    await loadShortcuts({ anchorId: id });
    showToast("名称已更新");
  } else if (action === "edit-target") {
    const nextTarget = await openShortcutDialog({
      title: "编辑目标路径",
      message: "修改快捷方式实际启动的目标；支持程序、文件夹、.lnk 与 http(s) 网址。",
      value: shortcutTarget(item),
      confirmLabel: "下一步",
      icon: "file-output",
      browse: true,
      maxlength: 1024,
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
    await loadWebSearches();
    await loadShortcuts({ anchorId: id });
    showToast("目标已更新");
  } else if (action === "alias") {
    // 搜索别名：名称之外再认几个词（wx / weixin / 微信 都能找到「微信」），同样支持拼音首字母。
    // 网址里带 {q} 的网页快捷方式，别名同时是它的搜索关键字。
    const keywordHint = item?.sourceType === "url" && SEARCH_PLACEHOLDER.test(shortcutTarget(item))
      ? "这条网址带着 {q}：别名就是它的搜索关键字，搜索框里输入「别名 要搜的内容」就直接在这个网站里搜。"
      : "";
    const nextAliases = await openShortcutDialog({
      title: "设置别名",
      message: `搜索时除了名称，还会按这些词找“${item?.name || "快捷方式"}”。用空格、逗号或分号隔开；支持拼音和首字母。留空保存即清除。${keywordHint}`,
      value: item?.aliases || "",
      confirmLabel: "保存",
      icon: "tag",
    });
    if (nextAliases === null) return;
    const cleanAliases = String(nextAliases).trim();
    if (cleanAliases === String(item?.aliases || "").trim()) return;
    await UpdateShortcutAliases(id, cleanAliases);
    await loadWebSearches();
    await loadShortcuts({ anchorId: id });
    showToast(cleanAliases ? "别名已更新" : "别名已清除");
  } else if (action === "add-web") {
    await openWebSearchDialog();
  } else if (action === "add-system") {
    await addSystemCommandsAction();
  } else if (action === "hotkey") {
    // 对话框开着期间自己的热键暂停（见 syncHotkeyPause），关掉就恢复。
    hotkeyRecordersOpen += 1;
    syncHotkeyPause();
    let nextHotkey = null;
    try {
      nextHotkey = await openShortcutDialog({
        title: "设置热键",
        message: `在任何程序里按下这个组合键就直接启动“${item?.name || "应用"}”。直接按下组合键录制（要带 Ctrl / Alt / Shift / Win），留空保存即取消热键。`,
        value: item?.hotkey || "",
        confirmLabel: "保存",
        icon: "keyboard",
        recordHotkey: true,
        maxlength: 40,
      });
    } finally {
      hotkeyRecordersOpen = Math.max(0, hotkeyRecordersOpen - 1);
      syncHotkeyPause();
    }
    if (nextHotkey === null) return;
    const cleanHotkey = String(nextHotkey).trim();
    if (cleanHotkey === String(item?.hotkey || "").trim()) return;
    await SetShortcutHotkey(id, cleanHotkey);
    await loadShortcuts({ anchorId: id });
    showToast(cleanHotkey ? `热键已设为 ${cleanHotkey}` : "已取消热键");
  } else if (action === "taskbar-pin") {
    // 固定到任务栏 / 从任务栏取消固定。后端会把它现在固定了没有报回来，照着反过来做。
    const before = await GetTaskbarPinState(id);
    if (!before.canPin) {
      showToast(before.reason || "这个快捷方式不能固定到任务栏", "error");
      return;
    }
    const after = await SetTaskbarPinned(id, !before.pinned);
    showToast(after.pinned ? "已固定到任务栏" : "已从任务栏取消固定");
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
  // 不在这里重排：图标在鼠标下方挪位，会让连点的第二下落到别的应用上。
  // 「最近使用」的顺序等窗口重新获得焦点或被热键唤出时再补上。
  state.launchDirty = true;
  renderLauncherResults();
  // 启动完通常是一次新的搜索：下一个字母替换旧搜索词。
  state.bufferOwnsQuery = false;
  focusLauncherKeys();
}

// 启动过应用后，窗口回到前台时静默刷新列表（不闪加载骨架），让「最近使用」分区跟上。
async function refreshAfterLaunch() {
  if (!state.launchDirty) return;
  state.launchDirty = false;
  try {
    await Promise.all([loadShortcuts({ preserveLayout: true, quiet: true }), loadCategories()]);
  } catch (error) {
    reportFrontendError(error);
  }
}

// 原生对话框（文件选择 / 另存为 / UAC 提示）会抢走窗口焦点，期间挂起「失焦自动隐藏」。
async function withNativeDialog(task) {
  state.nativeDialogOpen = true;
  try {
    return await task();
  } finally {
    state.nativeDialogOpen = false;
  }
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

function openShortcutDialog({ title, message = "", value = null, fields = null, confirmLabel = "确定", danger = false, icon = "alert-triangle", browse = false, maxlength = 120, recordHotkey = false, desktopPreview = null }) {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return Promise.resolve(null);
  const hasInput = value !== null || Array.isArray(fields);
  const previousFocus = document.activeElement;
  // 「浏览…」按钮：data-dialog-browse 记着它要回填哪个字段（空串 = 单输入框）。
  const browseButton = (key) => `<button type="button" class="ghost compact dialog-browse" data-dialog-browse="${esc(key)}"><i data-lucide="folder-open"></i><span>浏览…</span></button>`;
  // recordHotkey：这个输入框录制组合键（按键由 handleKeyDown 接管，见 data-hotkey-record）。
  const hotkeyAttrs = recordHotkey ? " data-hotkey-record placeholder=\"按下组合键，例如 Ctrl+Alt+Q\"" : "";
  // novalidate：必填项留空时不弹浏览器的原生气泡（系统样式，和玻璃不搭），改为就地标红并提示，见 onSubmit。
  dialog.innerHTML = `
    <form class="shortcut-dialog-card ${desktopPreview ? "is-wide migration-preview" : ""}" role="dialog" aria-modal="true" aria-labelledby="shortcutDialogTitle" novalidate>
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon ${danger ? "is-danger" : ""}"><i data-lucide="${icon}"></i></span>
        <div>
          <h2 id="shortcutDialogTitle">${esc(title)}</h2>
          ${message ? `<p>${esc(message)}</p>` : ""}
        </div>
      </div>
      ${hasInput && !Array.isArray(fields) ? `<span class="dialog-field-row"><input id="shortcutDialogInput" value="${esc(value)}" maxlength="${Number(maxlength) || 120}" autocomplete="off"${recordHotkey ? "" : " required"} aria-label="${recordHotkey ? "热键" : "快捷方式名称"}"${hotkeyAttrs}>${browse ? browseButton("") : ""}</span>` : ""}
      ${desktopPreview ? desktopPreviewMarkup(desktopPreview) : ""}
      ${Array.isArray(fields) ? fields.map((field) => `
        <label class="dialog-field">${esc(field.label)}
          <span class="dialog-field-row">
            <input data-dialog-field="${esc(field.key)}" value="${esc(field.value)}" maxlength="${Number(field.maxlength) || 1024}" autocomplete="off" spellcheck="false" aria-label="${esc(field.label)}" ${field.required ? "required" : ""}>
            ${field.browse ? browseButton(field.key) : ""}
          </span>
          ${field.hint ? `<small class="field-hint">${esc(field.hint)}</small>` : ""}
        </label>`).join("") : ""}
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
    const stopPreview = desktopPreview ? observeDesktopPreview(dialog, desktopPreview.entries) : null;
    const keepVisible = dialog.querySelector("#migrationKeepVisible");
    keepVisible?.addEventListener("change", () => {
      dialog.querySelector('button[type="submit"]').textContent = keepVisible.checked
        ? (desktopPreview.wasHidden ? "迁移并显示" : "迁移并保留显示")
        : confirmLabel;
    });
    const finish = (result) => {
      stopPreview?.();
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      dialog.removeEventListener("submit", onSubmit);
      dialog.removeEventListener("input", clearFieldError);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      resolve(result);
    };
    // 必填项留空：就地标红、给一句提示，对话框不关、焦点回到那一栏。
    const fieldError = document.createElement("small");
    fieldError.className = "field-hint field-error";
    fieldError.textContent = "请填写此字段。";
    const markMissingField = (input) => {
      input.setAttribute("aria-invalid", "true");
      fieldError.remove();
      // 有字段标签就挂在标签里（和原有的字段说明排在一起），单输入框则紧跟在输入行后面。
      const holder = input.closest(".dialog-field");
      if (holder) holder.append(fieldError);
      else input.closest(".dialog-field-row")?.after(fieldError);
      input.focus();
    };
    const clearFieldError = () => {
      dialog.querySelectorAll('[aria-invalid="true"]').forEach((element) => element.removeAttribute("aria-invalid"));
      fieldError.remove();
    };
    const onClick = (event) => {
      event.stopPropagation();
      const browseTarget = event.target.closest("[data-dialog-browse]");
      if (browseTarget) {
        browseForDialog(dialog, browseTarget.dataset.dialogBrowse);
        return;
      }
      if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish(null);
    };
    const onSubmit = (event) => {
      event.preventDefault();
      event.stopPropagation();
      const missing = [...dialog.querySelectorAll("input[required]")].find((element) => !element.value.trim());
      if (missing) {
        fieldError.textContent = "请填写此字段。";
        markMissingField(missing);
        return;
      }
      const invalidColor = dialog.querySelector('[data-dialog-field="tint"]:invalid');
      if (invalidColor) {
        fieldError.textContent = state.lang === "en-US" ? "Enter a six-digit color, e.g. #B8DDF5." : "请输入六位颜色值，例如 #B8DDF5。";
        markMissingField(invalidColor);
        return;
      }
      if (Array.isArray(fields)) {
        const values = {};
        dialog.querySelectorAll("[data-dialog-field]").forEach((element) => {
          values[element.dataset.dialogField] = element.value;
        });
        finish(values);
        return;
      }
      if (keepVisible) return finish({visible:keepVisible.checked});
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
    dialog.addEventListener("input", clearFieldError);
    document.addEventListener("keydown", onKeyDown, true);
    // 焦点落点：单输入框 → 它；多字段 → 第一个必填字段；纯确认框 → 取消（安全默认）。
    const firstField = dialog.querySelector("[data-dialog-field][required]") || dialog.querySelector("[data-dialog-field]");
    if (input) {
      input.focus();
      input.select();
    } else if (firstField) {
      firstField.focus();
    } else {
      dialog.querySelector("[data-dialog-cancel]")?.focus();
    }
  });
}

// 对话框里的「浏览…」：弹系统文件选择框，把选中的路径填回对应输入框。
async function browseForDialog(dialog, key) {
  let picked = "";
  try {
    picked = await withNativeDialog(() => PickShortcutFile());
  } catch (error) {
    showToast(readableError(error), "error");
    return;
  }
  // 选择框开着的时候对话框可能已被关闭。
  if (!picked || !dialog.isConnected || dialog.hidden) return;
  const input = key
    ? dialog.querySelector(`[data-dialog-field="${CSS.escape(key)}"]`)
    : dialog.querySelector("#shortcutDialogInput");
  if (!input) return;
  input.value = picked;
  input.focus();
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
      // ↑↓ 在候选间移动，Enter 落在聚焦按钮上原生触发。
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        const items = [...dialog.querySelectorAll(".candidate-item")];
        if (items.length) {
          event.preventDefault();
          const index = items.indexOf(document.activeElement);
          const next = event.key === "ArrowDown"
            ? Math.min(items.length - 1, index + 1)
            : Math.max(0, index <= 0 ? 0 : index - 1);
          items[next].focus();
        }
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
  try {
    const candidate = await ScanCandidate(item.name,chosen);
    if (state.scanResults[index] !== item || state.busy || state.scanWriting) return;
    item.exePath = chosen;
    item.selectedExes = [chosen];
    item.candidateEdited = true;
    item.status = candidate.status;
    if (candidate.status === "已存在" || !item.categoryEdited) {
      item.category = candidate.category;
      item.categoryEdited = false;
    }
    item.selected = savedRule(item.status === "新增" ? "default_check_new" : "default_check_existing");
    item.selectionEdited = false;
    persistScanSession();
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
    ["目标", systemCommandFor(item) ? "" : shortcutTarget(item), systemCommandFor(item) ? "" : shortcutTarget(item)],
    ["参数", systemCommandFor(item) ? "" : item.args, systemCommandFor(item) ? "" : item.args],
    ["别名", item.aliases, item.aliases],
    ["分类", item.category || "默认", item.category || "默认"],
    ["热键", item.hotkey, item.hotkey],
    ["来源", sourceLabel(item.sourceType), sourceLabel(item.sourceType)],
    ["启动次数", `${item.runCount} 次`, ""],
    ["最后启动", item.lastRunAt || "从未启动", ""],
    ["添加时间", item.addedAt || "—", ""],
    ["数据库 ID", String(item.id), ""],
  ];
  const command = systemCommandFor(item);
  dialog.innerHTML = `
    <div class="shortcut-dialog-card" role="dialog" aria-modal="true" aria-labelledby="propertiesTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="info"></i></span>
        <div>
          <h2 id="propertiesTitle">属性</h2>
          <p>${esc(item.name)}</p>
          ${command?.hint ? `<p>${esc(command.hint)}</p>` : ""}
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
    if (event.target === dialog || event.target?.closest?.("[data-dialog-cancel]")) {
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

// ---------- 添加网页搜索 ----------

// 常用网站的搜索模板：[关键字, 名称, 网址]。关键字只是个起点，和已有的撞了可以改。
const WEB_SEARCH_PRESETS = [
  ["bing", "必应", "https://www.bing.com/search?q={q}"],
  ["baidu", "百度", "https://www.baidu.com/s?wd={q}"],
  ["g", "Google", "https://www.google.com/search?q={q}"],
  ["ddg", "DuckDuckGo", "https://duckduckgo.com/?q={q}"],
  ["gh", "GitHub", "https://github.com/search?q={q}"],
  ["yt", "YouTube", "https://www.youtube.com/results?search_query={q}"],
  ["bili", "哔哩哔哩", "https://search.bilibili.com/all?keyword={q}"],
  ["zh", "知乎", "https://www.zhihu.com/search?type=content&q={q}"],
  ["tb", "淘宝", "https://s.taobao.com/search?q={q}"],
  ["jd", "京东", "https://search.jd.com/Search?keyword={q}"],
  ["wiki", "维基百科", "https://zh.wikipedia.org/w/index.php?search={q}"],
  ["mdn", "MDN", "https://developer.mozilla.org/zh-CN/search?q={q}"],
  ["so", "Stack Overflow", "https://stackoverflow.com/search?q={q}"],
  ["npm", "npm", "https://www.npmjs.com/search?q={q}"],
];

// openWebSearchDialog 「添加网页搜索」：加一条网址带 {q} 的网页快捷方式，别名就是它的关键字。
// 常用网站点一下就填好三栏，也可以自己填。取消时什么都不做。
async function openWebSearchDialog() {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return;
  const previousFocus = document.activeElement;
  dialog.innerHTML = `
    <form class="shortcut-dialog-card is-wide" role="dialog" aria-modal="true" aria-labelledby="webSearchTitle" novalidate>
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="globe"></i></span>
        <div>
          <h2 id="webSearchTitle">添加网页搜索</h2>
          <p>加好之后，在搜索框里输入「关键字 要搜的内容」就直接去那个网站搜，比如 gh wails。它就是一条网页快捷方式：别名是关键字，网址里的 {q} 是搜索内容的位置。</p>
        </div>
      </div>
      <div class="preset-chips" role="group" aria-label="常用网站">
        ${WEB_SEARCH_PRESETS.map((preset, index) => `<button type="button" class="preset-chip" data-preset="${index}">${esc(preset[1])}</button>`).join("")}
      </div>
      <label class="dialog-field">名称
        <span class="dialog-field-row"><input data-dialog-field="name" maxlength="120" autocomplete="off" spellcheck="false" aria-label="名称" placeholder="留空则用关键字"></span>
      </label>
      <label class="dialog-field">关键字
        <span class="dialog-field-row"><input data-dialog-field="keyword" maxlength="40" autocomplete="off" spellcheck="false" aria-label="关键字" required></span>
        <small class="field-hint">一个词，中间不能有空格。搜索框里输入「关键字 内容」就会在这个网站里搜索。</small>
      </label>
      <label class="dialog-field">搜索网址
        <span class="dialog-field-row"><input data-dialog-field="url" maxlength="2000" autocomplete="off" spellcheck="false" aria-label="搜索网址" required placeholder="https://www.bing.com/search?q={q}"></span>
        <small class="field-hint">用 {q} 标出搜索内容放哪儿。不知道怎么写：在那个网站搜一个词，把地址栏里搜索词的位置换成 {q}。</small>
      </label>
      <div class="shortcut-dialog-actions">
        <button type="button" class="ghost" data-dialog-cancel>取消</button>
        <button type="submit" class="primary"><i data-lucide="plus"></i><span>添加</span></button>
      </div>
    </form>
  `;
  dialog.hidden = false;
  drawActionIcons();
  const field = (key) => dialog.querySelector(`[data-dialog-field="${key}"]`);
  const addButton = dialog.querySelector("button[type=submit]");
  const clearErrors = () => {
    dialog.querySelectorAll('[aria-invalid="true"]').forEach((element) => element.removeAttribute("aria-invalid"));
    dialog.querySelectorAll(".field-error").forEach((element) => element.remove());
  };
  const showError = (input, message) => {
    clearErrors();
    const error = document.createElement("small");
    error.className = "field-hint field-error";
    error.textContent = message;
    input.closest(".dialog-field")?.append(error);
    input.setAttribute("aria-invalid", "true");
    input.focus();
  };

  return new Promise((resolve) => {
    const finish = () => {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      dialog.removeEventListener("input", clearErrors);
      dialog.removeEventListener("submit", onSubmit);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      resolve();
    };
    const onClick = (event) => {
      event.stopPropagation();
      const chip = event.target.closest("[data-preset]");
      if (chip) {
        const preset = WEB_SEARCH_PRESETS[Number(chip.dataset.preset)];
        if (!preset) return;
        field("name").value = preset[1];
        field("keyword").value = preset[0];
        field("url").value = preset[2];
        dialog.querySelectorAll("[data-preset]").forEach((item) => item.classList.toggle("active", item === chip));
        clearErrors();
        return;
      }
      if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish();
    };
    const onSubmit = async (event) => {
      event.preventDefault();
      event.stopPropagation();
      clearErrors();
      const name = field("name").value.trim();
      const keyword = field("keyword").value.trim();
      const url = field("url").value.trim();
      if (!keyword) return showError(field("keyword"), "请填写关键字。");
      if (!url) return showError(field("url"), "请填写搜索网址。");
      if (!/^https?:\/\//i.test(url)) return showError(field("url"), "网址要以 http:// 或 https:// 开头。");
      if (!SEARCH_PLACEHOLDER.test(url)) return showError(field("url"), "网址里要用 {q} 标出搜索内容的位置。");
      addButton.disabled = true;
      try {
        const created = await AddWebSearch(name, keyword, url);
        finish();
        await refreshAll();
        showToast(`已添加“${created.name}”：输入「${keyword.toLowerCase()} 内容」就在这个网站里搜索`);
      } catch (error) {
        addButton.disabled = false;
        showToast(readableError(error), "error");
      }
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        finish();
        return;
      }
      trapDialogFocus(dialog, event);
    };
    dialog.addEventListener("click", onClick);
    dialog.addEventListener("input", clearErrors);
    dialog.addEventListener("submit", onSubmit);
    document.addEventListener("keydown", onKeyDown, true);
    field("keyword").focus();
  });
}

// ---------- 手动添加快捷方式 ----------

async function openManualAddDialog() {
  // 单对话框双字段：名称可留空（自动取文件名），少一步来回。
  const values = await openShortcutDialog({
    title: "添加快捷方式",
    message: "程序、文件夹、.lnk 和 http(s) 网址都能加；名称留空则自动取文件名。关机、设置页这类系统命令在空白处右键「添加系统命令」。",
    fields: [
      { key: "name", label: "名称", value: "", maxlength: 120 },
      { key: "target", label: "目标（程序 / 文件夹 / 网址）", value: "", browse: true, required: true, hint: "可以点「浏览…」选择文件，网址直接粘贴。" },
    ],
    confirmLabel: "添加",
    icon: "plus",
  });
  if (values === null) return;
  const cleanTarget = String(values.target || "").trim();
  if (!cleanTarget) return showToast("目标不能为空", "error");
  try {
    const created = await AddManualShortcut(String(values.name || "").trim(), cleanTarget, "");
    await refreshAll();
    showToast(`已添加“${created.name}”到「${created.category}」`);
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

// ---------- 添加系统命令 ----------

// 右键空白处 / 空状态的「添加系统命令」：从系统命令库（后端定义）里勾选要加的。
async function addSystemCommandsAction() {
  const ids = await openSystemCommandDialog();
  if (!ids?.length) return;
  try {
    const added = await AddSystemCommands(ids);
    await refreshAll();
    showToast(added ? `已添加 ${added} 个系统命令到「系统工具」` : "勾选的系统命令都已经在快捷页里");
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

// 「添加系统命令」对话框：按分组列出全部系统命令，带图标和一句说明；已经在快捷页里的置灰不可勾。
// 顶部一个筛选框，按名称 / 关键字过滤。返回勾选的 ID 列表，取消返回 null。
function openSystemCommandDialog() {
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return Promise.resolve(null);
  const library = state.systemCommands;
  const previousFocus = document.activeElement;
  const alreadyAdded = new Set(
    state.shortcuts
      .filter((item) => item.sourceType === "system")
      .map((item) => systemCommandFor(item)?.id)
      .filter(Boolean)
  );
  const groups = [...new Set(library.map((command) => command.group))];
  const picked = new Set();
  // 扫描开始菜单时已经扫进来一批同名的普通快捷方式（任务管理器、设置、注册表编辑器……）。
  // 系统命令版仍然可以加（目标更稳、带别名），但标出来，免得不知不觉加出两个同名磁贴。
  const existingNames = new Set(
    state.shortcuts
      .filter((item) => item.sourceType !== "system")
      .map((item) => String(item.name || "").trim().toLowerCase())
  );

  dialog.innerHTML = `
    <div class="shortcut-dialog-card is-wide" role="dialog" aria-modal="true" aria-labelledby="systemCommandTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="settings"></i></span>
        <div>
          <h2 id="systemCommandTitle">添加系统命令</h2>
          <p>关机、锁屏、任务管理器、各种系统工具和设置页。加进来之后能搜索、设热键、拖到任意分类。</p>
        </div>
      </div>
      <input id="systemCommandFilter" class="syscmd-filter" placeholder="筛选：名称或关键字，比如 关机 / shutdown" autocomplete="off" spellcheck="false" aria-label="筛选系统命令">
      <div class="syscmd-list" id="systemCommandList"></div>
      <div class="shortcut-dialog-actions">
        <button type="button" class="ghost" data-dialog-cancel>取消</button>
        <button type="button" class="primary" id="systemCommandAdd" disabled><i data-lucide="plus"></i><span>添加</span></button>
      </div>
    </div>
  `;
  dialog.hidden = false;
  drawActionIcons();
  const list = dialog.querySelector("#systemCommandList");
  const filterInput = dialog.querySelector("#systemCommandFilter");
  const addButton = dialog.querySelector("#systemCommandAdd");

  const syncAddButton = () => {
    const count = picked.size;
    addButton.disabled = count === 0;
    addButton.querySelector("span").textContent = count ? `添加（${count}）` : "添加";
  };
  const rowMarkup = (command) => {
    const added = alreadyAdded.has(command.id);
    const duplicate = !added && existingNames.has(String(command.name || "").trim().toLowerCase());
    const note = added
      ? `<span class="syscmd-added">已添加</span>`
      : duplicate
        ? `<span class="syscmd-duplicate" title="快捷页里已有一项叫这个名字">已有同名项</span>`
        : "";
    return `
      <label class="syscmd-item ${added ? "is-added" : ""}" title="${esc(command.hint || command.name)}">
        <input type="checkbox" class="syscmd-check" value="${esc(command.id)}" ${added ? "disabled" : ""} aria-label="${esc(command.name)}">
        <span class="syscmd-icon">${appIcon(command.name, "系统工具", "")}</span>
        <span class="syscmd-copy"><strong>${esc(command.name)}</strong>${command.hint ? `<span>${esc(command.hint)}</span>` : ""}</span>
        ${note}
      </label>
    `;
  };
  const renderList = () => {
    const keyword = filterInput.value.trim().toLowerCase();
    const sections = groups.map((group) => {
      const commands = library.filter((command) => command.group === group
        && (!keyword || `${command.name} ${command.id} ${command.aliases || ""}`.toLowerCase().includes(keyword)));
      return commands.length ? `<section class="syscmd-group"><h3>${esc(group)}</h3>${commands.map(rowMarkup).join("")}</section>` : "";
    }).join("");
    list.innerHTML = sections || `<div class="syscmd-empty">没有匹配的系统命令</div>`;
    list.querySelectorAll(".syscmd-check").forEach((box) => { box.checked = picked.has(box.value); });
    paintSystemCommandIcons(list);
  };

  return new Promise((resolve) => {
    const finish = (result) => {
      dialog.hidden = true;
      dialog.innerHTML = "";
      dialog.removeEventListener("click", onClick);
      dialog.removeEventListener("change", onChange);
      dialog.removeEventListener("input", onInput);
      document.removeEventListener("keydown", onKeyDown, true);
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      resolve(result);
    };
    const onClick = (event) => {
      event.stopPropagation();
      if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish(null);
    };
    const onChange = (event) => {
      const box = event.target.closest(".syscmd-check");
      if (!box) return;
      if (box.checked) picked.add(box.value);
      else picked.delete(box.value);
      syncAddButton();
    };
    const onInput = (event) => {
      if (event.target === filterInput) renderList();
    };
    const onSubmit = () => {
      if (picked.size) finish([...picked]);
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        finish(null);
        return;
      }
      // 筛选框里回车：有勾选就添加（和其余对话框的回车提交一致）。
      if (event.key === "Enter" && event.target === filterInput) {
        event.preventDefault();
        onSubmit();
        return;
      }
      trapDialogFocus(dialog, event);
    };
    // 「添加」按钮：点击事件走 dialog 的 onClick，单独接在按钮上。
    addButton.addEventListener("click", (event) => {
      event.stopPropagation();
      onSubmit();
    });
    dialog.addEventListener("click", onClick);
    dialog.addEventListener("change", onChange);
    dialog.addEventListener("input", onInput);
    document.addEventListener("keydown", onKeyDown, true);
    renderList();
    filterInput.focus();
  });
}

// 系统命令的图标走和快捷方式同一条提取管线（GetIconBase64，按 sys:<id> 取、带缓存）。
function paintSystemCommandIcons(scope) {
  if (typeof GetIconBase64 !== "function") return;
  scope.querySelectorAll(".syscmd-icon .app-icon").forEach((slot) => {
    const id = slot.closest(".syscmd-item")?.querySelector(".syscmd-check")?.value || "";
    const command = state.systemCommandsById[id];
    if (!command) return;
    GetIconBase64(`sys:${command.id}`, "", "system", command.name).then((icon) => {
      if (!icon || !slot.isConnected) return;
      slot.classList.add("native-icon");
      slot.innerHTML = `<img class="app-icon-img" src="${esc(icon)}" alt="" decoding="async">`;
    }).catch(() => {});
  });
}

function syncScanSources() {
  const start = document.querySelector("#scanButton");
  const hasDirectory = Boolean(state.scanPath?.trim());
  const hasSource = hasDirectory || state.includeStartMenu || state.includeUWP || state.includeDesktop;
  if (start) {
    start.disabled = !hasSource || state.scanWriting || Boolean(state.desktopOperation);
    start.title = hasSource ? "" : "请先选择扫描来源或目录";
  }
  const clear = document.querySelector("#clearScanPath");
  if (clear) clear.hidden = !hasDirectory;
  const links = document.querySelector("#scanLinks");
  if (links) links.disabled = !hasDirectory || state.busy || state.scanWriting;
  for (const field of document.querySelectorAll(".scan-sources :is(input,button):not(#scanLinks), #outputSectionBody :is(input,button)")) {
    field.disabled = state.busy || state.scanWriting;
  }
  const note = document.querySelector("#scanSummary");
  if (note) {
    note.textContent = hasSource ? state.scanSummary : "未选择来源";
    note.title = note.textContent;
  }
}

function resetScanFilter() {
  state.scanFilter = "";
  state.scanStatus = "all";
  state.scanSource = "";
  state.scanPage = 1;
  const search = document.querySelector("#scanFilter");
  if (search) search.value = "";
}

async function runScan() {
  if (state.busy || state.scanWriting || state.desktopOperation) return;
  const scanPath = (state.scanPath || "").trim().replace(/^"|"$/g, "");
  if (!scanPath && !state.includeStartMenu && !state.includeUWP && !state.includeDesktop) {
    return showToast("请选择扫描来源或添加目录", "error");
  }
  clearTimeout(scanSaveTimer);
  const previous = {
    scanResults:state.scanResults, scanPage:state.scanPage, scanStatus:state.scanStatus,
    scanFilter:state.scanFilter, scanSource:state.scanSource, scanFinished:state.scanFinished,
    scanSummary:state.scanSummary,
  };
  const requestId = String(Date.now());
  state.scanRequest = requestId;
  state.busy = true;
  state.scanStopping = false;
  state.scanProgress = null;
  state.scanSummary = "";
  state.scanResults = [];
  state.scanPath = scanPath;
  resetScanFilter();
  render();
  try {
    const candidates = previous.scanResults.filter(row=>row.candidateEdited);
    const {items:rows,progress} = await ScanProgramsReport({
      requestId, customPath:scanPath, includeStartMenu:state.includeStartMenu,
      includeUWP:state.includeUWP, includeDesktop:state.includeDesktop, includeLinks:state.includeLinks,
      preferredExes:Object.fromEntries(candidates.map(row=>[row.rootPath,row.exePath])),
      limit:0,
    });
    const stopped = progress.cancelled;
    if (stopped && !rows?.length && previous.scanResults.length) {
      Object.assign(state, previous);
      showToast("已停止，保留上次结果");
      return;
    }
    state.scanResults = reconcileScan(previous.scanResults, rows || []);
    state.scanFinished = true;
    const summary = [stopped ? "已停止" : "扫描完成", `发现 ${state.scanResults.length} 项`];
    if (progress?.merged) summary.push(`合并 ${progress.merged} 项`);
    if (progress?.skipped) summary.push(`跳过 ${progress.skipped} 项`);
    if (progress?.warning) summary.push(progress.warning);
    state.scanSummary = summary.join(" · ");
    if (state.settings?.settings?.last_scan_path !== scanPath) {
      persistSetting("last_scan_path",scanPath).catch(error => showToast(readableError(error),"error"));
    }
    if (state.view !== "scan") showToast(state.scanSummary);
  } catch (error) {
    Object.assign(state, previous);
    showToast(readableError(error), "error");
  } finally {
    clearTimeout(scanResultsTimer);
    scanResultsTimer = null;
    state.busy = false;
    state.scanStopping = false;
    state.scanProgress = null;
    state.scanRequest = "";
    persistScanSession(true);
    if (state.view === "scan") render();
  }
}

function handleScanProgress(progress) {
  if (!state.busy || progress?.requestId !== state.scanRequest) return;
  state.scanProgress = progress;
  paintScanProgress();
}

let scanResultsTimer = null;

function handleScanResults(batch) {
  if (!state.busy || batch?.requestId !== state.scanRequest || !Array.isArray(batch.items)) return;
  for (const item of batch.items) state.scanResults.push(item);
  if (scanResultsTimer || state.view !== "scan") return;
  scanResultsTimer = setTimeout(() => {
    scanResultsTimer = null;
    renderScanResults();
  }, 140);
}

function closeScanReview() {
  const slot = app.querySelector(".scan-advice");
  if (!slot) return;
  extensions.stop();
  slot.replaceChildren();
  slot.removeAttribute("aria-busy");
  syncScanToolbar();
}

async function reviewSelectedScan() {
  const slot = app.querySelector(".scan-advice");
  if (!slot || !toolOn("ai") || state.busy || state.scanWriting || state.desktopOperation) return;
  if (slot.childNodes.length || slot.hasAttribute("aria-busy")) return closeScanReview();
  const batch = state.scanResults;
  const items = scanScope(batch,state).selected;
  if (!items.length) return;
  const signature = item => JSON.stringify([item.name,item.exePath,item.lnkPath]);
  const keys = items.map(signature);
  const onExclude = indices => {
    if (!slot.isConnected || state.scanResults !== batch || state.busy || state.scanWriting || state.desktopOperation || !toolOn("ai")) return false;
    const active = new Set(scanScope(batch,state).selected);
    if (!indices.every(i => active.has(items[i]) && signature(items[i]) === keys[i])) return false;
    for (const i of indices) {
      items[i].selected = false;
      items[i].selectionEdited = true;
    }
    persistScanSession(true);
    renderScanResults();
    return true;
  };
  slot.setAttribute("aria-busy","true");
  syncScanToolbar();
  const entry = state.plugins?.find(p=>p.info.id==="ggdesk.ai");
  await extensions.mount(slot, entry, "", {items,onExclude});
  if (slot.isConnected) syncScanToolbar();
}

function renderScanResults({resetScroll = false} = {}) {
  const body = document.querySelector("#scanResultsBody");
  if (!body) return;
  const list = body.querySelector(".scan-list");
  const top = resetScroll ? 0 : list?.scrollTop || 0;
  const scope = scanScope(state.scanResults,state);
  state.scanPage = scope.page;
  body.innerHTML = scanTable(scope);
  body.querySelector(".scan-list").scrollTop = top;
  syncScanToolbar(scope);
  drawActionIcons();
  scheduleScanIcons();
}

function syncScanSelection(checkbox) {
  const item = state.scanResults[Number(checkbox.dataset.scanIndex)];
  if (!item || state.busy || state.scanWriting) return;
  item.selected = checkbox.checked;
  item.selectionEdited = true;
  checkbox.closest(".scan-result-item")?.classList.toggle("is-selected", item.selected);
  if (state.scanStatus === "selected") renderScanResults();
  else syncScanToolbar();
  persistScanSession();
}

function syncScanToolbar(scope = scanScope(state.scanResults,state)) {
  const panel = document.querySelector(".scan-panel");
  if (!panel) return;
  for (const bar of panel.querySelectorAll(".scan-results-heading, .scan-selection, .scan-footer-actions")) {
    bar.hidden = !state.scanResults.length;
  }
  const source = panel.querySelector("#scanSource");
  if (source) {
    const html = scanSourceOptions();
    if (source.dataset.lastOptions !== html) {
      source.innerHTML = html;
      source.dataset.lastOptions = html;
    }
    source.value = state.scanSource;
  }
  for (const tab of panel.querySelectorAll("[data-scan-status]")) {
    const key = tab.dataset.scanStatus;
    tab.setAttribute("aria-pressed",String(state.scanStatus === key));
    tab.querySelector("span").textContent = scope.stats[key];
  }
  const locked = state.busy || state.scanWriting || Boolean(state.desktopOperation);
  const selected = scope.selected.length;
  const fresh = scope.checked;
  const all = panel.querySelector("#scanSelectVisible");
  all.disabled = locked || !scope.rows.length;
  all.checked = selected > 0 && selected === scope.rows.length;
  all.indeterminate = selected > 0 && selected < scope.rows.length;
  panel.querySelector("[data-scan-select-all]").disabled = locked || scope.newCount === fresh;
  panel.querySelector("[data-scan-unselect]").disabled = locked || !selected;
  panel.querySelector("[data-scan-clear]").disabled = locked;
  const review = panel.querySelector("[data-ai-review]");
  if (review) {
    const shown = Boolean(panel.querySelector(".scan-advice:not(:empty),.scan-advice[aria-busy]"));
    review.disabled = locked || (!shown && !selected);
    review.setAttribute("aria-pressed", String(shown));
    const label = shown ? "关闭 AI 建议" : "AI 检查已选项";
    review.setAttribute("aria-label",label);
    review.title = label;
  }
  panel.querySelector('[data-scan-category="-1"]').disabled = locked || !fresh;
  panel.querySelector("#scanResultCount").textContent = `已选 ${selected} / ${scope.rows.length}`;
  const pager = panel.querySelector(".scan-pager");
  pager.hidden = scope.pages < 2;
  pager.querySelector("span").textContent = `${scope.page} / ${scope.pages}`;
  pager.firstElementChild.disabled = scope.page <= 1;
  pager.lastElementChild.disabled = scope.page >= scope.pages;
  const add = panel.querySelector("#addScanButton");
  add.disabled = locked || !fresh;
  add.title = selected > fresh ? "已存在的项目会保留原名称和分类" : "";
  add.querySelector("span").textContent = fresh ? `加入启动页 (${fresh})` : "加入启动页";
  const generate = panel.querySelector("#generateButton");
  generate.disabled = locked || !selected;
  generate.title = `生成 ${selected} 个文件至 ${outputDirLabel()}${state.scanAlsoAdd ? "，并加入启动页" : ""}`;
}

function changeScanSelection(mode) {
  if (state.busy || state.scanWriting) return;
  const scope = scanScope(state.scanResults,state);
  for (const {item} of scope.rows) {
    if (mode === "new" && item.status !== "新增") continue;
    item.selected = mode !== "none";
    item.selectionEdited = true;
  }
  persistScanSession();
  renderScanResults();
}

// 扫描结果上的分类：点一下列出全部分类，选中的就是加入启动页时归进的分类（以前只能加进去以后再到表里改）。
function openScanCategoryMenu(index, anchor) {
  const item = state.scanResults[index];
  const menu = document.querySelector("#shortcutMenu");
  if ((!item && index !== -1) || !menu || state.busy || state.scanWriting) return;
  closeShortcutMenu();
  const current = item?.category || "";
  const categories = new Set([...state.categories, ...state.scanResults.map(row=>row.category), "默认"]);
  const rect = anchor.getBoundingClientRect();
  menu.dataset.id = "";
  menu.dataset.scanIndex = String(index);
  menu.dataset.mode = "scan-category";
  menu.dataset.anchorX = String(Math.round(rect.right));
  menu.dataset.anchorY = String(Math.round(rect.bottom + 4));
  menu.innerHTML = `
    <div class="shortcut-menu-name">${index === -1 ? "批量设置分类" : "设置分类"}</div>
    <div class="shortcut-menu-category-list">
      ${[...categories].filter(category => category && category !== "全部").map(category => `
        <button type="button" role="menuitemradio" aria-checked="${current === category}" data-scan-category-pick="${esc(category)}">
          <span class="shortcut-menu-icon"><i data-lucide="folder-input"></i></span>
          <span>${esc(category)}</span>
          ${current === category ? `<i class="shortcut-menu-check" data-lucide="check"></i>` : `<span></span>`}
        </button>`).join("")}
    </div>`;
  showShortcutMenu(menu);
}

// 扫描结果里的真图标：和启动页走同一条取图管线、共用一份缓存，画出来的是启动页上看到的那张图
// （以前这里只有名字的两个首字母）。结果每 150 毫秒来一批，等列表停稳了再取；只取框里看得见的，滚动时接着取。
function scanIconContent(item, icon) {
  const fallback = esc(initials(item.name));
  return icon ? `<img class="app-icon-img" alt="" loading="lazy" decoding="async" src="${esc(icon)}"><span class="icon-fallback ${toneFor(item.category)}">${fallback}</span>` : `<span>${fallback}</span>`;
}

function scanRowIcon(item,index) {
  const key = iconKey(item);
  const cached = Object.hasOwn(state.iconCache,key);
  const icon = state.iconCache[key];
  const slot = cached ? "" : `data-scan-icon="${index}"`;
  return `<div class="app-icon scan-result-icon ${icon ? "native-icon" : toneFor(item.category)}" ${slot}>${scanIconContent(item,icon)}</div>`;
}

function scheduleScanIcons() {
  scanIconObserver?.disconnect();
  scanIconObserver = null;
  clearTimeout(scanIconTimer);
  scanIconTimer = setTimeout(observeScanIcons, state.busy ? 160 : 32);
}

function observeScanIcons() {
  scanIconObserver?.disconnect();
  scanIconObserver = null;
  if (typeof GetIconBase64 !== "function") return;
  const list = document.querySelector(".scan-list");
  const slots = [...document.querySelectorAll(".scan-result-icon[data-scan-icon]")];
  if (!slots.length) return;
  if (typeof IntersectionObserver === "undefined" || !list) {
    slots.forEach((slot, position) => loadScanIcon(slot, position * 40));
    return;
  }
  scanIconObserver = new IntersectionObserver((entries) => {
    let delay = 0;
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      scanIconObserver?.unobserve(entry.target);
      loadScanIcon(entry.target, delay);
      delay += 40;
    }
  }, { root: list, rootMargin: "200px" });
  slots.forEach((slot) => scanIconObserver.observe(slot));
}

function loadScanIcon(slot, delay) {
  if (slot.dataset.iconDone) return;
  slot.dataset.iconDone = "1";
  const item = state.scanResults[Number(slot.dataset.scanIcon)];
  if (!item) return;
  const key = iconKey(item);
  const paint = (icon) => {
    // 这一行可能已经被重画掉了。
    if (!icon || !slot.isConnected) return;
    slot.classList.add("native-icon");
    slot.innerHTML = scanIconContent(item, icon);
  };
  if (Object.prototype.hasOwnProperty.call(state.iconCache, key)) return paint(state.iconCache[key]);
  setTimeout(() => {
    if (!slot.isConnected) return;
    if (Object.hasOwn(state.iconCache,key)) return paint(state.iconCache[key]);
    GetIconBase64(item.exePath || "", item.lnkPath || "", item.sourceType || "", item.name || "")
      .then((icon) => {
        state.iconCache[key] = icon || "";
        paint(icon || "");
      })
      .catch(() => {
        state.iconCache[key] = "";
      });
  }, delay);
}

// 进度事件每秒可能来好几次，直接改文本节点，避免整页重绘打断输入和滚动。
function paintScanProgress() {
  const label = document.querySelector("#scanProgressText");
  if (label) label.textContent = scanProgressLabel(state.scanProgress);
  const button = document.querySelector("#stopScan");
  if (button) {
    button.disabled = state.scanStopping;
    button.querySelector("span").textContent = state.scanStopping ? "停止中" : "停止扫描";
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
    desktop: "桌面",
    desktop_link: "桌面快捷方式",
    desktop_shell: "系统图标",
    desktop_file: "桌面文件",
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

async function commitScan(generate = false) {
  if (state.busy || state.scanWriting || state.desktopOperation) return;
  const scope = scanScope(state.scanResults,state);
  const chosen = scope.selected.filter(item => generate || item.status === "新增");
  if (!chosen.length) return showToast("请先勾选要处理的程序");
  const selected = scanPayload(chosen);
  const addToPage = !generate || state.scanAlsoAdd;
  const scrollTop = document.querySelector(".scan-list")?.scrollTop || 0;
  const output = document.querySelector("#outputPathInput")?.value.trim() || "";
  if (generate && output !== state.outputPath) {
    document.querySelector("#outputSection").open = true;
    document.querySelector("#outputPathInput")?.focus();
    return showToast("输出目录有修改，请先保存目录","error");
  }
  state.scanWriting = true;
  syncScanToolbar(scope);
  syncScanSources();
  const bar = document.querySelector(".scan-panel");
  if (bar) bar.inert = true;
  try {
    if (generate) {
      const report = await GenerateShortcutsFromScan(selected, state.outputPath || "", addToPage);
      const failed = new Set(report.failedIndices || []);
      const succeeded = chosen.filter((_,index) => !failed.has(index));
      if (addToPage) markAdded(state.scanResults, succeeded);
      else for (const item of succeeded) {
        item.selected = false;
        item.selectionEdited = true;
      }
      const failures = report.failures || [];
      state.scanSummary = `已生成 ${report.created} 个文件` + (addToPage ? ` · 新增 ${report.added} 项` : "");
      if (report.archived) state.scanSummary += ` · 已归档 ${report.archived} 项`;
      if (report.archiveError) state.scanSummary += " · 归档失败";
      if (failures.length) {
        state.scanSummary += ` · 失败 ${failures.length} 项`;
        showToast(failures[0], "error");
      } else if (report.archiveError) showToast(state.scanSummary + "：" + report.archiveError, "error");
      else if (report.archiveId) showToast(state.scanSummary,"success",{label:"查看归档",run:()=>openPlugin("ggdesk.archive",report.archiveId)});
      else showToast(state.scanSummary, "success", {label:"打开目录",run:async () => {
        try { await OpenOutputDir(); } catch (error) { showToast(readableError(error),"error"); }
      }});
      state.outputPreview = [];
    } else {
      const count = await AddScanResults(selected);
      markAdded(state.scanResults, chosen);
      state.scanSummary = `已加入 ${count} 项` + (count < chosen.length ? ` · 跳过重复 ${chosen.length - count} 项` : "");
      showToast(state.scanSummary,"success",{label:"查看启动页",run:async () => {
        state.selectedCategory="全部";
        state.query="";
        await setView("quick");
      }});
    }
    persistScanSession(true);
    if (addToPage) await refreshAll();
  } finally {
    state.scanWriting = false;
    if (state.view === "scan") {
      render();
      const list = document.querySelector(".scan-list");
      if (list) list.scrollTop = scrollTop;
    }
  }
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
  // 正在筛这个分类时它已不存在，回"全部"避免落在空结果里。
  if (state.selectedCategory === name) state.selectedCategory = "全部";
  await refreshAll();
  showToast("分类已删除");
}

async function autoClassify() {
  const count = await AutoClassify();
  await refreshAll();
  showToast(`已更新 ${count} 项`);
}

// ---------- AI 模型 ----------

async function loadAISettings() {
  state.ai = { ...state.ai, ...(await GetAISettings()) };
}

// 测试连接用的是页面上此刻填的内容（未必已保存）；密钥留空时后端会用已存的那把。
function aiFormValues() {
  return {
    baseUrl: document.querySelector("#aiBaseUrl")?.value.trim() || "",
    model: document.querySelector("#aiModel")?.value.trim() || "",
    apiKey: document.querySelector("#aiApiKey")?.value.trim() || "",
    hasKey: state.ai.hasKey,
    keyHint: state.ai.keyHint,
    clearKey: false,
  };
}

function setAIStatus(text, tone = "") {
  const node = document.querySelector("#aiStatus");
  if (!node) return;
  node.textContent = text;
  node.className = `ai-status${tone ? ` is-${tone}` : ""}`;
}

async function testAIConnection() {
  if (state.ai.testing) return;
  state.ai.testing = true;
  const button = document.querySelector("#aiTest");
  if (button) button.disabled = true;
  setAIStatus("正在连接…", "pending");
  try {
    const reply = await TestAISettings(aiFormValues());
    setAIStatus(`连接成功，模型回复：${reply}`, "ok");
  } catch (error) {
    setAIStatus(`连接失败：${readableError(error)}`, "error");
  } finally {
    state.ai.testing = false;
    if (button) button.disabled = false;
  }
}

async function saveAIConnection() {
  try {
    state.ai = { ...state.ai, ...(await SaveAISettings(aiFormValues())) };
    render();
    showToast(`已保存：${state.ai.model || "未配置"}`);
  } catch (error) {
    setAIStatus(`没有保存：${readableError(error)}`, "error");
  }
}

function toggleAIKeyVisibility() {
  const input = document.querySelector("#aiApiKey");
  if (input) input.type = input.type === "password" ? "text" : "password";
}

async function clearAIKey() {
  const confirmed = await openShortcutDialog({
    title: "删除已保存的密钥？",
    message: "删除后云端服务会连接失败，直到重新填写。",
    confirmLabel: "删除",
    danger: true,
    icon: "trash-2",
  });
  if (!confirmed) return;
  try {
    state.ai = { ...state.ai, ...(await SaveAISettings({ ...aiFormValues(), apiKey: "", clearKey: true })) };
    render();
    showToast("已删除密钥");
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

async function runAIClassify() {
  const total = state.shortcuts.length;
  if (!total) {
    showToast("没有可分类的快捷方式");
    return;
  }
  const confirmed = await openShortcutDialog({
    title: "用 AI 重新分类？",
    message: `会把 ${total} 个快捷方式的名称、程序文件名和现有分类发给已配置的模型，并改写它们现在的分类（判断不了的保持不变）。`,
    confirmLabel: "开始",
    icon: "brain-circuit",
  });
  if (!confirmed) return;
  const button = document.querySelector("#aiClassify");
  const label = button?.querySelector("span");
  if (button) button.disabled = true;
  if (label) label.textContent = "正在分类…";
  try {
    const result = await AIClassify();
    await refreshAll();
    const summary = `AI 已归类 ${result.total} 项，其中 ${result.changed} 项换了分类`;
    showToast(result.cached ? summary + ` · 命中缓存 ${result.cached} 项` : summary);
  } catch (error) {
    await refreshAll();
    showToast(readableError(error), "error");
  }
}

// 后端每写完一批推一次进度；一批在写的时候每秒也推一次模型已经输出了多少字——
// 本机模型一批要跑几分钟，得让人看得出它还活着。
function handleAIClassifyProgress(progress) {
  const label = document.querySelector("#aiClassify span");
  if (!label) return;
  const done = progress?.done ?? 0;
  const total = progress?.total ?? 0;
  const chars = progress?.chars ?? 0;
  const writing = chars > 0 ? `，正在写第 ${done + 1} 批（已输出 ${chars} 字）` : "";
  label.textContent = `已完成 ${done}/${total} 批${writing}`;
}

// 「用默认目录」：把默认的输出目录填进输入框，点「保存目录」才存下来。
async function resolveOutput() {
  state.outputDraft = await ResolveOutputPath("");
  syncOutputLabels();
  showToast("已填回默认目录，点「保存目录」保存");
}


// 系统目录选择对话框选输出目录；取消则不动。
async function pickOutputFolder() {
  try {
    const picked = await withNativeDialog(() => PickOutputFolder());
    if (!picked) return;
    state.outputDraft = picked;
    syncOutputLabels();
    showToast("输出目录已选择，记得点「保存目录」");
  } catch (error) {
    showToast(readableError(error), "error");
  }
}

async function saveOutput() {
  const path = document.querySelector("#outputPathInput")?.value.trim() || "";
  await SaveOutputPath(path);
  state.outputPath = path;
  state.outputDraft = null;
  state.outputPreview = [];
  if (state.settings?.settings) state.settings.settings.output_path = path;
  syncOutputLabels();
  syncScanToolbar();
  showToast("输出目录已保存");
  await loadOutputPreview(false);
}

let outputPreviewRequest = 0;
async function loadOutputPreview(showMessage) {
  const request = ++outputPreviewRequest;
  const items = await PreviewOutputShortcuts(state.outputPath || state.settings?.settings?.output_path || "");
  if (request !== outputPreviewRequest) return;
  state.outputPreview = items || [];
  if (showMessage) showToast(`预览 ${state.outputPreview.length} 项`);
  // 扫描页里那一块只更新它自己，别把结果列表重画一遍。
  const section = document.querySelector("#outputSectionBody");
  if (section && section.closest("details")?.open) {
    const preview = section.querySelector(".output-preview");
    if (preview) preview.innerHTML = outputPreviewMarkup();
    drawActionIcons();
  }
}

async function analyzeDuplicates() {
  if (state.dedupBusy) return showToast("正在分析，请稍候");
  state.dedupBusy = true;
  render();
  try {
    state.dedupGroups = (await AnalyzeDuplicates(state.dedupThreshold)).groups || [];
    state.dedupCollapsed.clear();
    resetDedupChecked();
    persistDedupSession();
    showToast(`发现 ${state.dedupGroups.length} 组`);
  } finally {
    // 成功失败都要收尾重绘，否则出错时按钮永远停在「分析中…」。
    state.dedupBusy = false;
    render();
  }
}

async function cleanDuplicates() {
  const ids = [...state.dedupChecked];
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
  state.dedupChecked.clear();
  try { sessionStorage.removeItem(dedupCacheKey); } catch (_) {}
  await refreshAll();
  showToast(`已清理 ${count} 项`, "success", {
    label: "撤销",
    run: async () => {
      await UndoDeleteShortcuts(ids);
      await refreshAll();
      showToast("已恢复");
    },
  });
}

async function saveRules() {
  captureRulesDraft();
  const base = state.settings || await GetSettingsBundle();
  const bundle = {...base,rules:{...base.rules},lists:{...base.lists}};
  const sizes = state.rulesDraft.sizes;
  const invalid = document.querySelector("[data-rule-size]:invalid");
  const reversed = Number(sizes.max_mb)>0 && Number(sizes.min_kb)>Number(sizes.max_mb)*1024;
  if (!invalid && !reversed) Object.assign(bundle.rules,sizes);
  else if (ruleEnabled("enable_size_filter")) {
    (invalid || document.querySelector('[data-rule-size="max_mb"]')).focus();
    return showToast(invalid ? "文件大小请填写非负整数" : "最大文件大小不能小于最小值","error");
  }
  document.querySelectorAll("[data-rule]").forEach((item) => {
    bundle.rules[item.dataset.rule] = item.checked ? "true" : "false";
  });
  document.querySelectorAll(".list-editor").forEach((item) => {
    bundle.lists[item.dataset.list] = item.value.split("\n").map((value) => value.trim()).filter(Boolean);
  });
  await SaveSettingsBundle(bundle);
  state.settings = bundle;
  state.rulesDraft = null;
  syncRulesDock();
  showToast("规则已保存");
}

async function backupData() {
  const report = await BackupDatabase();
  // 只报文件名（完整路径往往比提示框还长），想看位置点「打开目录」。
  showToast(`已备份 ${baseName(report.path)}`, "success", {
    label: "打开目录",
    run: async () => {
      try {
        await OpenBackupsDir();
      } catch (error) {
        showToast(readableError(error), "error");
      }
    },
  });
  await loadBackups();
  if (state.view === "data") render();
}

async function exportData() {
  const report = await withNativeDialog(() => ExportData());
  if (report.cancelled) return showToast("已取消导出");
  showToast(`已导出 ${report.shortcuts} 个快捷方式`, "success", {
    label: "打开位置",
    run: async () => {
      try {
        await RevealPath(report.path);
      } catch (error) {
        showToast(readableError(error), "error");
      }
    },
  });
}

async function importData() {
  const confirmed = await openShortcutDialog({
    title: "导入 GGDesk 数据？",
    message: "从导出的 JSON 文件合并快捷方式与分类：目标已存在的跳过，不会覆盖现有条目。",
    confirmLabel: "选择文件并导入",
    icon: "folder-input",
  });
  if (!confirmed) return;
  const report = await withNativeDialog(() => ImportData());
  if (report.cancelled) return showToast("已取消导入");
  await refreshAll();
  showToast(`导入完成：新增 ${report.added} 项，跳过 ${report.skipped} 项${report.categories ? ` · 涉及 ${report.categories} 个分类` : ""}`);
}

async function vacuumDB() {
  const report = await VacuumDatabase();
  const saved = report.sizeBefore - report.sizeAfter;
  // 绑定返回的是 JSON 字段名（integrity），不是 Go 字段名。
  const integrity = report.integrity === "ok" ? "完整性 ok" : report.integrity || "未检查";
  showToast(`整理完成（${integrity}）${saved > 0 ? `，释放 ${formatSize(saved)}` : ""}`);
  // 占用行展示的是整理前后的数字，顺手刷新。
  await loadBackups();
  if (state.view === "data") render();
}

async function checkBroken() {
  // 枚举应用列表要几秒钟：先把按钮换成"检测中"并禁用，免得被连点。
  state.brokenScanning = true;
  render();
  try {
    state.broken = await GetBrokenShortcuts();
  } finally {
    state.brokenScanning = false;
  }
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
      await UndoDeleteShortcuts(ids);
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
  state.broken = null;
  state.iconCache = {};
  state.selectedCategory = "全部";
  state.query = "";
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
  // 单次调用、单事务：中途失败不会出现只移了一半的情况。
  const moved = await BatchMoveShortcuts(ids, category);
  state.rowSelection.clear();
  await refreshAll();
  showToast(moved ? `已把 ${moved} 项移动到「${category}」` : `所选条目已经在「${category}」`);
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
  const count = await BatchDeleteShortcuts(ids);
  state.rowSelection.clear();
  await refreshAll();
  showToast(`已移除 ${count} 项`, "success", {
    label: "撤销",
    run: async () => {
      await UndoDeleteShortcuts(ids);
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

let settingQueue = Promise.resolve();
function persistSetting(key, value) {
  // 多个控件快速连改时必须串行保存，上一项提交成功后才能取下一份设置快照。
  const save = settingQueue.then(async () => {
    const current = state.settings || await GetSettingsBundle();
    const bundle = { ...current, settings: { ...current.settings, [key]: value } };
    await SaveSettingsBundle(bundle);
    state.settings = bundle;
    rememberEarlyPreferences();
  });
  settingQueue = save.catch(() => {});
  return save;
}

async function saveHotkey(input) {
  const key = input.dataset.panelHotkey;
  const value = input.value.trim();
  if (value === state.settings?.settings?.[key]) return;
  try {
    await persistSetting(key, value);
    showToast(value ? `已设为 ${value}` : "已取消快捷键");
  } catch (error) {
    input.value = state.settings?.settings?.[key] || "";
    showToast(readableError(error), "error");
  }
}

// 全局热键的开关。新组合键被别的程序占了、或者和某条快捷方式自己的热键相同时，后端会拒绝并回滚；
// 这里把设置重新读一遍再重画，让开关和输入框回到真实状态。
async function saveHotkeyEnabled(input) {
  const enabled = input.checked;
  try {
    await persistSetting("hotkey_enabled", enabled ? "true" : "false");
    state.hotkeyEnabled = enabled;
    showToast(enabled ? "全局热键已启用" : "全局热键已停用");
  } catch (error) {
    await loadSettings();
    renderShell();
    showToast(readableError(error), "error");
  }
}

// 「唤出位置」下面那句提示。
function popupPositionHintText() {
  if (state.popupPosition === "cursor") return "多显示器时不用去找窗口：鼠标在哪块屏，窗口就出现在那块屏的正中。";
  if (state.popupPosition === "center") return "每次唤出都出现在主屏幕正中，和上次关掉时的位置无关。";
  return "窗口留在上次关掉时的位置；多显示器可以改成跟着鼠标走。";
}

// 「关闭按钮行为」下面那句提示。收进托盘时窗口从任务栏上消失，要说清楚去哪儿了、怎么唤回、怎么退出。
function closeActionHintText() {
  return state.closeAction === "hide"
    ? "点关闭按钮或按 Alt+F4 只是把窗口收进托盘：点任务栏右下角的 GGDesk 图标、或按全局热键唤回（Windows 11 的图标可能在「显示隐藏的图标」里）。要退出请用托盘图标的右键菜单。"
    : "点关闭按钮或按 Alt+F4 退出程序；也可以改成「最小化到托盘」，在后台待命。";
}

function handleHotkeyLaunchError(message) {
  showToast(message ? readableError(message) : "热键启动失败", "error");
}

function table(headers, rows, className = "") {
  // 表头项可以写成 [文字, 类名]，给个别列挂类（比如窄窗口下要藏起来的路径列）。
  return `
    <div class="table-wrap">
      <table${className ? ` class="${className}"` : ""}>
        <thead><tr>${headers.map((item) => Array.isArray(item) ? `<th class="${item[1]}">${esc(item[0])}</th>` : `<th>${esc(item)}</th>`).join("")}</tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
  `;
}

function sourceBadge(item) {
  if (item.quick || state.settings?.settings?.launcher_source_badge !== "true" || !toolOn("customize")) return "";
  const steam = /^steam:/i.test(item.exePath) || /steamapps|steam.exe/i.test(item.exePath + item.args);
  const glyph = steam ? "gamepad-2" : ({url:"globe",folder:"folder",system:"settings",uwp:"app-window",start_menu:"grid-3x3",desktop_link:"monitor",desktop_file:"file-text",desktop_shell:"monitor"})[item.sourceType] || "hard-drive";
  const label = steam ? "Steam" : sourceLabel(item.sourceType);
  return ' <span class="shortcut-origin" title="'+esc(label)+'"><i data-lucide="'+glyph+'"></i></span>';
}

function appIcon(name, category, icon = "", id = "") {
  const slot = id ? ` data-icon-slot="${esc(id)}"` : "";
  if (icon) {
    return `<div class="app-icon native-icon"${slot}><img class="app-icon-img" data-icon-image="${esc(id)}" src="${esc(icon)}" alt="" loading="lazy" decoding="async"><span class="icon-fallback ${toneFor(category)}">${initials(name)}</span></div>`;
  }
  return `<div class="app-icon ${toneFor(category)}"${slot}><span>${initials(name)}</span></div>`;
}

function iconKey(item) {
  if (item.id > 0 && state.shortcutStyles.get(item.id)?.hasIcon) return `override:${item.id}:${state.styleRevision}`;
  return `${item.exePath || ""}|${item.lnkPath || ""}|${item.sourceType || ""}`;
}

// The last row of each desktop category may be short. Find the nearest
// column on the adjacent visual row without jumping across section breaks.
function adjacentLauncherRow(index, step) {
  const items = document.querySelectorAll(".launcher-results .launcher-result");
  const current = items[index];
  if (!current) return index;
  let top;
  let nearest = index;
  let distance = Infinity;
  for (let i = index + step; i >= 0 && i < items.length; i += step) {
    const item = items[i];
    if (item.offsetTop === current.offsetTop) continue;
    top ??= item.offsetTop;
    if (item.offsetTop !== top) break;
    const delta = Math.abs(item.offsetLeft - current.offsetLeft);
    if (delta < distance) {
      distance = delta;
      nearest = i;
    }
  }
  return nearest;
}


function updateLauncherSelection(target) {
  const old = app.querySelector('.launcher-result[aria-selected="true"]');
  const next = app.querySelector(`.launcher-result[data-index="${state.activeIndex}"]`);
  if (old !== next) {
    old?.classList.remove("active");
    old?.setAttribute("aria-selected", "false");
    next?.classList.add("active");
    next?.setAttribute("aria-selected", "true");
  }
  if (target?.classList?.contains("launcher-result")) next?.focus({preventScroll:true});
  positionTileLens();
}

function renderLauncherResults() {
  const results = document.querySelector(".launcher-results");
  if (!results) {
    render();
    return;
  }
  results.setAttribute("aria-busy", String(state.loading));
  // 图标画在内层容器里整体重绘，外层的「透镜」不被动到，换格时才能从上一格滑过去。
  (results.querySelector(".launcher-tiles") || results).innerHTML = shortcutResultsMarkup();
  document.querySelector(".launcher-search")?.classList.toggle("is-loading", state.loading);
  drawActionIcons();
  if (!state.loading) observeShortcutIcons(state.shortcutRequest);
  positionTileLens(true);
}

function tileLensTarget() {
  const results = document.querySelector(".launcher-results");
  if (!results || state.loading) return null;
  // 提示条不是可点的条目，透镜不落到它上面。
  if (lensFollowsPointer) {
    // 在图标之间的缝隙里移动时先留在原处，免得透镜一路闪烁。
    const hovered = results.querySelector(".launcher-result:hover:not(.is-note)");
    return hovered || (lensTile?.isConnected ? lensTile : null);
  }
  return results.querySelector(`.launcher-result[data-index="${state.activeIndex}"]:not(.is-note)`);
}

// instant=true 用于筛选、重绘这类整体变化：透镜直接落位，不做滑动。
function positionTileLens(instant = false) {
  const results = document.querySelector(".launcher-results");
  if (results && tileLens.parentElement !== results) results.appendChild(tileLens);
  const target = results ? tileLensTarget() : null;
  if (instant) tileLens.style.transition = "none";
  tileLens.classList.toggle("is-visible", Boolean(target));
  lensTile = target;
  if (target) {
    tileLens.style.transform = `translate(${target.offsetLeft}px, ${target.offsetTop}px)`;
    tileLens.style.width = `${target.offsetWidth}px`;
    tileLens.style.height = `${target.offsetHeight}px`;
  } else if (instant) {
    // 隐形透镜的旧坐标也会撑宽滚动区，尤其从常规窗口切回极简面板时。
    tileLens.style.transform = tileLens.style.width = tileLens.style.height = "";
  }
  if (instant) {
    // 先按「无过渡」把位置落定，之后的移动才重新带动画。
    void tileLens.offsetWidth;
    tileLens.style.transition = "";
  }
}

function trackTileLensPointer(event) {
  const tile = event.target.closest?.(".launcher-result");
  if (!tile || tile === lensTile || tile.classList.contains("is-note")) return;
  lensFollowsPointer = true;
  positionTileLens();
}

function releaseTileLensPointer(event) {
  const from = event.target.closest?.(".launcher-results");
  const to = event.relatedTarget?.closest?.(".launcher-results");
  if (from && !to) {
    lensFollowsPointer = false;
    positionTileLens();
  }
}



function disconnectIconObserver() {
  iconObserver?.disconnect();
  iconObserver = null;
  visibleIconSlots.clear();
}

function resetIconWork() {
  disconnectIconObserver();
  iconQueue = [];
  iconQueued.clear();
}

function observeShortcutIcons(request) {
  disconnectIconObserver();
  if (state.view !== "quick" || state.loading || typeof GetIconBase64 !== "function") return;
  // 文件、窗口的直达结果带着自己的路径，照常取图标；其余直达结果没有图标资源，不用观察。
  const itemsByID = new Map(state.shortcuts.filter((item) => !item.quick || item.exePath).map((item) => [String(item.id), item]));
  const nodes = [...document.querySelectorAll(".launcher-result[data-id]")];
  if (!nodes.length) return;
  // A target can occur in more than one category or open window. Index the
  // current DOM once so async paints survive a filter change without rescans.
  for (const node of nodes) {
    const item = itemsByID.get(node.dataset.id);
    const slot = item && node.querySelector(".app-icon[data-icon-slot]");
    if (!slot) continue;
    const key = iconKey(item);
    if (!visibleIconSlots.has(key)) visibleIconSlots.set(key, []);
    visibleIconSlots.get(key).push({slot, item});
  }

  if (typeof IntersectionObserver === "undefined") {
    nodes.forEach((node) => queueIcon(itemsByID.get(node.dataset.id), request));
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
  iconQueue.push({ item, key });
  pumpIconQueue();
}

async function pumpIconQueue() {
  if (iconPumpRunning || typeof GetIconBase64 !== "function") return;
  iconPumpRunning = true;
  try {
    while (iconQueue.length) {
      const batch = iconQueue.splice(0, 6);
      await Promise.allSettled(batch.map(async ({ item, key }) => {
        iconQueued.delete(key);
        if (iconLoading.has(key)) return;
        iconLoading.add(key);
        try {
          // 显示名一并传给后端：AppsFolder 里的桌面程序要靠它找回开始菜单快捷方式，才能取到高清图标。
          const icon = await shortcutIcon(item);
          state.iconCache[key] = icon || "";
          paintIconKey(key, icon || "");
        } catch (_) {
          // 失败项也做记录，避免滚动和筛选时重复触发系统图标提取。
          state.iconCache[key] = "";
          paintIconKey(key, "");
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

// paintIconKey 给指向同一个目标的所有条目上图标：一个程序开着几个窗口、两条快捷方式指向同一个文件时，
// 它们共用一张图，取一次就都该画上（只画排队的那一条的话，其余的会一直是首字母）。
function paintIconKey(key, icon) {
  for (const {slot, item} of visibleIconSlots.get(key) || []) {
    if (!slot.isConnected) continue;
    slot.classList.remove("icon-failed");
    if (icon) {
      slot.classList.add("native-icon");
      slot.innerHTML = `<img class="app-icon-img" data-icon-image="${esc(item.id)}" src="${esc(icon)}" alt="" loading="lazy" decoding="async"><span class="icon-fallback ${toneFor(item.category)}">${initials(item.name)}</span>`;
    } else {
      slot.classList.remove("native-icon");
      slot.classList.add(toneFor(item.category));
      slot.innerHTML = `<span>${initials(item.name)}</span>`;
    }
  }
}

function handleImageError(event) {
  const image = event.target;
  if (!image?.classList?.contains("app-icon-img")) return;
  const item = state.shortcuts.find((shortcut) => String(shortcut.id) === String(image.dataset.iconImage));
  if (item) state.iconCache[iconKey(item)] = "";
  image.hidden = true;
  image.parentElement?.classList.add("icon-failed");
}

function updateRangeFill(control) {
  const progress = (Number(control.value) - Number(control.min)) / (Number(control.max) - Number(control.min));
  control.style.setProperty("--progress", `${100 * progress}%`);
}

function applyLauncherSize() {
  const root = document.documentElement;
  root.style.setProperty("--launcher-icon-size", `${state.iconSize}px`);
  root.style.setProperty("--launcher-cell-width", `${Math.max(72, state.iconSize + 34)}px`);
  // 只显示图标：名称由样式表藏起来，元素本身留着（无障碍标签和搜索高亮还要用）。
  root.classList.toggle("hide-labels", state.hideLabels);
}

// 分类条横向滚动：垂直滚轮直接转成横向位移。
function handleCategoryWheel(event) {
  const scroller = event.target.closest?.(".category-scroll");
  if (!scroller || state.layout === "left") return;
  if (scroller.scrollWidth <= scroller.clientWidth) return;
  event.preventDefault();
  scroller.scrollLeft += Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
}

let maximizeTimer;
async function syncMaximizeButton() {
  const button = app.querySelector('[data-window="max"]');
  if (!button || !window.runtime?.WindowIsMaximised) return;
  const maximized = await WindowIsMaximised().catch(() => null);
  if (!button.isConnected || typeof maximized !== "boolean") return;
  const label = maximized ? "还原" : "最大化";
  button.toggleAttribute("data-maximized", maximized);
  button.setAttribute("aria-label", label);
  if (button.dataset.tip !== undefined) button.dataset.tip = label;
  else button.title = label;
}

function handleWindowResize() {
  clearTimeout(maximizeTimer);
  maximizeTimer = setTimeout(syncMaximizeButton, 90);
  closeShortcutMenu();
  if (state.view === "quick") {
    requestAnimationFrame(() => {
      if (state.view !== "quick") return;
      syncCategoryOverflow();
      lensFollowsPointer = false;
      positionTileLens(true);
      observeShortcutIcons(state.shortcutRequest);
    });
  }
}

// 失焦自动隐藏只在启动页生效：在设置页填表单时被其他窗口打断不该"消失"。
function handleWindowBlur() {
  blankPress = null;
  closeShortcutMenu();
  if (homeTheme.previewing || !state.hideOnBlur || state.view !== "quick" || state.nativeDialogOpen) return;
  if (!document.querySelector("#shortcutDialog")?.hidden) return; // 对话框打开时不隐藏，避免误触。
  WindowHide();
}

// 窗口回到前台（切回来 / 从别的应用Alt+Tab回来）：补上「最近使用」顺序。
function handleWindowFocus() {
  if (state.view === "settings" || state.view === "scan") syncDesktopVisibility();
  // 回到前台算一次新的搜索：接下来打的第一个字母替换旧搜索词，而不是接在后面。
  state.bufferOwnsQuery = false;
  if (state.nativeDialogOpen) return;
  refreshAfterLaunch();
}

// 热键唤出：收起残留菜单、把键盘焦点交给结果区，并刷新启动记录。
async function handleWindowShown(action) {
  closeShortcutMenu();
  if (state.nativeDialogOpen || !document.querySelector("#shortcutDialog")?.hidden) return;
  if (action === "panel" || action === "search") {
    const reload = Boolean(state.query || state.selectedCategory !== "全部");
    state.searchOpen = action === "search";
    state.selectedCategory = "全部";
    state.query = "";
    state.activeIndex = -1;
    state.bufferOwnsQuery = false;
    // setView 同步建好壳，先交给用户输入，异步取数完成后不抢回焦点。
    if (state.view !== "quick" || homeTheme.previewing) setView("quick");
    else if (reload) loadShortcuts().catch(reportFrontendError);
  }
  if (state.view !== "quick") return;
  state.bufferOwnsQuery = false;
  if (action === "search") openSearch();
  else focusLauncherKeys();
  refreshAfterLaunch();
}

function openSearch() {
  if (state.view !== "quick") return;
  state.searchOpen = true;
  state.bufferOwnsQuery = false;
  syncSearchChrome();
  const input = document.querySelector("#searchBox");
  input?.focus();
  input?.select();
}

// 首次运行引导：只出现一次，给两条最短路径。
function maybeShowWelcome() {
  if (state.settings?.settings?.is_first_run !== "true") return;
  const dialog = document.querySelector("#shortcutDialog");
  if (!dialog) return;
  dialog.innerHTML = `
    <div class="shortcut-dialog-card" role="dialog" aria-modal="true" aria-labelledby="welcomeTitle">
      <div class="shortcut-dialog-heading">
        <span class="shortcut-dialog-icon"><i data-lucide="sparkles"></i></span>
        <div>
          <h2 id="welcomeTitle">欢迎使用 GGDesk</h2>
          <p>两步开始：扫描电脑里的应用 → 加入启动页。之后把 exe / lnk 拖进窗口也能直接添加。</p>
        </div>
      </div>
      <div class="shortcut-dialog-actions">
        <button type="button" class="ghost" data-dialog-cancel>直接开始</button>
        <button type="button" class="primary" data-welcome-scan><i data-lucide="scan-search"></i><span>去扫描应用</span></button>
      </div>
    </div>
  `;
  dialog.hidden = false;
  drawActionIcons();
  const finish = () => {
    dialog.hidden = true;
    dialog.innerHTML = "";
    dialog.removeEventListener("click", onClick);
    document.removeEventListener("keydown", onKeyDown, true);
    persistSetting("is_first_run", "false").catch(() => {});
  };
  const onClick = (event) => {
    event.stopPropagation();
    if (event.target.closest("[data-welcome-scan]")) {
      finish();
      setView("scan");
      return;
    }
    if (event.target === dialog || event.target.closest("[data-dialog-cancel]")) finish();
  };
  const onKeyDown = (event) => {
    if (event.key === "Escape") { event.preventDefault(); event.stopPropagation(); finish(); }
  };
  dialog.addEventListener("click", onClick);
  document.addEventListener("keydown", onKeyDown, true);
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

function highlight(value, query, byWords = false) {
  const text = String(value ?? "");
  const cleanQuery = String(query ?? "").trim();
  if (!cleanQuery) return esc(text);
  // 按词高亮（文件、窗口的直达结果）：搜索词有好几个词、又不是连着出现时，哪个词出现就标哪个。
  const terms = byWords && !text.toLowerCase().includes(cleanQuery.toLowerCase())
    ? cleanQuery.split(/\s+/).filter(Boolean)
    : [cleanQuery];
  const parts = text.split(new RegExp(`(${terms.map(escapeRegExp).join("|")})`, "ig"));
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

function sourceLabel(value) {
  return {
    desktop: "桌面",
    desktop_link: "桌面快捷方式", desktop_shell:"桌面系统入口", desktop_file:"桌面文件",
    uwp: "应用商店",
    start_menu: "开始菜单",
    custom: "自定义目录",
    url: "网页",
    folder: "文件夹",
    system: "系统命令",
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
  // 错误提示默认附带"复制详情"，方便贴给开发者或进日志。
  if (type === "error" && !state.toastAction) {
    state.toastAction = {
      label: "复制详情",
      run: async () => {
        const copied = await ClipboardSetText(message);
        showToast(copied ? "错误详情已复制" : "复制失败", copied ? "success" : "error");
      },
    };
  }
  renderToast();
  clearTimeout(showToast.timer);
  // 带动作的提示（如撤销）停留更久，给人反应时间。
  showToast.timer = setTimeout(() => {
    state.toast = "";
    state.toastAction = null;
    renderToast();
  }, state.toastAction ? 6000 : 2600);
}

// ---------- 玻璃提示层 ----------
// 系统的 title 提示是一块不透明的系统字体小方块，和玻璃界面不搭。鼠标进入带 title 的元素时把文本挪到
// data-tip（原生提示就不会再弹），停留片刻后由这块玻璃显示；离开时把 title 还原，无障碍名称不受影响。
// 元素与状态（glassTip / glassTipTarget / glassTipTimer）声明在 boot() 之前。

function armGlassTip(event) {
  const element = event.target.closest?.("[title], [data-tip]");
  if (element === glassTipTarget) return;
  // 在同一个元素的子元素之间移动不算离开。
  if (glassTipTarget && element && glassTipTarget.contains(element)) return;
  releaseGlassTip();
  hideGlassTip();
  if (!element) return;
  if (element.title) {
    element.dataset.tip = element.title;
    element.title = "";
  }
  const text = element.dataset.tip || "";
  if (!text.trim()) return;
  glassTipTarget = element;
  clearTimeout(glassTipTimer);
  glassTipTimer = setTimeout(() => {
    if (glassTipTarget === element) positionGlassTip(element);
  }, 450);
}

function positionGlassTip(element) {
  const box = element.getBoundingClientRect();
  glassTip.textContent = element.dataset.tip || "";
  glassTip.style.left = "0px";
  glassTip.style.top = "0px";
  const tipBox = glassTip.getBoundingClientRect();
  const margin = 8;
  const left = Math.max(margin, Math.min(box.left + box.width / 2 - tipBox.width / 2, window.innerWidth - tipBox.width - margin));
  // 下方放不下就翻到上方；窗口很矮时至少别顶出上沿。
  let top = box.bottom + margin;
  if (top + tipBox.height > window.innerHeight - margin) top = box.top - tipBox.height - margin;
  glassTip.style.left = `${Math.round(left)}px`;
  glassTip.style.top = `${Math.round(Math.max(margin, top))}px`;
  glassTip.classList.add("is-visible");
}

function hideGlassTip() {
  clearTimeout(glassTipTimer);
  glassTip.classList.remove("is-visible");
}

function disarmGlassTip(event) {
  const element = glassTipTarget;
  if (!element) return;
  if (event.relatedTarget && element.contains(event.relatedTarget)) return;
  releaseGlassTip();
  hideGlassTip();
}

function releaseGlassTip() {
  const element = glassTipTarget;
  // 悬停期间别处又写了 title（比如分类下拉的数量提示）就以新值为准，不拿旧文本盖回去。
  if (element?.isConnected && element.dataset.tip !== undefined && !element.title) {
    element.title = element.dataset.tip;
  }
  if (element) delete element.dataset.tip;
  glassTipTarget = null;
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
  state.searchOpen = true;
  syncSearchChrome();
  const input = document.querySelector("#searchBox");
  if (!input) return;
  input.focus();
  const end = input.value.length;
  input.setSelectionRange(end, end);
}

// 输入即搜的缓冲模式：焦点留在不可编辑区域，搜索词由按键直接拼出来，不进输入框。
// 这样按键不经过输入法——中文模式下输入框里的字母会被输入法吞进候选词，页面连 keydown 都收不到。
async function typeToSearch(query) {
  state.searchOpen = Boolean(query);
  state.query = query;
  state.activeIndex = query ? 0 : -1;
  syncSearchChrome();
  try {
    await loadShortcuts({ preserveLayout: true, quiet: true });
  } catch (error) {
    showToast(readableError(error), "error");
  }
  focusLauncherKeys();
}

// 静默刷新不重绘工具栏，所以搜索框的清除按钮、has-value 和缓冲模式的聚焦样式在这里单独同步。
function syncSearchChrome() {
  const searching = app.classList.contains("searching");
  applyLauncherLayout();
  if (searching && !app.classList.contains("searching")) syncCategoryOverflow();
  const shell = document.querySelector(".launcher-search");
  const input = document.querySelector("#searchBox");
  if (!shell || !input) return;
  if (input.value !== state.query) input.value = state.query;
  shell.classList.toggle("has-value", Boolean(state.query));
  shell.classList.toggle("keyboard-active", Boolean(state.query) && document.activeElement !== input);
  const clear = shell.querySelector("#clearSearch");
  if ((state.query || state.searchOpen) && !clear) {
    input.insertAdjacentHTML("afterend", `<button id="clearSearch" class="search-clear" title="清空搜索" aria-label="清空搜索"><i data-lucide="x"></i></button>`);
    drawActionIcons();
  } else if (!state.query && !state.searchOpen && clear) {
    clear.remove();
  }
}

// 把键盘焦点放到结果区（不可编辑）：之后的按键不经过输入法，直接进入输入即搜。
function focusLauncherKeys() {
  const results = document.querySelector(".launcher-results");
  if (results) {
    results.tabIndex = -1;
    results.focus({ preventScroll: true });
  } else if (document.activeElement?.id === "searchBox") {
    document.activeElement.blur();
  }
  syncSearchChrome();
}

function ensureActiveVisible() {
  document.querySelector(`.launcher-result[data-index="${state.activeIndex}"]`)?.scrollIntoView({ block: "nearest",inline:"nearest" });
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
