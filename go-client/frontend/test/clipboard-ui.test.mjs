import assert from "node:assert/strict";
import { test } from "node:test";
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

// Optional: node frontend/test/clipboard-ui.test.mjs <installed Playwright package path>
const require = createRequire(import.meta.url);
const path = relative => fileURLToPath(new URL(relative, import.meta.url));
const driver = process.env.GGDESK_TEST_PLAYWRIGHT || process.argv[2] || (import.meta.resolve && (() => {
  try { return require.resolve("playwright"); } catch { return null; }
})());

test("离线页面：确认、搜索定位、原文收藏、窄窗和卸载", {
  skip: !driver && "未指定本机 Playwright 驱动",
  timeout: 120000,
}, async t => {
  const browser = await require(driver).chromium.launch({ headless: true, args: ["--disable-background-networking", "--disable-sync"] });
  t.after(() => browser.close());
  const page = await browser.newPage({ offline: true, viewport: { width: 320, height: 680 } });
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.setContent('<div id="root" style="padding: 12px; overflow: auto; height: 100vh"></div>');
  for (const name of ["style", "plugins", "prism", "preferences", "extensions/clipboard"]) {
    await page.addStyleTag({ path: path(`../src/${name}.css`) });
  }
  await page.addScriptTag({ path: path("../node_modules/lucide/dist/umd/lucide.min.js") });
  const js = await readFile(path("../src/extensions/clipboard.js"), "utf8");
  await page.addScriptTag({ type: "module", content: js.replace('import "./clipboard.css";', "") + "\nwindow.mountClipboard = mount;" });
  await page.waitForFunction(() => !!window.mountClipboard);
  await page.evaluate(async () => {
    const fixture = window.fixture = {
      controller: new AbortController(), consent: false, calls: [], saved: [],
      result: { status: "ok", items: [
        { text: "<img src=x>\n合成文本", timeMs: 1700000000000 },
        { text: "Keyword" + "a".repeat(1200), timeMs: 1700000000001 },
      ] },
    };
    await window.mountClipboard(document.querySelector("#root"), {
      signal: fixture.controller.signal, lang: "zh-CN",
      icons: () => lucide.createIcons({ icons: lucide.icons }),
      dialog: async () => fixture.consent, native: fn => fn(),
      toast: message => { fixture.notice = message; },
      copy: async text => { fixture.copied = text; return true; },
      api: async (name, ...args) => {
        fixture.calls.push([name, ...args]);
        if (name === "ReadClipboardHistory") return fixture.result;
        if (name === "ReadClipboardCurrentText") return "合成\r\n当前文本";
        if (name === "SaveClipboardFavorite") fixture.saved.unshift({ id: String(fixture.saved.length), text: args[0] });
        if (name === "RemoveClipboardFavorite") fixture.saved = fixture.saved.filter(row => row.id !== args[0]);
        if (name === "ClearClipboardFavorites") fixture.saved = [];
        return structuredClone(fixture.saved);
      },
    });
  });
  const act = name => page.locator(`[data-clip="${name}"]:visible`).first().click();
  const calls = () => page.evaluate(() => fixture.calls);
  const count = () => page.locator(".clip-rows li:visible").count();
  const search = page.locator(".gg-clipboard input");
  const checkWidth = async () => {
    assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll(".gg-clipboard, .clip-tools, .clip-row-head, .clip-actions, button[data-clip]")]
      .filter(el => el.scrollWidth > el.clientWidth + 1).map(el => el.className)), []);
  };

  await act("read");
  assert.deepEqual(await calls(), []);
  await page.evaluate(() => { fixture.consent = true; });
  await act("read");
  assert.equal(await count(), 2);
  assert.equal(await page.locator(".clip-text img, .gg-clipboard button:not([title]), .gg-clipboard button:not([aria-label]), .gg-clipboard i").count(), 0);
  await checkWidth();
  await search.fill("keyword");
  await act("copy");
  assert.ok(await page.evaluate(() => fixture.copied === fixture.result.items[1].text));
  await act("favorite");
  await act("remove");
  assert.equal(await count(), 0);
  await search.fill("");
  assert.equal(await count(), 1);
  await act("clear");
  assert.deepEqual((await calls()).map(call => call[0]), ["ReadClipboardHistory", "SaveClipboardFavorite"]);

  await page.evaluate(() => { document.documentElement.dataset.theme = "dark"; });
  await act("local");
  await act("add");
  await act("current");
  await checkWidth();
  await act("save");
  assert.deepEqual((await calls()).at(-1), ["SaveClipboardFavorite", "合成\r\n当前文本"]);
  await act("add");
  await act("current");
  await page.locator("textarea").fill("编辑后");
  await act("save");
  assert.deepEqual((await calls()).at(-1), ["SaveClipboardFavorite", "编辑后"]);
  await search.fill("keyword");
  await act("remove");
  assert.deepEqual((await calls()).at(-1), ["RemoveClipboardFavorite", "0"]);
  await search.fill("");
  await page.evaluate(() => { fixture.consent = false; });
  await act("clear");
  assert.equal(await count(), 2);
  await page.evaluate(() => { fixture.consent = true; });
  await act("clear");
  assert.equal(await count(), 0);
  assert.deepEqual((await calls()).at(-1), ["ClearClipboardFavorites", true]);

  await page.setViewportSize({ width: 960, height: 590 });
  await act("system");
  await page.evaluate(() => { fixture.result = { status: "disabled", items: [] }; });
  await act("read");
  assert.match(await page.locator(".clip-empty p").innerText(), /未开启/);
  await act("open-settings");
  assert.deepEqual((await calls()).at(-1), ["OpenClipboardSettings"]);
  await checkWidth();
  await page.evaluate(() => { fixture.result = new Promise(resolve => { fixture.done = resolve; }); });
  await act("read");
  await page.evaluate(() => {
    fixture.controller.abort();
    document.querySelector("#root").textContent = "新页面";
    fixture.done({ status: "ok", items: [{ text: "late" }] });
  });
  assert.equal(await page.locator("#root").innerText(), "新页面");
  assert.deepEqual(errors, []);
});
