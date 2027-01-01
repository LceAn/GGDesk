// Supplement filterSettings *after* it handles the input. Its Chinese terms
// and plugin matches remain authoritative; only reveal additional matches.
const terms = {
  settings: "常规 general startup launch sign in login background autostart auto start window minimize close quit tray position cursor display always on top focus blur hide show theme appearance dark light mode glass icon size labels desktop icons search engine sort layout top menu side minimal keyboard shortcuts hotkeys hot key panel toggle logo",
  appearance: "首页主题 home theme appearance wallpaper background photo image picture opacity color colour tint accent transparency radius corners padding layout glass clear liquid frosted rich luminous logo blur saturation material surface icon base spacing shadow",
  library: "快捷方式 shortcuts library manage apps categories category name aliases tags classify sort move remove delete",
  scan: "扫描程序 scan apps programs directory folder file path generate create shortcut start menu store desktop migration migrate snapshot restore icons sources results output links",
  dedup: "清理去重 duplicates dedup cleanup clean remove similar names",
  rules: "扫描规则 scan rules filter path ignore folder exclude file size blacklist blocklist runtime uninstaller",
  plugins: "插件 plugins extensions install download desktop groups widgets clock calendar weather bluetooth language localization english chinese 语言",
  corners: "鼠标边角 hot corners mouse pointer action hover delay trigger",
  ai: "AI 模型 ai model api key endpoint token cloud local smart sorting classify classification connection",
  data: "数据管理 data management database maintenance backup back up restore recovery export import logs config reset broken missing cleanup repair",
  about: "关于 about version check for updates upgrade download github releases open source quit",
  "ggdesk.language": "语言 language localization english chinese 中文 英文",
};

export function matchesSetting(id, query, title = "") {
  if (!Object.hasOwn(terms, id)) return false;
  const words = (title + " " + terms[id]).toLowerCase();
  return query.trim().toLowerCase().split(/\s+/).every(part => words.includes(part));
}

export function extendSearch(input) {
  const nav = input.closest(".settings-nav");
  if (!nav || !input.value.trim()) return;
  for (const button of nav.querySelectorAll(".settings-tab[hidden]")) {
    const id = button.dataset.settingsView || button.dataset.pluginPage;
    if (!matchesSetting(id, input.value, button.textContent)) continue;
    button.hidden = false;
    const group = button.closest(".settings-group");
    if (group) group.hidden = false;
    const empty = nav.querySelector(".settings-no-match");
    if (empty) empty.hidden = true;
  }
}
