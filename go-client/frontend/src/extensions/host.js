import { hasToolPage, filterPlugins, pluginAliases, officialTool, pluginGroup, pluginName, pluginIcon, pluginPin } from "../plugins.js";

// Package IDs never become module paths. These are separate chunks; loading
// the launcher does not initialize a page, audio polling or clipboard access.
const loaders = {
  ai: () => import("./assistant.js"),
  bookmarks: () => import("./bookmarks.js"),
  notes: () => import("./notes.js"),
  monitor: () => import("./monitor.js"),
  audio: () => import("./audio.js"),
  clipboard: () => import("./clipboard.js"),
  customize: () => import("./customize.js"),
  insights: () => import("./insights.js"),
  language: () => import("./language.js"),
  edge: () => import("./edge.js"),
  portable: () => import("./portable.js"),
  archive: () => import("./archive.js"),
  collections: () => import("./collections.js"),
  calc: () => import("./calculator.js"),
  runas: () => import("./shortcut-actions.js"),
  taskbar: () => import("./shortcut-actions.js"),
};

export const enabled = (state, tool) => Boolean(state.plugins?.some(p =>
  p.info.id === "ggdesk." + tool && p.enabled && !p.issue));

export function pluginSearches(plugins) {
  const providers = [];
  for (const pkg of plugins || []) {
    if (!pkg.enabled || pkg.issue) continue;
    for (const item of pkg.searches || []) {
      const site = new URL(item.url).hostname;
      providers.push({ id: 500000 + providers.length, name: item.title, site, url:item.url, keywords:[item.keyword] });
    }
  }
  return providers;
}

export function extensionFrame(entry,state,esc) {
  const info = entry.info;
  const back = state.lang === "en-US" ? "Back to plugins" : "返回插件";
  return `<header class="ext-header" translate="no">
    <button class="plugin-icon" data-settings-view="plugins" title="${back}" aria-label="${back}"><i data-lucide="arrow-left"></i></button>
    <h1>${esc(pluginName(info,state.lang))}</h1>
    <div class="ext-header-tools"></div>
    ${pluginPin(state,info,esc)}
  </header>
  <div class="ext-page" data-tool="${esc(info.id)}" aria-busy="true"></div>`;
}

export function extensionHost(state, helpers) {
  let language, shutdownLanguage;
  let page, generation = 0;
  const redraw = () => {
    state.lang = language?.currentLanguage() || "zh-CN";
    helpers.rerender();
  };
  const stop = () => {
    page?.abort();
    page = undefined;
  };
  async function sync() {
    const stamp = ++generation;
    if (!enabled(state,"language")) {
      shutdownLanguage?.();
      language = shutdownLanguage = undefined;
    } else if (!language) {
      const module = await loaders.language();
      if (stamp !== generation) return;
      language = module;
      shutdownLanguage = module.activate({rerender:redraw});
    }
    state.lang = language?.currentLanguage() || "zh-CN";
  }
  async function mount(root,entry,itemID="",review=null) {
    stop();
    if (!root || !entry?.enabled || entry.issue) return;
    const id = entry.info.id;
    const key = officialTool(id);
    if ((!hasToolPage(id) && key !== "ai") || !loaders[key]) return;
    const controller = new AbortController();
    page = controller;
    const {signal} = controller;
    const ctx = {
      ...helpers, signal, id, itemID, lang:state.lang, entry,
      controls:root.parentNode.querySelector(".ext-header-tools"),
      api(name,...args) {
        if (signal.aborted || !enabled(state,key)) return Promise.reject(new Error("插件已停用"));
        return helpers.api(name,...args);
      },
      toast(...args) { if (!signal.aborted) helpers.toast(...args); },
    };
    try {
      const module = await loaders[key]();
      if (signal.aborted) return;
      if (review && key === "ai") await module.review(root,ctx,review.items,review.onExclude);
      else await module.mount(root,ctx);
      if (!signal.aborted) {
        if (entry.tiles?.length) helpers.drawToolTiles();
        helpers.icons();
      }
    } catch (error) {
      if (!signal.aborted) {
        controller.abort();
        const problem = document.createElement("p");
        problem.className = "plugin-error";
        problem.role = "alert";
        problem.textContent = helpers.error(error);
        root.replaceChildren(problem);
      }
    } finally {
      if (!signal.aborted || page === controller) root.removeAttribute("aria-busy");
    }
  }
  return { stop, sync, mount };
}

export function pluginActions(state,query) {
  const text = query.trim().toLowerCase();
  const result = [];
  const browse = /^[!！]/.test(text);
  const term = browse ? text.slice(1).trim() : text;
  const matches = browse ? new Set(filterPlugins(state.plugins, "enabled", term).map(p => p.info.id)) : null;
  const action = (info, id, itemID = "") => ({
    id, name:pluginName(info,state.lang), symbol:pluginIcon(info.id),
    group:pluginGroup(info), detail:pluginGroup(info,state.lang),
    quick:{kind:"plugin",plugin:info.id,itemID},
  });
  const en = state.lang === "en-US";
  for (const [i,[key,aliases]] of Object.entries(pluginAliases).entries()) {
    if (browse ? !matches.has("ggdesk."+key) : !aliases.includes(term) || !enabled(state,key)) continue;
    const info = state.plugins.find(p => p.info.id === "ggdesk."+key).info;
    result.push(action(info,-1000-i,key === "notes" && ["待办","todo","tasks"].includes(term) ? "tasks" : ""));
  }
  if (browse) {
    for (const {info} of state.plugins || []) {
      if (matches.has(info.id) && !officialTool(info.id)) result.push(action(info,-4000000-result.length));
    }
  }
  if (enabled(state,"audio")) {
    const match = /^(?:音量|volume|vol)\s*([+-]?)(\d{1,3})%?$/.exec(text);
    const value = Number(match?.[2]);
    if (value <= 100) {
      const relative = match[1] !== "";
      const amount = match[1] === "-" ? -value : value;
      const label = relative ? (en ? "Adjust volume" : "调整音量") : (en ? "Set volume" : "设置音量");
      result.unshift({id:-121,name:`${label} ${match[1]}${value}%`,symbol:"volume-2",quick:{kind:"audio",method:relative?"AdjustAudioVolume":"SetAudioVolume",value:amount}});
    }
    if (["静音","取消静音","mute","unmute"].includes(text)) {
      const muted = text === "静音" || text === "mute";
      result.unshift({id:-122,name:en?(muted?"Mute":"Unmute"):(muted?"静音":"取消静音"),symbol:muted?"volume-x":"volume-2",quick:{kind:"audio",method:"SetAudioMuted",value:muted}});
    }
  }
  return result;
}

export function bookmarkResults(rows,term) {
  return (rows || []).map(({title,url,folder},i) => ({
    id:-3000000-i, name:title, tooltip:url, detail:folder || new URL(url).hostname, symbol:"bookmark",
    matchTerm:term, quick:{kind:"bookmark",value:url},
  }));
}
