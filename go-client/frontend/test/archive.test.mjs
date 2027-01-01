import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { delimiter, resolve } from "node:path";
import { test } from "node:test";

const require = createRequire(import.meta.url);
const source = name => readFileSync(new URL("../" + name, import.meta.url), "utf8");

// Same optional local driver as language-browser.test.mjs. No downloads.
function browserDriver() {
  try {
    return require(process.env.GGDESK_TEST_PLAYWRIGHT || "playwright").chromium;
  } catch (err) {
    if (process.env.GGDESK_TEST_PLAYWRIGHT || err.code !== "MODULE_NOT_FOUND") throw err;
  }
  for (const dir of process.env.PATH.split(delimiter).filter(path => /[\\/]Scripts[\\/]?$/i.test(path))) {
    const file = resolve(dir, "../Lib/site-packages/playwright/driver/package/index.js");
    if (existsSync(file)) return require(file).chromium;
  }
}
const chromium = browserDriver();

test("影子归档使用宿主已有的图标", () => {
  const icons = source("src/main.js").match(/const ACTION_ICONS = \{([\s\S]*?)\};/)[1];
  const js = source("src/extensions/archive.js");
  const names = [...js.matchAll(/(?:icon\(|tool\("\w+", |icon: )"([a-z0-9-]+)"/g)].map(m => m[1]);
  assert.ok(names.length > 4);
  for (const name of [...names, "folder-open"]) {
    const key = name.replace(/(^|-)(\w)/g, (_, _dash, ch) => ch.toUpperCase());
    assert.ok(icons.includes(key), name);
  }
});

test("影子归档：离线管理页", { skip: !chromium && "本机没有 Playwright 驱动" }, async t => {
  const browser = await chromium.launch({ headless: true, args: ["--disable-background-networking", "--disable-sync"] });
  t.after(() => browser.close());
  const page = await browser.newPage({ locale: "zh-CN", offline: true, viewport: { width: 740, height: 800 } });
  t.after(() => page.isClosed() || page.close());
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  page.setDefaultTimeout(4000);
  await page.route("**/*", route => route.abort());
  await page.setContent(`<!doctype html><html lang="zh-CN"><body><div id="app">
    <main class="main main-settings"><div id="view"><section class="settings-content">
      <header class="ext-header"><h1>影子归档</h1><div class="ext-header-tools"></div></header>
      <div class="ext-page" data-tool="ggdesk.archive"></div>
    </section></div></main></div></body></html>`);
  for (const css of ["style", "plugins", "prism", "preferences", "extensions/archive"]) {
    await page.addStyleTag({ content: source("src/" + css + ".css") });
  }
  await page.addStyleTag({ content: "#app { display:block; width:100%; height:100vh; }" });
  await page.addScriptTag({ content: source("node_modules/lucide/dist/umd/lucide.min.js") });
  const moduleText = source("src/extensions/archive.js").replace('import "./archive.css";', "");
  await page.evaluate(async code => {
    const url = URL.createObjectURL(new Blob([code], { type: "text/javascript" }));
    const { mount } = await import(url);
    URL.revokeObjectURL(url);
    const mock = window.mock = {
      controller: new AbortController(), calls: [], dialogs: [], toasts: [], confirm: false, picked: "",
      fail: "ListShortcutArchives", native: false, lang: "zh-CN",
      rows: ["a", "b"].map((c, i) => ({
        id: c.repeat(64), bytes: 4200, createdAt: 1700000000000 + i, count: 3,
        outputPath: "D:\\样本\\" + "long".repeat(48) + '"><img src=x>',
      })),
      files: ["样本.lnk", "Work (2).lnk", "X".repeat(200) + "<svg onload=throw>.lnk"]
        .map(name => ({ name, size: 1240, sha256: "c".repeat(64) })),
    };
    mock.mount = async (itemID = "") => mount(document.querySelector(".ext-page"), {
      signal: mock.controller.signal, controls: document.querySelector(".ext-header-tools"),
      lang: mock.lang, itemID, icons: () => lucide.createIcons(),
      esc: value => String(value ?? "").replaceAll("&", "&amp;").replaceAll("<", "&lt;")
        .replaceAll(">", "&gt;").replaceAll('"', "&quot;"),
      toast: (...args) => mock.toasts.push(args),
      dialog: async opts => { mock.dialogs.push(opts); return mock.confirm; },
      native: async fn => {
        mock.native = true;
        try { return await fn(); } finally { mock.native = false; }
      },
      api: async (name, ...args) => {
        mock.calls.push([name, ...args]);
        if (mock.delay === name) await new Promise(resolve => { mock.release = resolve; });
        if (mock.fail === name) throw new Error("合成错误 <img src=x> " + name);
        if (name === "ListShortcutArchives") return structuredClone(mock.rows);
        if (name === "VerifyShortcutArchive") return structuredClone(mock.files);
        if (name === "PickDirectory" && mock.native) return mock.picked;
        if (name === "RestoreShortcutArchive") return { restored: 1, skipped: ["Work (2).lnk"], failures: ["拒绝访问 <img>"] };
        if (name === "RemoveShortcutArchive") {
          mock.rows = mock.rows.filter(row => row.id !== args[0]);
          return;
        }
        throw new Error("unexpected bridge call: " + name);
      },
    });
    await mock.mount();
  }, moduleText);
  const button = key => page.locator(`[data-archive="${key}"]`).first();
  const click = key => button(key).click();
  const list = page.locator(".ar-row");
  const layout = async () => {
    for (const width of [760, 450, 329, 250]) {
      await page.setViewportSize({ width, height: 800 });
      const issues = await page.evaluate(w => {
        document.documentElement.dataset.theme = w < 380 ? "dark" : "light";
        const view = document.querySelector(".ar-page");
        const { left, right, width } = view.getBoundingClientRect();
        const issues = [];
        if (!width || view.scrollWidth > width + 1) issues.push([width, view.scrollWidth]);
        for (const node of view.querySelectorAll("button, input, summary, .ar-actions, .ar-summary, code, .ar-source")) {
          const r = node.getBoundingClientRect();
          if (r.width && (r.right > right + 1 || r.left < left - 1)) issues.push(node.outerHTML.slice(0, 80));
        }
        for (const node of document.querySelectorAll(".plugin-icon")) {
          if (!node.title || !node.getAttribute("aria-label") || !node.querySelector("svg")) issues.push("icon");
        }
        return issues;
      }, width);
      assert.deepEqual(issues, [], "width " + width);
    }
  };

  await t.test("列表与校验报错可重试，长路径、文件、摘要和错误安全显示", async () => {
    assert.match(await page.locator(".ar-error").innerText(), /ListShortcutArchives/);
    await page.evaluate(() => { mock.fail = "VerifyShortcutArchive"; });
    await click("retry");
    assert.equal(await list.count(), 2);
    await layout();
    await list.last().click();
    assert.equal(await button("restore").isDisabled(), true);
    assert.match(await page.locator(".ar-error").innerText(), /VerifyShortcutArchive/);
    await page.evaluate(() => { mock.fail = ""; });
    await click("retry");
    await page.locator(".ar-files summary").last().click();
    assert.match(await page.locator(".ar-files code").last().innerText(), /SHA-256/);
    await layout();
    assert.equal(await page.locator(".ar-page img, .ar-page svg[onload]").count(), 0);
    const input = page.locator(".ar-search input");
    await input.fill("work");
    assert.equal(await page.locator(".ar-files summary").count(), 1);
    await input.fill("");
  });

  await t.test("取消目录、恢复失败后重选和同名跳过明细", async () => {
    await click("restore");
    assert.equal(await page.evaluate(() => mock.calls.at(-1)[0]), "PickDirectory");
    await page.evaluate(() => { mock.picked = "D:\\合成目录"; mock.fail = "RestoreShortcutArchive"; });
    await click("restore");
    assert.match(await page.locator(".ar-error").innerText(), /RestoreShortcutArchive/);
    await page.evaluate(() => { mock.fail = ""; });
    await click("retry");
    assert.deepEqual(await page.evaluate(() => mock.calls.at(-1)), ["RestoreShortcutArchive", "b".repeat(64), "D:\\合成目录"]);
    assert.match(await page.locator(".ar-result").innerText(), /已恢复 1 项.*\n已跳过同名项 · 1\n恢复失败 · 1/);
    assert.equal(await page.locator(".ar-result img").count(), 0);
    assert.equal(await page.evaluate(() => mock.toasts.at(-1)[1]), "error");
  });

  await t.test("取消与重试都不绕过对特定批次的显式确认", async () => {
    await click("remove");
    const prompt = await page.evaluate(() => mock.dialogs.at(-1));
    assert.ok(prompt.danger && prompt.message.includes("#bbbbbbbb"));
    assert.equal(await page.evaluate(() => mock.calls.some(c => c[0] === "RemoveShortcutArchive")), false);
    await page.evaluate(() => { mock.confirm = true; mock.fail = "RemoveShortcutArchive"; });
    await click("remove");
    await page.evaluate(() => { mock.fail = ""; mock.confirm = false; });
    await click("retry");
    assert.equal(await page.evaluate(() => mock.dialogs.length), 3);
    await page.evaluate(() => { mock.confirm = true; });
    await click("remove");
    assert.deepEqual(await page.evaluate(() => mock.calls.at(-1)), ["RemoveShortcutArchive", "b".repeat(64), true]);
    assert.equal(await list.count(), 1);
  });

  await t.test("卸载中止原生选择后的恢复，清理监听并禁止迟到结果重绘", async () => {
    await click("open");
    await page.evaluate(() => { mock.delay = "PickDirectory"; });
    await click("restore");
    const n = await page.evaluate(() => {
      mock.controller.abort();
      mock.release();
      return mock.calls.length;
    });
    await page.evaluate(() => document.querySelector('[data-archive="remove"]').click());
    assert.equal(await page.evaluate(() => mock.calls.length), n);
    assert.equal(await button("refresh").count(), 0);
    assert.equal(await page.locator(".ar-result").count(), 0);
    await page.evaluate(async () => {
      mock.controller = new AbortController();
      mock.lang = "en-US";
      await mock.mount(mock.rows[0].id);
    });
    assert.match(await page.locator(".ar-verified").innerText(), /Verified/);
    await click("back");
    await page.evaluate(() => { mock.rows = []; });
    await click("refresh");
    assert.match(await page.locator(".ar-empty").innerText(), /No archives/);
    assert.deepEqual(errors, []);
  });
});
