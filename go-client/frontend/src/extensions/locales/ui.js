import { commands } from "./commands.js";
import { label, message } from "./messages.js";

// Unknown extension pages own their content. A static label outside the
// built-in surfaces can opt in with data-gg-i18n on that label alone.
export const surfaces = [
  ".titlebar", ".launcher-shell", ".ht-preview-actions", ".settings-nav", ".nt-page", ".ext-note-settings",
  "#shortcutMenu", "#shortcutDialog", "#toast", "#view > .page-header", "#view > .panel",
  ".main:is(.view-settings,.view-appearance,.view-library,.view-scan,.view-dedup,.view-rules,.view-corners,.view-ai,.view-data,.view-about,.view-desktop,.view-widgets) > #view > .settings-hub > .settings-content",
].join(",");

// Prune data subtrees before looking up words. In particular, an option
// without an explicit value *is* its text in main.js's category selectors.
export const skip = [
  "script", "style", "svg", "img", "pre", "code", "mark", "bdi", "[translate=no]", "[contenteditable]:not([contenteditable=false])",
  "option:not([value])", ".row-category", "#batchCategory option:not([value=''])", "#categoryManage option", "#compactCategory option",
  ".search-history-list", ".search-history-item", ".desktop-section", ".app-icon", ".scan-result-icon", ".icon-fallback", ".nt-text", ".assistant-suggestion > span",
  ".launcher-result:not(.is-quick) .launcher-name", ".filter-chip:not([data-category-filter='全部']) .category-label",
  ".shortcut-menu-name[title]", ".shortcut-menu-note", "[data-context-category]", "[data-scan-category-pick]",
  ".name-cell", "td.path-cell", ".backup-name", ".candidate-copy", ".scan-name-line strong", ".scan-result-path",
  ".scan-category > span", ".output-item strong", ".dedup-item-copy", ".dedup-group-title > span",
  ".migration-item > div", ".migration-category", ".migration-icon", "#propertiesTitle + p",
  ".fence-icon", ".fence-group-sample", ".desktop-map-icon", ".tile-warning", ".widgets-city", ".widgets-city-option > *",
  ".wgt-wx-head strong", ".wgt-wx-empty strong", ".wgt-lunar", ".wgt-cal-title small",
  ".ht-tile:has(img)", ".ht-bar > span:not(:first-child)", ".plugin-tab", ".plugin-card", ".plugin-error",
].join(",");

const dialogTitles = new Set([
  "清空分类缓存？", "用 AI 检查可疑项？",
  "添加快捷方式", "重命名分类", "应用入口已不存在", "系统命令已不再支持", "目标已丢失",
  "重命名快捷方式", "编辑目标路径", "启动参数", "设置别名", "设置热键", "从快捷页移除？",
  "整理桌面图标？", "重新排列？", "删除已保存的密钥？", "用 AI 重新分类？", "导入 GGDesk 数据？",
  "从备份恢复数据库？", "重置数据库？",
]);

const command = text => Object.hasOwn(commands, text) ? commands[text] : text;
const builtInDialogs = new WeakSet();

function dialogTitle(title) {
  if (/^(关机|重启|重启到高级启动|注销|清空回收站)？$/.test(title)) return command(title.slice(0, -1)) + "?";
  if (dialogTitles.has(title) || /^(取消勾选 \d+ 个扫描项？|删除分类“|迁移桌面 · |归位 \d+ 个图标|清理 \d+ 项|移除 \d+ 项|更新到 v)/.test(title)) {
    return message(title);
  }
  return title;
}

function quickResult(row, element, text, attribute) {
  if (element.matches(".launcher-detail")) {
    const site = /^回车去(.+)搜$/s.exec(text)?.[1];
    if (!site) return label(text);
    return "Enter to search " + (row.dataset.id === "-1" ? label(site) : site);
  }
  const id = Number(row.dataset.id);
  if (row.classList.contains("is-note") || [-11, -12, -13, -14, -15].includes(id)) return message(text);
  if (id === -7 && attribute && attribute !== "aria-label") {
    return text.replace(/^在命令提示符里运行（执行完窗口不关）：/, "Run in Command Prompt and keep open: ");
  }
  if (id === -2) return text.replace(/^打开(?= |$)/, "Open");
  if (id === -1 || row.querySelector(".quick-keyword")) {
    if (id !== -1 && attribute && attribute !== "aria-label") return text;
    // highlight() wraps the query in <mark>. Only translate the leading
    // fragment, leaving the query and the custom search provider untouched.
    return text.replace(/^在(.+)搜索“/s, (_, site) => "Search " + (id === -1 ? label(site) : site) + " for “");
  }
  return text;
}

const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const day = zh => ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"]["日一二三四五六".indexOf(zh)] ?? zh;
const tileNames = new Set(["便签", "待办", "系统监视", "时钟", "万年历", "天气", "蓝牙电量", "最近使用", "已置顶", "文档", "图片", "影音", "压缩包", "文件夹", "桌面格子", "桌面小组件"]);
const tileLabel = title => tileNames.has(title) ? label(title) : title;

function desktopLabel(el, text) {
  if (el.matches(".wgt-cal-week")) return day(text).slice(0, 2);
  if (el.matches(".wgt-cal-title")) return text.replace(/^(\d+)年(\d+)月$/, (_, y, m) => months[m - 1] + " " + y);
  if (el.matches(".wgt-clock-date")) return text.replace(/^(\d+)月(\d+)日\s*周(.)$/, (_, m, d, w) => day(w) + ", " + months[m - 1] + " " + d);
  if (el.matches(".wgt-forecast span")) return text.split(" · ").map(label).join(" · ");
  if (el.matches(".wgt-bt-device")) return text.replace(/ · 设备未上报电量$/, " · Battery not reported");
  if (el.matches(".widgets-city-option")) return text.replace(/^把天气城市换成 /, "Use weather for ");
  if (el.matches(".smart-source > span")) return el.parentElement.querySelector("#panelClearSource") ? text : label(text);
  if (el.matches(".desktop-heading h1, .desktop-map-widget > span, .smart-tile-row label > span")) return tileLabel(text);
  if (el.matches(".desktop-map-box")) return text.replace(/^(.+) · (\d+) 个图标$/, (_, title, n) => label(title) + " · " + n + (n === "1" ? " icon" : " icons"));
  if (el.matches("[data-tile-scale]")) return text.replace(/^(.+) · (图块尺寸|Tile size)$/, (_, title) => tileLabel(title) + " · Tile size");
  if (el.matches(".tile-sizing")) return text.replace(/^图块尺寸 · /, "Tile size · ");
  if (el.matches(".material-choice")) return text.replace(/^(.+) · (.+)$/, (_, title, style) => tileLabel(title) + " · " + label(style));
  return text.replace(/^(.+)：(显示在桌面|锁定位置|解锁位置|恢复自动位置|样式|统一样式|位置已锁定|可拖动)$/s,
    (_, title, action) => tileLabel(title) + ": " + label(action));
}

function shortcutTip(row, text) {
  // A file or window tooltip may consist entirely of user content.
  const name = row.getAttribute("aria-label");
  if (!name || !row.draggable || !text.startsWith(name + "\n")) return text;
  return name + text.slice(name.length).replace(/\n(分类|别名|热键)：/g, (_, key) => "\n" + label(key) + ": ");
}

function categoryCount(el, text) {
  return text.replace(/^(.*) · (\d+) 个快捷方式$/s, (_, name, n) =>
    (el.dataset.categoryFilter === "全部" ? label(name) : name) + " · " + n + (n === "1" ? " shortcut" : " shortcuts"));
}

function propertyValue(el, text) {
  const key = el.previousElementSibling?.textContent;
  if (key === "来源" || key === label("来源")) return label(text);
  if (key === "启动次数" || key === label("启动次数")) return message(text);
  if ((key === "最后启动" || key === label("最后启动")) && text === "从未启动") return label(text);
  return text;
}

export function present(el, text, attribute) {
  const tip = attribute === "title" || attribute === "data-tip";
  if (el.hasAttribute("data-gg-i18n")) return label(text);
  if (el.matches(".launcher-result, .launcher-name, .launcher-detail")) {
    const row = el.closest(".launcher-result");
    if (row?.classList.contains("is-quick")) return quickResult(row, el, text, attribute);
    return row && tip ? shortcutTip(row, text) : text;
  }
  if (el.matches(".compact-categories > span")) {
    return el.parentElement.querySelector("select")?.value === "全部" ? label(text) : text;
  }
  if (el.matches(".results-count") && !attribute) {
    return text.replace(/(\d+) 个结果$/, (_, n) => n + (n === "1" ? " result" : " results"));
  }
  if (el.matches("#categoryManageHint") || (tip && el.matches(".filter-chip, #categoryManage"))) return categoryCount(el, text);
  if (el.matches(".shortcut-menu-name")) {
    if (el.parentElement.querySelector("[data-scan-category-pick]")) return label(text);
    return text.replace(/^(.+) · (\d+) 项$/, "$1 · $2 items");
  }
  if (el.matches(".properties-list dd")) return propertyValue(el, text);
  if (el.matches(".data-path, .backup-meta, #outputToggle span") || (tip && el.id === "outputToggle")) {
    if (text === "无目标" && el.matches(".backup-meta[title='']")) return label(text);
    return text === "桌面 MyTestShortcuts" && !el.querySelector("[data-copy]") ? label(text) : text;
  }
  if (tip && el.matches(".scan-category")) return text.replace(/^分类：/, "Category: ");
  if (tip && el.id === "generateButton") {
    return text.replace(/^生成 (\d+) 个文件至 (.*?)(，并加入启动页)?$/s, (_, n, path, add) =>
      "Create " + n + (n === "1" ? " file in " : " files in ") +
      (path === "桌面 MyTestShortcuts" ? label(path) : path) + (add ? " and add to Home" : ""));
  }
  if (attribute === "aria-label" && el.matches("input.row-select, input[data-scan-index]")) return text.replace(/^选择 /, "Select ");
  if (attribute === "aria-label" && el.matches(".dedup-del")) return text.replace(/^清理 /, "Remove ");
  if (attribute && el.matches("[data-restore-backup]")) return text.replace(/^恢复 /, "Restore ");
  if (el.id === "shortcutDialogTitle") {
    const title = dialogTitle(text);
    if (title !== text) builtInDialogs.add(el);
    else builtInDialogs.delete(el);
    return title;
  }
  if (el.matches("#shortcutDialogTitle + p") && !builtInDialogs.has(el.previousElementSibling)) return text;
  if (el.matches(".dialog-field, .dialog-field *, #shortcutDialog button[type=submit]")) {
    const heading = el.closest("form")?.querySelector("#shortcutDialogTitle");
    if (heading && !builtInDialogs.has(heading)) return text;
  }
  if (el.matches("#systemCommandList *, #propertiesTitle + p + p") && Object.hasOwn(commands, text)) return command(text);
  if (el.matches("#shortcutDialogTitle + p, #shortcutDialog button[type=submit]")) {
    if (Object.hasOwn(commands, text)) return command(text);
  }
  if (el.closest(".view-widgets, .view-desktop, .ext-note-settings")) {
    const value = desktopLabel(el, text);
    if (value !== text || el.matches(".smart-source > span, .desktop-heading h1, .desktop-map-widget > span, .smart-tile-row label > span")) return value;
  }
  if (el.matches("textarea, .about-version, .update-notes pre") && !attribute) return text;
  if (text === "启动" && el.matches(".stack > label")) return "On startup";
  return message(text);
}
