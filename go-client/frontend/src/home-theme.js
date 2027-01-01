import "./home-theme.css";
import dawn from "./assets/images/desktop-landscape.png";
import coast from "./assets/images/home-coast.jpg";
import dusk from "./assets/images/home-dusk.jpg";
import { LoadHomeWallpaper, SaveHomeTheme, SetLauncherCorners } from "../wailsjs/go/main/App";
import {
  ORIGINAL, BACKGROUNDS, FITS, INKS, BASES, MATERIALS, CORNERS, LIMITS,
  preset, readTheme, sameTheme, inkForColor, sampleWallpaper, resolvedInk,
  GLASS_RECIPES, applyGlass, glassRecipe, glassOptics,
} from "./home-theme-model.js";

const images = { dawn, coast, dusk };
const accents = ["#1a73e8", "#6952c9", "#b63f7b", "#f29945", "#167c5a", "#77ebd8", "#324260"];
const solidColors = ["#e1eaf6", "#e7e1f8", "#fae0e6", "#ffeddb", "#e2f1ea", "#224b50", "#20232b"];
const positions = ["左上", "上方", "右上", "左侧", "中心", "右侧", "左下", "下方", "右下"];
const tabs = { background: ["images", "背景"], surface: ["layers", "材质"], icons: ["layout-grid", "图标"] };
const icon = name => `<i data-lucide="${name}"></i>`;
const demoApps = [
  ["globe", "浏览器", "#196bdc"], ["folder", "文件", "#d8870b"], ["film", "视频", "#e04a65"],
  ["terminal", "终端", "#354355"], ["images", "照片", "#178671"], ["calendar-days", "日历", "#ce4846"],
  ["file-text", "文档", "#246cca"], ["calculator", "计算器", "#5c64a8"], ["settings", "设置", "#667483"],
  ["search", "搜索", "#108781"],
];

// 输入图只在编辑器中解码一次。统一方向并缩小，避免保存文件路径、EXIF 或超大位图。
async function preparePhoto(file) {
  if (!["image/jpeg", "image/png", "image/webp", "image/bmp", "image/avif"].includes(file.type)) {
    throw new Error("请选择 JPG、PNG、WebP、AVIF 或 BMP 图片");
  }
  if (file.size > 32 * 1024 * 1024) throw new Error("原图超过 32 MB，请选择较小的图片");
  const bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d", {alpha: false, willReadFrequently: true});
  try {
    const scale = Math.min(1, 3200 / Math.max(bitmap.width, bitmap.height), Math.sqrt(9_800_000 / (bitmap.width * bitmap.height)));
    canvas.width = Math.max(1, Math.round(bitmap.width * scale));
    canvas.height = Math.max(1, Math.round(bitmap.height * scale));
    ctx.fillStyle = "#e1eaf6";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  } finally {
    bitmap.close();
  }
  let url = canvas.toDataURL("image/jpeg", 0.91);
  if (url.length > 10 * 1024 * 1024) url = canvas.toDataURL("image/jpeg", 0.78);
  if (!url.startsWith("data:image/jpeg;base64,")) throw new Error("图片转换失败");
  const sample = document.createElement("canvas");
  sample.width = sample.height = 16;
  const pixel = sample.getContext("2d");
  pixel.imageSmoothingQuality = "high";
  pixel.drawImage(canvas, 0, 0, 16, 16);
  const pixels = pixel.getImageData(0, 0, 16, 16).data;
  canvas.width = 0;
  return { url, ...sampleWallpaper(pixels) };
}

function setPaper(el, url) {
  if (!el || el._paper === url) return;
  el._paper = url;
  el.style.setProperty("--home-image", url ? `url("${url}")` : "none");
}

function paint(el, t, photo, dark, preview = false) {
  el.dataset.home = t.background;
  el.dataset.material = t.material;
  el.dataset.ink = resolvedInk(t, dark);
  el.dataset.base = t.base;
  el.dataset.shadow = String(t.shadow);
  el.dataset.corners = t.corners;
  el.dataset.fit = t.fit;
  const image = t.background === "photo" ? photo : images[t.background] || "";
  setPaper(el, image);
  el.style.setProperty("--scene-image", image ? "var(--home-image)" : "none");
  el.style.setProperty("--scene-bg", t.background === "solid" ? t.color : el.dataset.ink === "light" ? "#242a31" : "#dfe5ec");
  const scale = preview ? 0.5 : 1;
  const {haze, spread, shine} = glassOptics(t);
  const props = {
    accent: t.accent, "on-accent": inkForColor(t.accent) === "dark" ? "#091425" : "#ffffff",
    color: t.color, opacity: t.opacity / 100, tint: t.tint / 100,
    size: {cover:"cover", contain:"contain", stretch:"100% 100%", center:"auto", tile:`${t.tileWidth}% auto`}[t.fit],
    position: t.fit === "tile" ? "0 0" : `${t.position % 3 * 50}% ${Math.floor(t.position / 3) * 50}%`,
    repeat: t.fit === "tile" ? "repeat" : "no-repeat",
    blur: `${t.blur * scale}px`, saturation: `${t.saturation}%`,
    density: `${t.density}%`, frost: `${t.frost * scale}px`, haze: `${haze}%`,
    inset: `${t.inset * scale}px`, gleam: shine, spread: `${spread * scale}px`,
    radius: `${t.radius * scale}px`, "icon-radius": `${t.iconRadius * scale}px`,
    gap: `${t.spacing * scale}px`,
  };
  for (const [key, value] of Object.entries(props)) el.style.setProperty(`--home-${key}`, value);
}

function choices(key, label, options) {
  return `<div class="ht-row"><span>${label}</span>
    <div class="ht-segments" role="group" aria-label="${label}">
      ${Object.entries(options).map(([value, name]) =>
        `<button type="button" data-ht="${key}" value="${value}">${name}</button>`).join("")}
    </div></div>`;
}

function range(key, label) {
  const [min, max] = LIMITS[key];
  return `<label class="ht-row ht-range"><span>${label}</span>
    <input data-ht="${key}" type="range" min="${min}" max="${max}" aria-label="${label}">
    <output data-output="${key}"></output></label>`;
}

function colors(key, label, options) {
  return `<div class="ht-colors" role="group" aria-label="${label}"><span>${label}</span>
    ${key === "accent" ? `<button type="button" data-ht="accent" class="ht-match" aria-label="取自背景图片" title="取自背景图片" hidden>${icon("check")}</button>` : ""}
    ${options.map(value => `<button type="button" data-ht="${key}" value="${value}" style="--swatch:${value};color:${inkForColor(value) === "light" ? "#fff" : "#182131"}" aria-label="${value}" title="${value}">${icon("check")}</button>`).join("")}
    <label class="ht-custom" title="自定义${label}">${icon("palette")}<input type="color" data-ht="${key}" aria-label="自定义${label}"></label>
  </div>`;
}

function dropDown(key, label, options) {
  return `<label class="ht-row ht-select"><span>${label}</span><select data-ht="${key}" aria-label="${label}">
    ${Object.entries(options).map(([value, name]) => `<option value="${value}">${name}</option>`).join("")}
  </select></label>`;
}

function previewMarkup(state, esc, iconKey, brandLogo) {
  const apps = state.shortcuts.filter(item => !item.quick && state.iconCache[iconKey(item)]).slice(0, 10);
  const labels = ["全部", ...state.categories.filter(x => x !== "全部" && x !== "默认").slice(0, 2)];
  if (labels.length === 1) labels.push("办公", "常用");
  return `<div class="ht-preview" data-layout="${state.layout}" aria-label="首页预览">
    <div class="ht-top" aria-hidden="true">
      ${brandLogo("ui","ht-mark")}
      ${icon("settings")}${state.keepSearch ? `<span class="ht-search">${icon("search")}</span>` : icon("search")}
      <span></span>${icon("minus")}${icon("maximize-2")}${icon("x")}
    </div>
    <div class="ht-screen" aria-hidden="true">
      <div class="ht-bar">${labels.map(label => `<span>${esc(label)}</span>`).join("")}${icon("arrow-down-up")}</div>
      <div class="ht-grid" style="--demo-size:${Math.round(state.iconSize / 2)}px">
        ${demoApps.map(([glyph, name, color], i) => {
          const item = apps[i];
          const art = item ? `<img alt="" src="${esc(state.iconCache[iconKey(item)])}">` :
            `<span style="--demo-color:${color}">${icon(glyph)}</span>`;
          return `<div class="ht-tile"><div>${art}</div>${state.hideLabels ? "" : `<small>${esc(item?.name || name)}</small>`}</div>`;
        }).join("")}
      </div>
    </div>
  </div>`;
}

function glassChoices() {
  return `<div class="ht-recipes" role="group" aria-label="玻璃效果">
    ${Object.entries(GLASS_RECIPES).map(([id,{label}]) => `
      <button type="button" data-ht-glass="${id}" aria-pressed="false">
        <span class="ht-glass-swatch" aria-hidden="true"></span>
        <span>${label}</span>${icon("check")}
      </button>`).join("")}
  </div>`;
}

function editorMarkup() {
  return `<section class="ht-controls">
    <div class="ht-tabs" role="tablist" aria-label="外观细节">
      ${Object.entries(tabs).map(([id, [glyph, label]]) => `<button type="button" role="tab" id="ht-tab-${id}" aria-controls="ht-${id}" data-ht-tab="${id}">${icon(glyph)}${label}</button>`).join("")}
    </div>
    <div role="tabpanel" id="ht-background" aria-labelledby="ht-tab-background">
      <div class="ht-row ht-source">
        <input type="file" id="homePhoto" hidden accept="image/jpeg,image/png,image/webp,image/bmp,image/avif">
        <button type="button" class="ghost" data-ht-action="browse">${icon("folder-open")}<span>选择本地图片</span></button>
        <button type="button" class="ht-remove" data-ht-action="remove" title="移除背景副本" aria-label="移除背景副本">${icon("trash-2")}</button>
      </div>
      <p class="ht-warning" role="status" hidden></p>
      <div data-ht-show="glass">${range("tint", "底色浓度")}</div>
      <div data-ht-show="solid">${colors("color", "背景色", solidColors)}</div>
      <div data-ht-show="picture">
        ${dropDown("fit", "图片适配", FITS)}
        <div data-ht-show="tile">${range("tileWidth", "平铺宽度")}</div>
        <div class="ht-row ht-anchor" data-ht-show="anchor"><span>画面位置</span>
          <div class="ht-anchors" role="group" aria-label="画面位置">
            ${positions.map((title, i) => `<button data-ht="position" type="button" title="${title}" aria-label="${title}" value="${i}"></button>`).join("")}
          </div>
        </div>
        ${range("opacity", "图片不透明度")}
        ${range("blur", "背景模糊")}
        ${range("saturation", "饱和度")}
      </div>
      ${choices("ink", "文字颜色", INKS)}
    </div>
    <div role="tabpanel" id="ht-surface" aria-labelledby="ht-tab-surface">
      ${choices("material", "窗口材质", MATERIALS)}
      <div data-ht-show="glassControls">
        ${range("frost", "磨砂强度")}${range("density", "材质浓度")}
        ${range("gleam", "边缘高光")}
      </div>
      ${dropDown("corners", "窗口圆角 · Windows 11", CORNERS)}
      ${range("radius", "控件圆角")}
      ${range("inset", "内容边距")}
    </div>
    <div role="tabpanel" id="ht-icons" aria-labelledby="ht-tab-icons">
      ${choices("base", "图标底板", BASES)}
      ${range("iconRadius", "底板圆角")}
      ${range("spacing", "图标间距")}
      <label class="ht-row ht-check rule-toggle"><span>图标投影</span><input type="checkbox" data-ht="shadow"></label>
      <label class="ht-row ht-check rule-toggle"><span>显示 GGDesk Logo</span><input type="checkbox" role="switch" id="settingShowLogo"></label>
    </div>
  </section>`;
}

export function bindHomeTheme(app, { state, esc, iconKey, brandLogo, showToast, readableError, setView }) {
  let saved = { ...ORIGINAL };
  let draft = { ...saved };
  let tab = "surface";
  let savedURL = "", pendingURL = "", failedPhoto = "", loading = "";
  let saving = false, decoding = false, previewing = false;
  let lastCorners = "";
  const dirty = () => !sameTheme(saved, draft) || Boolean(pendingURL);
  const root = () => app.querySelector(".home-themes");
  const dark = () => state.theme === "dark";

  function apply() {
    const active = previewing ? draft : saved;
    paint(app, active, previewing ? pendingURL || savedURL : savedURL, dark());
    if (lastCorners !== active.corners) {
      lastCorners = active.corners;
      SetLauncherCorners(active.corners).then(applied => {
        if (!applied && lastCorners === active.corners) lastCorners = "";
      }).catch(() => { lastCorners = ""; });
    }
  }

  function preview(enabled) {
    if (enabled === previewing) return;
    previewing = enabled;
    app.toggleAttribute("data-theme-preview", enabled);
    apply();
  }

  function previewBar() {
    if (!previewing) return "";
    return `<div class="ht-preview-actions" role="group" aria-label="主题预览">
      <button type="button" class="ghost" data-ht-action="back">${icon("arrow-left")}继续编辑</button>
      <button type="button" class="primary" data-ht-action="apply" ${dirty() ? "" : "disabled"}>${icon("check")}应用主题</button>
    </div>`;
  }

  function bindPreview() {
    const bar = app.querySelector(".ht-preview-actions");
    if (!bar) return;
    app.querySelector(".titlebar").inert = true;
    bar.addEventListener("click", click);
    bar.querySelector("button").focus({preventScroll:true});
  }

  async function fetchPhoto() {
    const id = saved.photo;
    if (!id || loading === id || savedURL || failedPhoto === id) return;
    loading = id;
    try {
      const url = await LoadHomeWallpaper(id);
      if (id !== saved.photo) return;
      if (!/^data:image\/jpeg;base64,[A-Za-z0-9+/]+=*$/.test(url)) throw new Error();
      savedURL = url;
      apply();
    } catch {
      if (id === saved.photo) failedPhoto = id;
    } finally {
      if (loading === id) loading = "";
      sync();
    }
  }

  function restore(raw) {
    if (saving) return;
    const editing = dirty();
    const next = readTheme(raw);
    if (next.photo !== saved.photo) savedURL = failedPhoto = "";
    saved = next;
    if (!editing) draft = { ...saved };
    apply();
    if (saved.background === "photo" || root()) fetchPhoto();
    sync();
  }

  function page() {
    return `<section class="home-themes">
      <header class="page-header">
        <h1>首页主题</h1>
        <div class="page-header-actions">
          <button type="button" class="ht-revert" data-ht-action="discard" title="撤销未应用的修改" aria-label="撤销未应用的修改">${icon("undo-2")}</button>
          <button type="button" class="ht-revert" data-ht-action="preview" title="原尺寸预览" aria-label="原尺寸预览">${icon("eye")}</button>
          <button type="button" class="ghost" data-ht-action="reset">${icon("rotate-ccw")}<span>恢复默认</span></button>
          <button type="button" class="primary" data-ht-action="apply">${icon("check")}<span>应用主题</span></button>
        </div>
      </header>
      <div class="ht-workspace">
        <section class="ht-stage">
          ${previewMarkup(state, esc, iconKey, brandLogo)}
          ${glassChoices()}
          <div class="ht-presets" role="group" aria-label="主题预设">
            ${Object.entries(BACKGROUNDS).map(([id, name]) =>
              `<button type="button" data-ht="background" value="${id}">
                <span class="ht-sample">${id === "photo" ? icon("plus") : ""}<span>${icon("check")}</span></span>
                <span>${name}</span>
              </button>`).join("")}
          </div>
          ${colors("accent", "强调色", accents)}
        </section>
        ${editorMarkup()}
      </div>
    </section>`;
  }

  function sync() {
    const view = root();
    if (!view) return;
    const busy = decoding || saving;
    const photo = pendingURL || (draft.photo && savedURL);
    const hasPhoto = Boolean(pendingURL || draft.photo);
    const broken = !pendingURL && (draft.photo ? failedPhoto === draft.photo : draft.background === "photo");
    const picture = !["glass", "solid"].includes(draft.background);
    const visible = {
      glass: draft.background === "glass", solid: draft.background === "solid", picture,
      tile: draft.fit === "tile", anchor: !["tile", "stretch"].includes(draft.fit), glassControls: draft.material !== "flat",
    };
    view.querySelectorAll("[data-ht-show]").forEach(el => { el.hidden = !visible[el.dataset.htShow]; });
    view.querySelector(".ht-preview").dataset.logo = String(state.showLogo);
    view.querySelector("#settingShowLogo").checked = state.showLogo;
    const recipe = glassRecipe(draft);
    for (const btn of view.querySelectorAll("[data-ht-glass]")) {
      btn.disabled = busy;
      btn.setAttribute("aria-pressed", String(recipe === btn.dataset.htGlass));
    }
    const match = view.querySelector(".ht-match");
    match.hidden = draft.background !== "photo" || !draft.photoAccent || !photo;
    match.value = draft.photoAccent;
    if (!match.hidden) {
      match.style.setProperty("--swatch", draft.photoAccent);
      match.style.color = inkForColor(draft.photoAccent) === "light" ? "#fff" : "#182131";
    }
    for (const btn of view.querySelectorAll("[data-ht-tab]")) {
      const selected = btn.dataset.htTab === tab;
      btn.setAttribute("aria-selected", String(selected));
      btn.tabIndex = selected ? 0 : -1;
      view.querySelector("#" + btn.getAttribute("aria-controls")).hidden = !selected;
    }
    view.querySelectorAll("[data-ht]").forEach(control => {
      const key = control.dataset.ht;
      control.disabled = busy || (key === "iconRadius" && draft.base === "none");
      if (control.tagName === "BUTTON") {
        control.setAttribute("aria-pressed", String(control.value === String(draft[key])));
      } else if (control.type === "checkbox") {
        control.checked = draft[key];
      } else {
        if (control.value !== String(draft[key])) control.value = draft[key];
        if (control.type === "range") {
          const [min, max] = LIMITS[key];
          control.style.setProperty("--progress", `${100 * (draft[key] - min) / (max - min)}%`);
        }
        if (control.type === "color") {
          control.parentElement.style.setProperty("--swatch", draft[key]);
          control.parentElement.style.color = inkForColor(draft[key]) === "dark" ? "#182131" : "#fff";
        }
      }
    });
    view.querySelectorAll("[data-output]").forEach(el => {
      const key = el.dataset.output;
      el.value = key === "frost" && !picture
        ? Math.round(draft.frost * 100 / LIMITS.frost[1]) + "%"
        : draft[key] + LIMITS[key][2];
      if (key === "frost") view.querySelector('input[data-ht="frost"]').setAttribute("aria-valuetext", el.value);
    });
    for (const [key, url] of Object.entries({...images, photo})) {
      const sample = view.querySelector(`.ht-presets [value="${key}"] .ht-sample`);
      setPaper(sample, url);
      sample.classList.toggle("has-image", Boolean(url));
    }
    view.querySelector(".ht-presets [value=solid]").style.setProperty("--sample-color", draft.background === "solid" ? draft.color : preset("solid").color);
    const action = name => view.querySelector(`[data-ht-action="${name}"]`);
    action("remove").hidden = !hasPhoto;
    for (const name of ["reset", "remove", "browse"]) action(name).disabled = busy;
    action("browse").querySelector("span").textContent = decoding ? "处理图片中…" : hasPhoto ? "更换本地图片" : "选择本地图片";
    view.toggleAttribute("data-dirty", dirty());
    action("apply").disabled = busy || !dirty() || (draft.background === "photo" && !photo);
    action("preview").disabled = busy || (draft.background === "photo" && !photo);
    action("apply").querySelector("span").textContent = saving ? "正在应用…" : "应用主题";
    action("discard").disabled = busy || !dirty();
    const warning = view.querySelector(".ht-warning");
    warning.hidden = !broken;
    warning.textContent = broken ? "背景副本已丢失或损坏，请重新选图或移除。" : "";
    paint(view.querySelector(".ht-preview"), draft, photo, dark(), true);
  }

  async function save() {
    if (saving || decoding || !dirty()) return;
    saving = true;
    const applyButton = app.querySelector(".ht-preview-actions [data-ht-action=apply]");
    if (applyButton) applyButton.disabled = true;
    sync();
    try {
      const raw = await SaveHomeTheme(JSON.stringify(draft), pendingURL);
      saved = readTheme(raw);
      if (state.settings?.settings) state.settings.settings.launcher_theme = raw;
      if (pendingURL || !saved.photo) savedURL = pendingURL;
      draft = { ...saved };
      pendingURL = failedPhoto = "";
      apply();
      if (state.view === "appearance" || previewing) await setView("quick");
      showToast("已应用首页主题");
    } catch (err) {
      showToast(readableError(err), "error");
    } finally {
      saving = false;
      if (applyButton) applyButton.disabled = !dirty();
      sync();
    }
  }

  async function selectFile(input) {
    const file = input.files?.[0];
    input.value = "";
    if (!file || saving || decoding) return;
    decoding = true;
    sync();
    try {
      const { url, ink, accent } = await preparePhoto(file);
      pendingURL = url;
      draft = { ...draft, background: "photo", photo: "", photoInk: ink, photoAccent: accent, ink: "auto" };
      if (draft.opacity === ORIGINAL.opacity) draft.opacity = 78;
      tab = "background";
    } catch (err) {
      showToast(err instanceof DOMException ? "图片解码失败，请检查文件" : readableError(err), "error");
    } finally {
      decoding = false;
      sync();
    }
  }

  function click(event) {
    const btn = event.target.closest("button");
    if (!btn || btn.disabled || saving || decoding) return;
    const {ht: key, htAction: action, htTab, htGlass} = btn.dataset;
    const value = btn.value;
    if (action === "preview") return setView("quick", {previewTheme:true});
    if (action === "back") return setView("appearance");
    if (htTab) tab = htTab;
    if (action === "browse" || (key === "background" && value === "photo" && !pendingURL && (!savedURL || !draft.photo))) {
      root().querySelector("#homePhoto").click();
      return;
    }
    if (action === "apply") return save();
    if (htGlass) {
      draft = applyGlass(draft,htGlass);
      tab = "surface";
    } else if (action === "discard") {
      draft = { ...saved };
      pendingURL = "";
    } else if (action === "reset") {
      draft = { ...preset(ORIGINAL.background, draft), corners: ORIGINAL.corners };
      tab = "surface";
    } else if (action === "remove") {
      pendingURL = "";
      if (draft.background === "photo") draft = preset(ORIGINAL.background, draft);
      draft.photo = "";
      draft.photoInk = "light";
      draft.photoAccent = "";
    } else if (key === "background") {
      if (value !== draft.background) draft = preset(value, draft);
      tab = value === "glass" ? "surface" : "background";
    } else if (key) {
      draft[key] = key === "position" ? Number(value) : value;
    }
    sync();
  }

  function mount() {
    const view = root();
    if (!view) return;
    view.addEventListener("click", click);
    view.addEventListener("keydown", event => {
      const btn = event.target.closest("[data-ht-tab]");
      if (!btn || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
      event.preventDefault();
      const keys = Object.keys(tabs);
      const step = event.key === "ArrowLeft" ? -1 : 1;
      const next = keys[(keys.indexOf(tab) + step + keys.length) % keys.length];
      tab = event.key === "Home" ? keys[0] : event.key === "End" ? keys.at(-1) : next;
      sync();
      view.querySelector('[aria-selected="true"]').focus();
    });
    view.addEventListener("input", ({target}) => {
      const key = target.dataset.ht;
      if (!key || saving || decoding) return;
      draft[key] = target.type === "range" ? target.valueAsNumber : target.type === "checkbox" ? target.checked : target.value;
      sync();
    });
    view.addEventListener("change", ({target}) => {
      if (target.id === "homePhoto") selectFile(target);
    });
    fetchPhoto();
    sync();
  }
  return {
    restore, sync, page, mount, preview, previewBar, bindPreview,
    get previewing() { return previewing; },
    repaint: () => { apply(); sync(); },
  };
}
