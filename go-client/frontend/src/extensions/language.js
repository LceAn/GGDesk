import "./language.css";
import { observeEnglish } from "./locales/dom.js";
import { addEnglish, message } from "./locales/messages.js";

const storageKey = "ggdesk.language";
const zh = "zh-CN";
const en = "en-US";
let active;

export function currentLanguage() {
  return active?.lang ?? zh;
}

export function translate(text) {
  return currentLanguage() === en && typeof text === "string" ? message(text) : text;
}

// addTranslations({ "检查连接": "Check connection" }) returns an unregister
// function. New pages can use translate() or opt individual labels into the DOM pass.
export function addTranslations(entries) {
  const remove = addEnglish(entries);
  active?.refresh();
  return () => {
    if (remove()) active?.refresh();
  };
}

function preference() {
  try {
    return localStorage.getItem(storageKey) === en ? en : zh;
  } catch {
    return zh;
  }
}

export function activate(ctx) {
  if (ctx.signal?.aborted) return () => {};
  active?.dispose(false);
  const html = document.documentElement;
  const original = html.getAttribute("lang");
  let stop;
  const session = { lang: preference(), ctx, refresh, dispose };
  active = session;

  function refresh() {
    stop?.();
    stop = undefined;
    html.lang = session.lang;
    const app = document.getElementById("app");
    if (session.lang === en && app) stop = observeEnglish(app);
  }

  function dispose(redraw = true) {
    if (active !== session) return;
    active = undefined;
    ctx.signal?.removeEventListener("abort", deactivate);
    stop?.();
    if (original === null) html.removeAttribute("lang");
    else html.lang = original;
    if (redraw) ctx.rerender();
  }

  function deactivate() {
    dispose();
  }

  refresh();
  ctx.signal?.addEventListener("abort", deactivate, { once: true });
  return deactivate;
}

export async function mount(root, ctx) {
  if (ctx.signal.aborted) return;
  const english = currentLanguage() === en;
  const section = document.createElement("section");
  section.className = "gg-language";
  section.translate = false;
  // All markup here is static. Never embed the stored value or plugin metadata.
  section.innerHTML = '<h2><i data-lucide="globe"></i>' + (english ? "Display language" : "界面语言") + '</h2>' +
    '<div class="gg-language-options" role="group" aria-label="' + (english ? "Display language" : "界面语言") + '"></div>';
  const options = section.lastElementChild;
  for (const [code, name, region] of [[zh, "简体中文", "中国"], [en, "English", "United States"]]) {
    const button = document.createElement("button");
    button.type = "button";
    button.lang = code;
    button.dataset.language = code;
    button.title = name + " (" + region + ")";
    button.setAttribute("aria-label", button.title);
    button.setAttribute("aria-pressed", String(currentLanguage() === code));
    button.innerHTML = "<span>" + name + "<small>" + region + '</small></span><i data-lucide="check"></i>';
    button.addEventListener("click", () => {
      if (!active || currentLanguage() === code) return;
      active.lang = code;
      let saved = true;
      try {
        localStorage.setItem(storageKey, code);
      } catch {
        saved = false;
      }
      for (const choice of options.children) choice.setAttribute("aria-pressed", String(choice === button));
      active.refresh();
      active.ctx.rerender();
      if (!saved) ctx.toast(code === en ? "Language changed for this session only" : "语言仅在本次运行中生效", "error");
    }, { signal: ctx.signal });
    options.append(button);
  }
  root.replaceChildren(section);
  ctx.icons();
}
