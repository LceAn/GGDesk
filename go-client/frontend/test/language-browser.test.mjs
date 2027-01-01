import assert from "node:assert/strict";
import { after, test } from "node:test";
import { createRequire } from "node:module";
import { existsSync, readFileSync } from "node:fs";
import { delimiter, resolve } from "node:path";

const require = createRequire(import.meta.url);
const read = file => readFileSync(new URL("../" + file, import.meta.url), "utf8");

// Optional browser runner: use the installed Node or Python Playwright driver.
// No installation, web server, desktop session, Wails process or real profile.
function browserDriver() {
  try {
    return require(process.env.GGDESK_TEST_PLAYWRIGHT || "playwright").chromium;
  } catch (error) {
    if (error.code !== "MODULE_NOT_FOUND") throw error;
  }
  const scripts = process.env.PATH.split(delimiter).filter(dir => /[\\/]Scripts[\\/]?$/i.test(dir));
  for (const dir of scripts) {
    const file = resolve(dir, "../Lib/site-packages/playwright/driver/package/index.js");
    if (existsSync(file)) return require(file).chromium;
  }
}

const chromium = browserDriver();
const origin = "https://ggdesk-test.invalid";
const cssFiles = ["style", "plugins", "bluetooth", "home-theme", "prism", "preferences", "desktop-scenes", "scan", "extensions/language"];

// Load the actual templates and DOM handlers but never import a native binding.
// All network requests are intercepted inside this isolated, offline context.
function fixtureModule(path) {
  let code = read("src/" + path)
    .replace(/^import "[^"]+\.css";/gm, "")
    .replace(/^import (\w+) from "[^"]+\.(jpg|png)";/gm, 'const $1 = "";')
    .replace(/import\s*\{([^}]+)\}\s*from "lucide";/g, "const {$1} = window.lucide;")
    .replace(/import\s*\{([^}]+)\}\s*from "[^"]*wailsjs[^"]+";/g, (_all, names) =>
      names.split(",").map(name => name.trim()).filter(Boolean)
        .map(name => "const " + name + " = async () => null;").join("\n"));
  if (path !== "main.js") return code;
  assert.match(code, /^boot\(\);/m);
  code = code.replace(/^boot\(\);/m, "");
  return code + "\nwindow.host = { state, render, renderShell, drawActionIcons, renderShortcutMainMenu, " +
    "renderShortcutCategoryMenu, openPropertiesDialog, openHelpDialog, openShortcutDialog, openScanCandidateDialog, " +
    "openSystemCommandDialog, openWebSearchDialog, maybeShowWelcome, syncScanToolbar, renderScanResults, " +
    "directActions, withQuickActions, filterSettings, renderToast, esc };";
}

let browser;
after(async () => browser?.close());

async function fixture(t) {
  browser ??= await chromium.launch({ headless: true, args: ["--disable-background-networking"] });
  const page = await browser.newPage({ offline: true, serviceWorkers: "block", viewport: { width: 980, height: 720 } });
  t.after(() => page.close());
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  t.after(() => assert.deepEqual(errors, []));
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname === "/") return route.fulfill({ contentType: "text/html; charset=utf-8",
      body: '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><body><div id="app"></div></body></html>' });
    const path = url.pathname.slice(1);
    if (!/^(?:extensions\/(?:locales\/)?)?[\w-]+\.js$/.test(path)) return route.abort();
    return route.fulfill({ contentType: "text/javascript; charset=utf-8", body: fixtureModule(path) });
  });
  await page.goto(origin);
  await page.addScriptTag({ content: read("node_modules/lucide/dist/umd/lucide.min.js") });
  await page.addStyleTag({ content: cssFiles.map(name => read("src/" + name + ".css")).join("\n") });
  await page.evaluate(async () => {
    await import("/main.js");
    window.language = await import("/extensions/language.js");
    window.q = selector => document.querySelector(selector);
    window.redraws = 0;
    window.ctx = {
      icons: host.drawActionIcons, rerender: () => { window.redraws++; },
      toast: message => { window.notice = message; },
    };
    window.show = (view, data = {}) => {
      Object.assign(host.state, { view, error: "", ...data });
      host.renderShell();
    };
    window.enable = () => {
      localStorage.setItem("ggdesk.language", "en-US");
      window.off = language.activate(ctx);
      host.state.lang = language.currentLanguage();
    };
  });
  return page;
}

const options = { skip: chromium ? false : "Optional: run with local Playwright and Chromium" };

test("同步启停、切换、存储降级、页面解绑与窄窗", options, async t => {
  const page = await fixture(t);
  await page.setViewportSize({ width: 360, height: 520 });
  const report = await page.evaluate(async () => {
    localStorage.setItem("ggdesk.language", "en-GB");
    const stop = language.activate(ctx);
    const root = document.createElement("div");
    q("#app").append(root);
    const pageLife = new AbortController();
    await language.mount(root, { ...ctx, signal: pageLife.signal });
    const zh = q('[data-language="zh-CN"]');
    const en = q('[data-language="en-US"]');
    const before = [language.currentLanguage(), zh.getAttribute("aria-pressed"), zh.title, en.getAttribute("aria-label")];
    en.click();
    const after = [language.currentLanguage(), document.documentElement.lang, localStorage.getItem("ggdesk.language"), redraws];
    pageLife.abort();
    zh.click();
    const retained = language.currentLanguage();
    stop();
    stop();
    const inactive = [language.currentLanguage(), document.documentElement.lang, redraws];
    const life = new AbortController();
    language.activate({ ...ctx, signal: life.signal });
    await language.mount(root, { ...ctx, signal: life.signal });
    const labels = [...root.querySelectorAll("button")].map(b => [b.lang, b.title, b.getAttribute("aria-pressed")]);
    const fits = [...root.querySelectorAll("button")].every(b => b.scrollWidth <= b.clientWidth && b.querySelector("svg"));
    const title = root.querySelector("h2").textContent;
    const storage = Storage.prototype.setItem;
    Storage.prototype.setItem = () => { throw Error("disabled in fixture"); };
    q('[data-language="zh-CN"]').click();
    Storage.prototype.setItem = storage;
    life.abort();
    return { before, after, retained, inactive, labels, fits, title, notice: window.notice, redraws };
  });
  assert.deepEqual(report.before, ["zh-CN", "true", "简体中文 (中国)", "English (United States)"]);
  assert.deepEqual(report.after, ["en-US", "en-US", "en-US", 1]);
  assert.equal(report.retained, "en-US");
  assert.deepEqual(report.inactive, ["zh-CN", "zh-CN", 2]);
  assert.equal(report.labels[1][2], "true");
  assert.equal(report.fits, true);
  assert.equal(report.title, "Display language");
  assert.equal(report.notice, "语言仅在本次运行中生效");
  assert.equal(report.redraws, 4);
});

test("原始模板：设置搜索、完整重绘及增量更新，停用不覆盖宿主新写入", options, async t => {
  const page = await fixture(t);
  await page.evaluate(() => {
    show("settings");
    enable();
  });
  assert.equal(await page.locator(".settings-caption").textContent(), "Settings");
  assert.equal(await page.locator("#settingsSearch").getAttribute("placeholder"), "Find settings");
  await page.locator("#settingsSearch").fill("wallpaper tint");
  const visible = () => page.locator(".settings-tab:not([hidden])").allTextContents().then(items => items.map(s => s.trim()));
  assert.deepEqual(await visible(), ["Home theme"]);
  await page.evaluate(() => host.render());
  assert.deepEqual(await visible(), ["Home theme"]);
  await page.locator("#settingsSearch").fill("备份");
  assert.deepEqual(await visible(), ["Data"]);
  await page.locator("#settingsSearch").fill("zz-no-result");
  assert.equal(await page.locator(".settings-no-match").isVisible(), true);
  await page.locator("#settingsSearch").fill("");
  const result = await page.evaluate(async () => {
    const button = q('[data-window="max"]');
    button.title = "还原";
    button.setAttribute("aria-label", "还原");
    q("#settingHotkey").placeholder = "未设置";
    const status = q(".settings-caption");
    const node = status.firstChild;
    for (let i = 0; i < 100; i++) node.data = "已选 " + i + " 项";
    await Promise.resolve();
    const updated = [button.title, button.getAttribute("aria-label"), q("#settingHotkey").placeholder, node.data];
    button.dispatchEvent(new PointerEvent("pointerover", { bubbles: true }));
    await Promise.resolve();
    const tip = button.dataset.tip;
    node.data = "设置";
    off();
    button.dispatchEvent(new PointerEvent("pointerout", { bubbles: true }));
    const restored = [button.title, button.getAttribute("aria-label"), q("#settingHotkey").placeholder, node.data];
    host.renderShell();
    await Promise.resolve();
    return { updated, tip, restored, nav: q("#settingsSearch").placeholder };
  });
  assert.deepEqual(result.updated, ["Restore", "Restore", "Not set", "99 selected"]);
  assert.equal(result.tip, "Restore");
  assert.deepEqual(result.restored, ["还原", "还原", "未设置", "设置"]);
  assert.equal(result.nav, "查找设置");
});

test("实际页面：不遗漏静态控件、提示或无障碍标签，明暗窄窗可用", options, async t => {
  const page = await fixture(t);
  await page.evaluate(() => {
    enable();
    host.state.plugins = [
      { enabled: true, info: { id: "ggdesk.panels", name: "桌面格子" }, tiles: [{ id: "recent", title: "最近使用", type: "recent" }] },
      { enabled: true, info: { id: "ggdesk.widgets", name: "桌面小组件" }, tiles: [] },
    ];
    host.state.fence = { supported: true, enabled: true, iconCount: 1, icons: [], widgets: [], columns: 4 };
  });
  const problems = [];
  for (const width of [1100, 760, 520]) {
    await page.setViewportSize({ width, height: width === 760 ? 560 : 700 });
    for (const view of ["quick", "settings", "appearance", "library", "scan", "dedup", "rules", "corners", "ai", "data", "about", "desktop", "widgets", "error"]) {
      const issues = await page.evaluate(async ({ view, width }) => {
        document.documentElement.dataset.theme = width > 600 ? "light" : "dark";
        show(view === "error" ? "quick" : view, {
          pluginID: view === "desktop" ? "ggdesk.panels" : "ggdesk.widgets",
          error: view === "error" ? "SQLITE_CORRUPT" : "",
        });
        await new Promise(requestAnimationFrame);
        const result = new Set();
        const walker = document.createTreeWalker(q("#app"), NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          const el = node.nodeType === 3 ? node.parentElement : node;
          if (el.closest(".plugin-tab, .ht-bar, option:not([value]), .wgt-lunar, .wgt-cal-title small, .widgets-city, .wgt-wx-empty strong, textarea, .about-version")) continue;
          const values = node.nodeType === 3 ? [node.data] : ["title", "placeholder", "aria-label"].map(a => el.getAttribute(a));
          for (const value of values) {
            if (value === "默认" && el.matches(".category-label")) continue;
            if (value === "默认 · 0 shortcuts" && el.matches(".filter-chip, #categoryManage")) continue;
            if (/[\u3400-\u9fff]/.test(value)) result.add(value.trim());
          }
        }
        for (const el of document.querySelectorAll(".settings-content,.layout-choices,.ht-tabs,.scan-sources,.welcome-actions,.shortcut-dialog-card,.ht-segments button,.ht-tabs button,.settings-tab > span:last-child,.settings-col .stack > label,.layout-choice")) {
          if (el.scrollWidth > el.clientWidth + 2) result.add(el.className + " overflow: " + (el.scrollWidth - el.clientWidth));
        }
        return [...result];
      }, { view, width });
      if (issues.length) problems.push({ view, width, issues });
    }
  }
  assert.deepEqual(problems, []);
});

test("快速搜索、命令和文件标题：高亮、右键与原始文本保持一致", options, async t => {
  const page = await fixture(t);
  const report = await page.evaluate(async () => {
    enable();
    const results = {};
    host.state.plugins = ["web","command","calc","switcher"].map(tool => ({enabled:true,info:{id:"ggdesk."+tool}}));
    const run = async (query, items = []) => {
      host.state.query = query;
      show("quick", { shortcuts: host.withQuickActions(items) });
      await Promise.resolve();
      const row = q(".launcher-result");
      return [row.querySelector(".launcher-name").textContent, row.getAttribute("aria-label"),
        row.title, row.querySelector("mark")?.textContent, row.querySelector(".launcher-detail")?.textContent];
    };
    results.search = await run("设置");
    host.state.webSearches = [{ name: "删除", keywords: ["go"], id: 25, url: "https://test.invalid/?q={q}" }];
    results.keyword = await run("go 设置");
    results.command = await run("> 删除");
    results.window = await run("返回", [{ id: -4000002, quick: { kind: "window" }, name: "设置", exePath: "搜索", tooltip: "删除" }]);
    results.input = q("#searchBox").value;
    host.state.plugins = [];
    host.state.query = "> command";
    results.disabled = host.withQuickActions([]);
    off();
    results.reset = q("#searchBox").placeholder;
    return results;
  });
  assert.deepEqual(report.search, ["Search Bing for “设置”", "Search Bing for “设置”", "Search Bing for “设置”", "设置", "Enter to search Bing"]);
  assert.deepEqual(report.keyword.slice(0, 2), ["Search 删除 for “设置”", "Search 删除 for “设置”"]);
  assert.equal(report.keyword[3], "设置");
  assert.equal(report.keyword[4], "Enter to search 删除");
  assert.deepEqual(report.command.slice(0, 3), ["删除", "删除", "Run in Command Prompt and keep open: 删除"]);
  assert.deepEqual(report.window.slice(0, 3), ["设置", "设置", "删除"]);
  assert.equal(report.input, "返回");
  assert.deepEqual(report.disabled, []);
  assert.equal(report.reset, "搜索应用和文件夹");
});

test("真实欢迎、F1、网页搜索与系统命令选择器：只变展示不变提交值", options, async t => {
  const page = await fixture(t);
  const report = await page.evaluate(async () => {
    enable();
    show("quick", { settings: { settings: { is_first_run: "true" } }, systemCommands: [
      { id: "shutdown", name: "关机", group: "电源", aliases: "shutdown", hint: "关闭电脑。未保存的工作会丢失。" },
    ] });
    const out = {};
    const cancel = () => q("[data-dialog-cancel]").click();
    host.openHelpDialog();
    await Promise.resolve();
    out.help = q("#helpTitle").textContent;
    out.missed = q(".help-groups").textContent.match(/[\u3400-\u9fff]+/g) || [];
    cancel();
    host.openWebSearchDialog();
    await Promise.resolve();
    out.web = [q("#webSearchTitle").textContent, q("[data-dialog-field=name]").placeholder, q("[data-dialog-field=keyword]").getAttribute("aria-label")];
    cancel();
    const choice = host.openSystemCommandDialog();
    await Promise.resolve();
    const box = q(".syscmd-check");
    box.click();
    await Promise.resolve();
    out.system = [q(".syscmd-group h3").textContent, q(".syscmd-copy strong").textContent,
      q(".syscmd-item").title, box.getAttribute("aria-label"), q("#systemCommandAdd span").textContent];
    q("#systemCommandAdd").click();
    out.choice = await choice;
    host.maybeShowWelcome();
    await Promise.resolve();
    out.welcome = q("#welcomeTitle").textContent;
    off();
    out.original = q("#welcomeTitle").textContent;
    return out;
  });
  assert.equal(report.help, "Keyboard shortcuts");
  assert.deepEqual(report.missed, []);
  assert.deepEqual(report.web, ["Add web search", "Defaults to keyword", "Keyword"]);
  assert.deepEqual(report.system, ["Power", "Shut down", "Shut down the PC. Unsaved work will be lost.", "Shut down", "Add (1)"]);
  assert.deepEqual(report.choice, ["shutdown"]);
  assert.equal(report.welcome, "Welcome to GGDesk");
  assert.equal(report.original, "欢迎使用 GGDesk");
});

test("真实模板：用户名称、路径、分类、别名、属性、输入值和右键菜单互不污染", options, async t => {
  const page = await fixture(t);
  const result = await page.evaluate(async () => {
    const item = { id: 42, name: "设置", category: "删除", aliases: "搜索", exePath: "保存", sourceType: "url", runCount: 2 };
    const texts = selector => [...document.querySelectorAll(selector)].map(el => el.textContent.trim());
    const out = {};
    show("quick", {
      shortcuts: [item], categories: ["全部", "默认", "删除", "设置"], selectedCategory: "删除",
      categoryCounts: { "删除": 1 }, keepSearch: true, searchHistory: ["设置", "返回"],
    });
    enable();
    out.home = [q(".launcher-name").textContent, q(".launcher-result").getAttribute("aria-label"),
      q(".launcher-result").title, q("#compactCategory").value, q(".compact-categories span").textContent];
    out.labels = texts(".category-label");
    out.history = texts(".search-history-item");
    host.renderShortcutMainMenu(q("#shortcutMenu"), item);
    await Promise.resolve();
    out.menu = [q(".shortcut-menu-name").title, q(".shortcut-menu-name").textContent,
      q("[data-context-action=rename]").textContent.trim(), q(".shortcut-menu-note").textContent];
    host.renderShortcutCategoryMenu(q("#shortcutMenu"), item);
    await Promise.resolve();
    out.categories = texts("[data-context-category]");
    host.openPropertiesDialog(item);
    await Promise.resolve();
    out.properties = [q("#propertiesTitle").textContent, q("#propertiesTitle + p").textContent, ...texts(".properties-list dd").slice(0, 8)];
    out.copies = [...document.querySelectorAll(".properties-list [data-copy]")].map(b => b.dataset.copy);
    q("[data-dialog-cancel]").click();
    const result = host.openShortcutDialog({ title: "重命名快捷方式", message: "只修改快捷页中的显示名称。", value: "删除", confirmLabel: "保存" });
    await Promise.resolve();
    out.dialog = [q("#shortcutDialogTitle").textContent, q("#shortcutDialogInput").value, q("#shortcutDialogInput").getAttribute("aria-label"),
      q("#shortcutDialog button[type=submit]").textContent];
    q("#shortcutDialog button[type=submit]").click();
    out.submitted = await result;
    host.openShortcutDialog({ title: "设置", message: "删除", value: "常规" });
    await Promise.resolve();
    out.custom = [q("#shortcutDialogTitle").textContent, q("#shortcutDialogTitle + p").textContent, q("#shortcutDialogInput").value];
    q("[data-dialog-cancel]").click();
    show("library", { libraryRows: [item] });
    await Promise.resolve();
    out.table = [q(".name-cell").textContent, q("td.path-cell").title, q(".row-category").value, q("#categoryManage").value,
      q(".row-select").getAttribute("aria-label"), q("#batchCategory option").value, q("#batchCategory option").textContent];
    out.options = texts(".row-category option");
    show("rules");
    const input = q(".list-editor");
    input.textContent = "设置";
    input.value = "搜索";
    await Promise.resolve();
    out.values = [input.textContent, input.value];
    show("quick", { error: "设置" });
    await Promise.resolve();
    out.error = [q(".page-header h1").textContent, q(".error-box").textContent];
    return out;
  });
  assert.deepEqual(result.home, ["设置", "设置", "设置\nCategory: 删除\n保存\nAliases: 搜索", "删除", "删除"]);
  assert.deepEqual(result.labels, ["All", "默认", "删除", "设置"]);
  assert.deepEqual(result.history, ["设置", "返回"]);
  assert.deepEqual(result.menu, ["设置", "设置", "Rename", "搜索"]);
  assert.deepEqual(result.categories, ["默认", "删除", "设置"]);
  assert.deepEqual(result.properties, ["Properties", "设置", "设置", "保存", "—", "搜索", "删除", "—", "Web", "2 launches"]);
  assert.deepEqual(result.copies, ["设置", "保存", "搜索", "删除", "网页"]);
  assert.deepEqual(result.dialog, ["Rename shortcut", "删除", "Shortcut name", "Save"]);
  assert.equal(result.submitted, "删除");
  assert.deepEqual(result.custom, ["设置", "删除", "常规"]);
  assert.deepEqual(result.table, ["设置", "保存", "删除", "默认", "Select 设置", "", "Move to…"]);
  assert.deepEqual(result.options, ["默认", "删除", "设置"]);
  assert.deepEqual(result.values, ["设置", "搜索"]);
  assert.deepEqual(result.error, ["Could not load data", "设置"]);
});

test("扫描批量刷新、候选、备份、桌面与非宿主插件隔离", options, async t => {
  const page = await fixture(t);
  await page.setViewportSize({ width: 460, height: 620 });
  const report = await page.evaluate(async () => {
    const item = { id: 42, name: "设置", category: "删除", exePath: "搜索", sourceType: "start_menu", status: "新增", selected: true,
      allExes: [{ name: "保存", path: "搜索" }, { name: "删除", path: "常规" }] };
    const texts = selector => [...document.querySelectorAll(selector)].map(el => el.textContent.trim());
    const results = {};
    enable();
    show("scan", {
      scanResults: Array.from({ length: 61 }, (_, i) => ({ ...item, id: i + 1 })), scanFinished: true,
      scanSummary: "扫描完成 · 发现 61 项", outputPreview: [{ name: "常规", target: "添加", path: "重命名" }],
      outputPath: "设置", outputDraft: "设置",
    });
    host.renderScanResults();
    await Promise.resolve();
    results.scan = [q(".scan-name-line strong").textContent, q(".scan-result-path").title, q(".scan-category").title, q(".scan-category span").textContent,
      q(".status span").textContent, q("#scanSummary").textContent, q("#scanResultCount").textContent,
      q("#outputToggle span").textContent, q("#outputToggle").title, q("#outputPathInput").value, q(".output-item strong").textContent,
      q(".output-item [data-copy]").dataset.copy, q(".scan-result-source").textContent, q("#scanSource").value];
    results.overflow = [...document.querySelectorAll(".settings-content,.scan-panel,.scan-selection,.scan-tabs,.scan-footer-actions,.scan-query,.page-header-actions")]
      .filter(el => el.scrollWidth - el.clientWidth > 2).map(el => el.className + " +" + (el.scrollWidth - el.clientWidth));
    host.openScanCandidateDialog(item);
    await Promise.resolve();
    results.candidates = [q("#candidateDialogTitle").textContent, ...texts(".candidate-copy strong"), ...texts(".candidate-copy span")];
    q("[data-dialog-cancel]").click();
    show("data", { backups: [{ path: "打开", name: "保存", modified: "2026-01-01", size: 18 }], settings: { paths: { projectRoot: "设置" } } });
    await Promise.resolve();
    results.data = [q(".data-path").textContent, q(".backup-name").title, q(".backup-name").textContent, q("[data-restore-backup]").title];
    const root = document.createElement("div");
    q("#app").append(root);
    root.innerHTML = '<div class="view-extension"><div class="settings-content"><h2>设置</h2><span data-gg-i18n>加密存储</span><span translate="no">删除</span></div></div>';
    const remove = language.addTranslations({ "加密存储": "Encrypted storage" });
    results.plugin = texts(".view-extension h2, .view-extension span");
    remove();
    results.reverted = q("[data-gg-i18n]").textContent;
    return results;
  });
  assert.deepEqual(report.scan, ["设置", "搜索", "Category: 删除", "删除", "New", "Scan complete · Found 61", "61 / 61 selected", "设置", "设置", "设置", "常规", "重命名", "Start menu", ""]);
  assert.deepEqual(report.candidates, ["Choose executable", "保存", "删除", "搜索", "常规"]);
  assert.deepEqual(report.data, ["设置", "打开", "保存", "Restore 保存"]);
  assert.deepEqual(report.plugin, ["设置", "Encrypted storage", "删除"]);
  assert.equal(report.reverted, "加密存储");
  assert.deepEqual(report.overflow, []);
});
