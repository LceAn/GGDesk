// Only host-defined icons and entry points are executable. Third-party
// packages contribute tiles and HTTPS search templates as data.
export const PANEL_PLUGIN = "ggdesk.panels";
export const WIDGET_PLUGIN = "ggdesk.widgets";
export const MATERIALS = { glass: "液态玻璃", solid: "浅色实底", ink: "深色实底", mint: "薄荷绿", clear: "透明" };
const catalog = {
  monitor: ["桌面","activity","System monitor","See CPU, memory and uptime, or pin the monitor to your desktop."],
  collections: ["效率","tags","Tags & folders","Label shortcuts, search by tag or browse folders."],
  edge: ["桌面","panel-left","Edge launcher","Summon recent, frequent, pinned or grouped shortcuts at a screen edge."],
  portable: ["系统","folder-sync","Rules & icon cache","Preview and move scan rules or clear cached icons."],
  archive: ["效率","archive","Shortcut archive","Keep generated shortcuts and verify or restore a batch."],
  notes: ["桌面","notebook-pen","Notes & tasks","Pin notes and tasks separately to the desktop."],
  bookmarks: ["搜索","bookmark","Browser bookmarks","Import browser favorites. Find pages by title, URL or folder."],
  clipboard: ["效率","clipboard-list","Clipboard history","Read text history on demand and reuse local favorites."],
  customize: ["效率","image-plus","Shortcut options","Override an icon, set a working folder or show source labels."],
  insights: ["效率","chart-no-axes-column","Usage & smart sort","Rank apps and categories by how often and how recently you use them."],
  audio: ["系统","volume-2","Volume","Set the default Windows output level or turn mute on and off."],
  language: ["系统","languages","Language","Switch between English and Simplified Chinese."],
  panels: ["桌面","grid-3x3","Desktop groups","Group recent apps, pinned shortcuts and files on the desktop."],
  widgets: ["桌面","layout-dashboard","Widgets","Display a clock, calendar, weather or Bluetooth battery levels."],
  calc: ["搜索","calculator","Calculator & units","Calculate, convert units and copy the result from search."],
  files: ["搜索","file-search","File search","Find files and folders in the local Everything index."],
  switcher: ["搜索","panels-top-left","Window switcher","Find an open window by title or process and switch to it."],
  command: ["搜索","terminal","Run a command","Submit a command to Windows Command Prompt."],
  web: ["搜索","globe","Web search","Open websites with keywords or use a search engine."],
  corners: ["桌面","mouse-pointer-2","Hot corners","Summon the launcher or take an action at a screen corner."],
  ai: ["效率","bot","AI sorting & review","Classify shortcuts or review scan results using your model."],
  system: ["系统","monitor-cog","System actions","Add Windows settings, tools and power controls to the launcher."],
  runas: ["系统","user-round-cog","Run as another user","Run a local app with a different Windows account from its context menu."],
  updates: ["系统","cloud-download","Automatic update checks","Check GitHub for new versions and notify you. Downloads always need your approval."],
  taskbar: ["系统","panel-bottom","Taskbar pinning","Pin or unpin apps from a shortcut’s context menu."],
};
export const pluginAliases = {
  notes:["便签","待办","笔记","notes","todo","tasks"],
  monitor:["系统监视","性能","内存","cpu","memory","monitor"],
  bookmarks:["书签","收藏夹","bookmarks"],
  clipboard:["剪贴板","剪切板","clipboard","clip"],
  audio:["音量","声音","volume","audio"],
  insights:["统计","使用统计","智能排序","排行","usage","stats"],
  customize:["自定义图标","更换图标","图标","工作目录","icons","customize"],
  language:["语言","language","english","英语","中文"],
  edge:["边缘","边缘启动","边缘启动栏","edge bar"],
  portable:["规则迁移","图标缓存","缓存","cache","portable"],
  archive:["归档","快捷方式归档","archive"],
  collections:["标签","文件夹视图","标签与文件夹","tags","collections"],
  panels:["桌面格子","panels"], widgets:["桌面组件","桌面小组件","小组件","widgets"],
  ai:["智能分类","ai分类","ai"], corners:["鼠标边角","corners"],
  updates:["自动检查更新","自动更新","updates"],
  calc:["计算器","换算","calculator","convert"], files:["文件搜索","everything","files"],
  switcher:["切换窗口","切换应用","switcher"], command:["运行命令","command"],
  web:["网页搜索","web search"], system:["系统命令","system actions"],
  runas:["以其他用户身份运行","run as"], taskbar:["固定到任务栏","taskbar"],
};
const categories = { "桌面":"Desktop", "效率":"Productivity", "搜索":"Search", "系统":"System", "社区":"Community" };
const permissions = {
  edge:"启用后检查鼠标位置，读取并启动所选快捷方式", collections:"按目录读取快捷方式，在本机保存标签",
  portable:"读写扫描规则，按确认清理图标缓存", archive:"保存生成的快捷方式副本，按确认还原或删除",
  releases: "在后台向 GitHub 查询版本信息，不自动下载安装",
  metrics: "仅在预览或显示图块时读取 CPU、内存和开机时长",
  desktop: "显示桌面图块", shortcuts: "读取本机快捷方式与启动记录", files: "读取桌面或指定目录的文件名",
  arrange: "确认后整理桌面图标", weather: "按城市联网获取天气", bluetooth: "组件开启时读取连接设备和电量",
  volume: "读取和调节系统默认输出音量", credentials: "由 Windows 验证另一个账户，GGDesk 不接收密码",
  bookmarks: "仅导入主动选择的书签，在本机保存", browser: "调用默认浏览器打开网页",
  clipboard: "确认后读取剪贴板文本；本地收藏由 Windows 加密保存", notes: "在本机保存便签与待办",
  customize: "读取选定的图片和程序目录，保存图标与启动设置", localprefs: "在本机保存界面偏好",
  copy: "按操作复制计算结果", everything: "查询本机 Everything 索引并打开所选文件",
  windows: "读取已打开的窗口标题并切换窗口", shell: "通过命令提示符执行已提交的命令",
  websearch: "提交时用默认浏览器打开搜索地址", system: "执行已选择的系统命令",
  taskbar: "读取和修改任务栏固定项", corners: "开启触发后检查鼠标所在位置", ai: "按配置调用模型，提交名称、程序名和分类",
};
const englishPermissions = {
  edge:"Watch screen edges while enabled, list and launch shortcuts", collections:"Read shortcut folders and store tags locally",
  portable:"Read and write scan rules and clear cache after confirmation", archive:"Archive generated shortcuts, restore or delete after confirmation",
  releases: "Check release information on GitHub without downloading or installing updates",
  metrics: "Read aggregate CPU, memory and uptime while visible",
  desktop:"Display desktop tiles", shortcuts:"Local shortcuts and usage", files:"File names in selected folders",
  arrange:"Arrange desktop icons after confirmation", weather:"Weather by city", bluetooth:"Connected devices and battery",
  volume:"Read and adjust default output volume", credentials:"Windows verifies the account, GGDesk never sees the password",
  bookmarks:"Import chosen bookmarks locally", browser:"Open web pages", clipboard:"Read text after confirmation and encrypt local favorites",
  notes:"Store notes and tasks locally", customize:"Read selected icons and working folders", localprefs:"Save preferences locally",
  copy:"Copy selected results", everything:"Query Everything and open selected files", windows:"Read and switch windows",
  shell:"Run submitted commands", websearch:"Open a search link on submission", system:"Run selected system actions",
  taskbar:"Manage taskbar pins", corners:"Watch cursor position while enabled", ai:"Send names, executable names and categories to your model",
};

export function officialTool(id) {
  const key = id?.startsWith("ggdesk.") ? id.slice(7) : "";
  return Object.hasOwn(catalog,key) ? key : "";
}
export function pluginIcon(id) {
  return catalog[officialTool(id)]?.[1] || "puzzle";
}
export function pluginName(info, lang) {
  return (lang === "en-US" && catalog[officialTool(info.id)]?.[2]) || info.name;
}
export function pluginPermissionText(info, lang) {
  const names = lang === "en-US" ? englishPermissions : permissions;
  const items = (info.permissions || []).map(key => names[key] || key);
  if (info.sites?.length) items.push((lang === "en-US" ? "Search sites: " : "搜索网站：") + info.sites.join(", "));
  return items.join(lang === "en-US" ? "; " : "、");
}
export function pluginViewID(id) {
  const key = officialTool(id);
  if (key === "panels") return "desktop";
  if (key === "updates") return "about";
  if (["widgets","ai","corners"].includes(key)) return key;
  return key ? "tool" : "extension";
}

const pageTools = new Set(["calc","runas","taskbar","monitor","collections","archive","edge","portable","bookmarks","notes","clipboard","customize","insights","audio","language"]);
export function hasToolPage(id) {
  return pageTools.has(officialTool(id));
}

export function hasSidebarPage(id) {
  return hasToolPage(id) || ["desktop","widgets","extension"].includes(pluginViewID(id));
}

const defaultPins = ["ggdesk.notes", "ggdesk.bookmarks", PANEL_PLUGIN, WIDGET_PLUGIN];
export function readPluginPins() {
  try {
    const saved = JSON.parse(localStorage.getItem("ggdesk.plugin-pins.v1"));
    if (Array.isArray(saved)) return new Set(saved.filter(id=>typeof id === "string"));
  } catch {}
  return new Set(defaultPins);
}
export function pluginPin(state,info,esc) {
  const pinned = state.pluginPins?.has(info.id);
  const label = state.lang === "en-US" ? (pinned ? "Unpin from top" : "Pin to top") : (pinned ? "取消置顶" : "在侧栏置顶");
  return `<button type="button" class="plugin-icon ext-pin" data-plugin-pin="${esc(info.id)}" aria-pressed="${Boolean(pinned)}" title="${label}" aria-label="${label}"><i data-lucide="${pinned ? "pin-off" : "pin"}"></i></button>`;
}

function describe(info) {
  const key = officialTool(info.id);
  const [group,icon,name,summary] = catalog[key] || ["社区","puzzle",info.name,info.summary];
  return { group, icon, name, summary, rank: key ? Object.keys(catalog).indexOf(key) : 99 };
}

export function pluginFeatures(info, lang) {
  const key = officialTool(info.id);
  if (lang === "en-US" && key) return catalog[key][3];
  return (info.titles || []).join(lang === "en-US" ? ", " : "、");
}

export function pluginGroup(info, lang) {
  const group = describe(info).group;
  return lang === "en-US" ? categories[group] : group;
}

export function filterPlugins(items, filter, query) {
  const terms = String(query || "").trim().toLowerCase().split(/\s+/);
  return (items || []).filter(({info,installed,enabled,issue}) => {
    const {group,name,summary} = describe(info);
    if (filter === "installed" && !installed || filter === "enabled" && (!installed || !enabled || issue) ||
        filter === "disabled" && (!installed || enabled || issue) || filter === "available" && installed ||
        Object.hasOwn(categories,filter) && group !== filter) return false;
    const text = [info.id, info.name, info.author, info.summary, name, summary, group, categories[group], ...(pluginAliases[officialTool(info.id)] || []), ...(info.titles || [])].join(" ").toLowerCase();
    return terms.every(term => text.includes(term));
  }).sort((a,b) => Number(Boolean(b.issue)) - Number(Boolean(a.issue)) || describe(a.info).rank - describe(b.info).rank);
}

export const isTileColor = value => typeof value === "string" && /^#[0-9a-f]{6}$/i.test(value);

export function tileColorVars(value) {
  if (!isTileColor(value)) return "";
  // Use the same sRGB luminance and transparency-key exception as the native desktop.
  const bg = value.toLowerCase() === "#ff00ff" ? "#ff01ff" : value;
  const channels = [1,3,5].map(offset => {
    const x = parseInt(bg.slice(offset,offset+2),16) / 255;
    return x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
  });
  const l = channels[0]*0.2126 + channels[1]*0.7152 + channels[2]*0.0722;
  return `--tile-fill:${bg};--tile-ink:${l < 0.179 ? "#fff" : "#000"};`;
}

export function tileMaterial(fence, key) {
  const name = fence?.panels?.tiles?.[key]?.style;
  return isTileColor(name) ? name.toLowerCase() : Object.hasOwn(MATERIALS, name) ? name : "glass";
}

export function materialChoice(fence, key, title, esc) {
  const name = tileMaterial(fence, key);
  const tint = isTileColor(name);
  return `<label class="material-choice" data-finish="${tint ? "custom" : name}" style="${tileColorVars(name)}" title="${esc(title)} · ${tint ? name : MATERIALS[name]}">
    <span></span><select data-tile-style="${esc(key)}" aria-label="${esc(title)}：样式">
      ${Object.entries(MATERIALS).map(([id,label]) => `<option value="${id}" ${name === id ? "selected" : ""}>${label}</option>`).join("")}
      ${tint ? `<option value="${name}" selected disabled>${name.toUpperCase()}</option>` : ""}
      <option value="pick">${tint ? "调整颜色…" : "自定义颜色…"}</option>
    </select>
  </label>`;
}

export function materialBar(fence, entry, esc) {
  const id = entry.info.id;
  const tiles = entry.tiles || [];
  const all = tiles.map(tile => tileMaterial(fence, id === PANEL_PLUGIN || id === WIDGET_PLUGIN ? tile.id : id + ":" + tile.id));
  const same = all.length && all.every(name => name === all[0]) ? all[0] : "";
  const custom = isTileColor(same);
  return `<section class="material-bar" role="group" aria-label="${esc(entry.info.name)}：统一样式">
    <h2>统一样式</h2>
    <div class="material-options">
    ${Object.entries(MATERIALS).map(([id,label]) => `<button type="button" data-material="${id}" aria-pressed="${same === id}">
      <span class="material-demo" data-finish="${id}"><i data-lucide="${same === id ? "check" : "palette"}"></i></span>
      <span>${label}</span></button>`).join("")}
    <button type="button" data-material="pick" data-tint="${custom ? same : ""}" aria-pressed="${custom}">
      <span class="material-demo" data-finish="custom" style="${tileColorVars(same)}"><i data-lucide="${custom ? "check" : "palette"}"></i></span>
      <span>自定义</span></button>
    </div></section>`;
}

function pluginRow(entry, state, esc) {
  const {info, installed, enabled, catalog: listed, issue, offline, update} = entry;
  const id = esc(info.id);
  const {group,icon,summary} = describe(info);
  const en = state.lang === "en-US";
  const name = esc(pluginName(info,state.lang));
  const t = (zh,english) => en ? english : zh;
  const working = state.pluginBusy === info.id;
  const disabled = state.pluginBusy ? "disabled" : "";
  const install = issue ? t("修复","Repair") : offline ? t("安装","Install") : t("下载","Download");
  const open = installed && enabled && !issue;
  const caption = {
    web:t("添加搜索","Add search"), system:t("添加命令","Add actions"),
    files:t("搜索","Search"), command:t("输入命令","Compose"), switcher:t("选窗口","Windows"),
  }[officialTool(info.id)] || t("打开","Open");
  const openTitle = caption + " " + name;
  const label = t("启用","Enable") + " " + name;
  const author = officialTool(info.id) ? t(group,categories[group]) : esc(info.author || info.id);
  return `<article class="ext-row" data-plugin-id="${id}" data-group="${group}" data-active="${Boolean(enabled && !issue)}" translate="no">
    <span class="ext-symbol" aria-hidden="true"><i data-lucide="${icon}"></i></span>
    <div class="ext-body">
      <div class="ext-name"><strong>${name}</strong>
        <span>${author}</span>
      </div>
      <p class="${issue ? 'plugin-error' : ''}">${esc(issue || (en ? summary : info.summary))}</p>
    </div>
    <div class="ext-actions">
      ${open ? `<button type="button" class="ext-open" data-plugin-page="${id}" aria-label="${openTitle}" ${disabled}>${caption}<i data-lucide="chevron-right"></i></button>` : ""}
      ${installed && !enabled && !issue ? `<button type="button" class="ext-enable" data-plugin-action="enable" aria-label="${label}" ${disabled}>${t("启用","Enable")}</button>` : ""}
      ${open && hasSidebarPage(info.id) ? pluginPin(state,info,esc) : ""}
      ${update ? `<button data-plugin-action="update" class="plugin-icon" title="${t('更新至','Update to')} v${esc(update.version)}" ${disabled}><i data-lucide="cloud-download"></i></button>` : ""}
      ${info.version ? `<button data-plugin-action="details" class="plugin-icon" title="${t('功能与权限','Permissions')}" aria-label="${name} · ${t('详情','Details')}" ${disabled}><i data-lucide="info"></i></button>` : ""}
      ${installed ? `<button data-plugin-action="uninstall" class="plugin-icon danger-icon" title="${t('卸载','Uninstall')}" aria-label="${t('卸载','Uninstall')} ${name}" ${disabled}><i data-lucide="trash-2"></i></button>` : ""}
      ${installed && !issue ? `<label class="ext-switch" title="${enabled ? t('已启用','Enabled') : t('已停用','Disabled')}">
        <input type="checkbox" role="switch" data-plugin-toggle="${id}" aria-label="${label}" ${enabled ? "checked" : ""} ${disabled}><span></span>
      </label>` : ""}
      ${(!installed || issue) && listed ? `<button class="primary compact" data-plugin-action="install" ${disabled}><i data-lucide="${offline ? "plus" : "cloud-download"}"></i>${working ? "…" : install}</button>` : ""}
    </div>
  </article>`;
}

export function pluginRows(state,esc) {
  const group = filterPlugins(state.plugins, state.pluginGroup, "");
  const scoped = filterPlugins(group, state.pluginFilter || "installed", state.pluginQuery);
  const entries = filterPlugins(scoped, state.pluginStatus, "");
  if (entries.length) return entries.map(entry => pluginRow(entry,state,esc)).join("");
  if (state.pluginError) return "";
  const en = state.lang === "en-US";
  const matches = state.pluginQuery?.trim() && filterPlugins(state.plugins, "all", state.pluginQuery);
  if (matches?.length) {
    const installed = matches.filter(item => item.installed).length;
    const other = !installed && state.pluginFilter !== "available" ? "available"
      : installed === matches.length && state.pluginFilter === "available" ? "installed" : "all";
    const label = other === "installed" ? (en ? "Installed" : "已安装")
      : other === "available" ? (en ? "Discover" : "发现插件") : (en ? "All results" : "全部结果");
    return `<div class="plugin-empty"><i data-lucide="puzzle"></i>${en ? "No matches in this view" : "当前范围没有匹配的插件"}
      <button type="button" class="ghost compact" data-plugin-scope="${other}">${label} (${matches.length})</button></div>`;
  }
  return `<div class="plugin-empty"><i data-lucide="puzzle"></i>${!state.plugins ? (en ? "Loading…" : "正在读取插件…") : (en ? "No matching plugins" : "没有匹配的插件")}
    <button type="button" class="ghost compact" data-plugin-filter="all" data-clear-filter>${en ? "Show all" : "查看全部"}</button></div>`;
}

export function pluginStorePage(state, esc) {
  const items = state.plugins || [];
  const en = state.lang === "en-US";
  const t = (zh,english) => en ? english : zh;
  const filters = [["installed",t("已安装","Installed")],["available",t("发现插件","Discover")],["all",t("全部","All")]];
  const byGroup = Object.entries(categories).filter(([key]) => key !== "社区" || items.some(({info}) => !officialTool(info.id)));
  const tip = t("从 GitHub 刷新插件目录","Refresh catalog from GitHub");
  return `<header class="plugin-head" translate="no">
    <h1>${t("插件","Plugins")}</h1>
    <button class="ghost compact" data-plugin-action="import" ${state.pluginBusy ? "disabled" : ""}><i data-lucide="folder-input"></i>${t("导入插件","Import plugin")}</button>
    <button class="plugin-icon" data-plugin-action="refresh" aria-label="${tip}" title="${tip}" ${state.pluginBusy ? "disabled" : ""}><i data-lucide="refresh-cw"></i></button>
    </header>
    <div class="ext-find-row" translate="no">
      <div class="plugin-scopes" role="group" aria-label="${t('安装状态','Status')}">
        ${filters.map(([value,label])=>`<button type="button" data-plugin-scope="${value}" aria-pressed="${(state.pluginFilter || 'installed')===value}">
          ${label}<span>${filterPlugins(items,value,"").length}</span></button>`).join("")}
      </div>
      <label class="ext-find"><i data-lucide="search"></i><input id="pluginSearch" type="search" value="${esc(state.pluginQuery || '')}" placeholder="${t('搜索插件或功能','Find plugins and features')}" aria-label="${t('搜索插件','Find plugins')}" autocomplete="off" spellcheck="false"></label>
    </div>
    <div class="plugin-filters" role="group" aria-label="${t('分类','Categories')}" translate="no">
      ${[["all","All"],...byGroup].map(([key,english])=>`<button data-plugin-filter="${key}" aria-pressed="${(state.pluginGroup || 'all')===key}">${t(key==="all"?"全部":key,english)}</button>`).join("")}
      ${state.pluginFilter !== "available" ? `<select id="pluginStatus" aria-label="${t('启用状态','Activation')}">
        ${[["all",t("全部状态","Any status")],["enabled",t("已启用","Enabled")],["disabled",t("已停用","Disabled")]].map(([key,label])=>
          `<option value="${key}" ${state.pluginStatus===key ? 'selected' : ''}>${label}</option>`).join("")}
      </select>` : ""}
    </div>
    ${state.pluginError ? `<p class="plugin-error" role="alert">${esc(state.pluginError)}</p>` : ""}
    <div class="ext-list">${pluginRows(state,esc)}</div>`;
}

const shortLabels = {
  "zh-CN": {insights:"统计与智能排序", runas:"以其他用户运行"},
  "en-US": {insights:"Usage & sort", runas:"Run as user", bookmarks:"Bookmarks", portable:"Rules & cache",
    taskbar:"Taskbar pins", archive:"Archive", clipboard:"Clipboard", customize:"Icon & path", calc:"Calculator"},
};

export function pluginNav(state, esc) {
  const pinned = id => Boolean(state.pluginPins?.has(id));
  return (state.plugins || []).filter(({installed,enabled,info,issue}) => installed && enabled && !issue && hasSidebarPage(info.id))
    .sort((a,b) => Number(pinned(b.info.id)) - Number(pinned(a.info.id)) || describe(a.info).rank - describe(b.info).rank)
    .map(({info}) => {
      const active = state.pluginID === info.id && state.view === pluginViewID(info.id);
      const name = esc(pluginName(info,state.lang));
      const short = shortLabels[state.lang || "zh-CN"]?.[officialTool(info.id)] || name;
      const top = pinned(info.id);
      const title = top ? name + (state.lang === "en-US" ? " · Pinned" : " · 已置顶") : name;
      return `<button class="settings-tab plugin-tab ${active ? "active" : ""}" data-plugin-page="${esc(info.id)}" aria-current="${active ? "page" : "false"}" title="${title}" aria-label="${name}">
        <span class="settings-tab-icon" aria-hidden="true"><i data-lucide="${pluginIcon(info.id)}"></i></span>
        ${top ? '<i class="plugin-pinned" data-lucide="pin"></i>' : ""}
        <span>${short}</span></button>`;
    }).join("");
}
