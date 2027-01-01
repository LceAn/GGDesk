import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { test } from "node:test";

const source = path => readFileSync(new URL("../" + path, import.meta.url), "utf8");
const api = process.env.GGDESK_COLLECTIONS_TEST_API;
const driver = process.env.GGDESK_TEST_PLAYWRIGHT;

async function request(name, ...args) {
  const response = await fetch(api, { method:"POST", body:JSON.stringify({ name, args }) });
  if (!response.ok) throw new Error((await response.text()).trim());
  return response.json();
}

async function fixture(browser) {
  const page = await browser.newPage({ viewport:{ width:1000, height:710 }, locale:"zh-CN" });
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", err => errors.push(err.message));
  await page.exposeFunction("callExtension", request);
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin !== "http://collections.test") return route.abort();
    switch (url.pathname) {
      case "/": return route.fulfill({
        contentType:"text/html",
        body:`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><body>
          <div id="app" class="view-tool"><div></div><main class="main main-settings">
          <div id="view"><div class="settings-content">
          <header class="ext-header"><h1>标签与文件夹</h1><div class="ext-header-tools"></div></header>
          <div class="ext-page" data-tool="ggdesk.collections"></div></div></div></main></div></body></html>`,
      });
      case "/collections.js": return route.fulfill({
        contentType:"text/javascript", body:source("src/extensions/collections.js"),
      });
      case "/collections.css": return route.fulfill({
        contentType:"text/javascript",
        body:`const css=document.createElement("style");css.textContent=${JSON.stringify(source("src/extensions/collections.css"))};document.head.append(css);`,
      });
      default: return route.abort();
    }
  });
  await page.goto("http://collections.test/");
  for (const file of ["style", "preferences", "plugins"]) await page.addStyleTag({ content:source("src/" + file + ".css") });
  await page.addScriptTag({ content:source("node_modules/lucide/dist/umd/lucide.min.js") });
  await page.evaluate(async () => {
    const { mount } = await import("/collections.js");
    const root = document.querySelector(".ext-page");
    const controls = document.querySelector(".ext-header-tools");
    const state = window.state = { dialogs:[], messages:[], calls:[], launched:[] };
    window.openPage = async (itemID, lang = "zh-CN") => {
      state.controller?.abort();
      state.controller = new AbortController();
      root.replaceChildren();
      await mount(root, {
        lang, itemID, controls, signal:state.controller.signal,
        esc(value) {
          const span = document.createElement("span");
          span.textContent = value;
          return span.innerHTML.replaceAll('"', "&quot;");
        },
        icons:() => window.lucide.createIcons({ attrs:{ width:16, height:16, "aria-hidden":true } }),
        toast:(text, type) => state.messages.push({ text, type }),
        dialog:async options => { state.dialogs.push(options); return state.response; },
        startShortcut:item => state.launched.push(item),
        async api(name, ...args) {
          state.calls.push([name, ...args]);
          if (state.delay === name) await new Promise(resolve => { state.release = resolve; });
          return window.callExtension(name, ...args);
        },
      });
    };
    await window.openPage();
  });
  return { page, errors };
}

// The Go parent supplies a temporary SQLite database and a restricted loopback bridge.
test("标签与文件夹：浏览器与真实 App 联调", { skip:!api && "由 Go TestCollectionsBrowser 启动" }, async t => {
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/);
  const { chromium } = createRequire(import.meta.url)(driver);
  const browser = await chromium.launch({ headless:true });
  t.after(() => browser.close());
  const { page, errors } = await fixture(browser);
  const el = selector => page.locator(selector);
  const command = key => el(`[data-cl="${key}"]:visible`);
  const click = key => command(key).first().click();
  const search = el('input[type="search"]');
  const check = name => el(".cl-options label").filter({ hasText:name }).locator("input");
  const group = name => el(".cl-groups button").filter({ hasText:name }).click();
  const answer = result => page.evaluate(result => { state.response = result; }, result);

  await t.test("按目录合并路径大小写、同名目录隔离、搜索和跨页全选", async () => {
    assert.equal(await el(".cl-row").count(), 60);
    assert.equal(await el(".cl-name b").count(), 0);
    assert.match(await el(".cl-name strong").first().textContent(), /<b>样本<\/b>/);
    await el("[data-all]").check();
    await click("next");
    assert.equal(await el(".cl-row input:checked").count(), 9);
    await click("batch");
    assert.equal(await check("项目").evaluate(input => input.indeterminate), true);
    await click("cancel");
    await command("mode").last().click();
    assert.equal(await el(".cl-groups button").count(), 4);
    assert.equal(await el(".cl-results h3").count(), 3);
    await group("One");
    assert.equal(await el(".cl-row").count(), 2);
    assert.match(await el(".cl-heading strong").textContent(), /One\\Tools$/);
    await search.fill("开发");
    assert.equal(await el(".cl-row").count(), 1);
    await click("start");
    const item = await page.evaluate(() => state.launched[0]);
    assert.equal(item.id, 2);
    assert.equal(item.category, "开发");
    await search.fill("不匹配");
    assert.equal(await el(".cl-empty").count(), 1);
    await search.fill("");
    await el(".cl-chips button").filter({ hasText:"项目" }).first().click();
    assert.equal(await command("mode").first().getAttribute("aria-pressed"), "true");
    assert.equal(await el(".cl-row").count(), 2);
  });

  await t.test("增删多个标签、保留部分选中、改名和删除确认", async () => {
    await page.evaluate(() => window.openPage());
    await group("项目");
    await el("[data-all]").check();
    await click("batch");
    assert.equal(await check("项目").isChecked(), true);
    assert.equal(await check("个人").evaluate(input => input.indeterminate), true);
    await check("项目").uncheck();
    assert.equal(await el(".cl-options label").filter({ hasText:"项目" }).locator("small").textContent(), "0 / 2");
    await click("undo");
    assert.equal(await check("项目").isChecked(), true);
    await check("项目").uncheck();
    for (const name of ['验收<em>"', "测试组"]) {
      await answer({ name });
      await click("create");
      await check(name).waitFor();
      assert.equal(await check(name).isChecked(), true);
    }
    assert.equal(await el(".cl-options em").count(), 0);
    await search.fill("个人");
    assert.equal(await el(".cl-options label").count(), 1);
    await page.evaluate(() => { state.delay = "UpdateShortcutTags"; });
    await click("save");
    assert.equal(await el(".cl-editor").evaluate(section => section.inert), true);
    await page.evaluate(() => { state.delay = ""; state.release(); });
    await el(".cl-selection").waitFor();
    assert.equal(await el(".cl-row").count(), 0);
    const rows = await request("SearchTaggedShortcuts", "验收");
    // Local file targets in this fixture do not exist. The editor can still repair their tags.
    assert.deepEqual(rows, []);
    const { items } = await request("ListShortcutCollections");
    assert.equal(items.find(r => r.shortcut.id === 1).tagIDs.length, 3);
    assert.equal(items.find(r => r.shortcut.id === 2).tagIDs.length, 2);
    await group("测试组");
    await answer({ name:"个人" });
    await click("rename");
    await page.waitForFunction(() => state.messages.at(-1)?.type === "error");
    await answer({ name:"共享" });
    await click("rename");
    await el(".cl-heading strong").filter({ hasText:"共享" }).waitFor();
    await answer(null);
    await click("delete");
    assert.equal(await el(".cl-row").count(), 2);
    await answer(true);
    await click("delete");
    await page.waitForFunction(() => state.messages.at(-1)?.text === "标签已删除");
    assert.equal(await el(".cl-groups button").filter({ hasText:"共享" }).count(), 0);
  });

  await t.test("右键直达、单项编辑、首页检索、窄窗明暗主题", async () => {
    await page.setViewportSize({ width:355, height:580 });
    await page.evaluate(() => window.openPage(3));
    assert.match(await el(".cl-editor .cl-heading").textContent(), /C 网页/);
    await check("项目").check();
    await check("个人").check();
    await click("save");
    await el(".cl-selection").waitFor();
    assert.deepEqual((await request("SearchTaggedShortcuts", "项目")).map(row => row.id), [3]);
    const select = el("select");
    assert.equal(await select.isVisible(), true);
    await select.selectOption({ label:await el("option").filter({ hasText:"项目" }).textContent() });
    await search.fill("网页");
    assert.equal(await el(".cl-row").count(), 1);
    for (const theme of ["light", "dark"]) {
      await page.evaluate(theme => { document.documentElement.dataset.theme = theme; }, theme);
      for (const edit of [false, true]) {
        if (edit) await click("edit");
        const issues = await page.evaluate(() => {
          const view = document.querySelector(".cl-view");
          const problems = [...view.querySelectorAll("button.plugin-icon"), ...document.querySelectorAll(".cl-tools button")].filter(b =>
            !b.title || !b.getAttribute("aria-label") || !b.querySelector("svg"));
          const wide = [...view.querySelectorAll("button,input,select,.cl-row,.cl-toolbar,.cl-footer")].filter(el =>
            el.getBoundingClientRect().right > view.getBoundingClientRect().right + 1);
          return [view.scrollWidth - view.clientWidth, problems.length, wide.map(el => el.outerHTML)];
        });
        assert.deepEqual(issues, [0, 0, []]);
        assert.ok((await page.screenshot()).length > 4000);
        if (edit) await click("cancel");
      }
    }
    await click("edit");
    await check("项目").uncheck();
    await check("个人").uncheck();
    await click("save");
    await el(".cl-selection").waitFor();
    assert.deepEqual(await request("SearchTaggedShortcuts", ""), []);
  });

  await t.test("卸载清理、无效直达和迟到响应", async () => {
    await page.evaluate(() => window.openPage(999, "en-US"));
    assert.equal(await page.evaluate(() => state.messages.at(-1).text), "Shortcut no longer exists");
    assert.equal(await el(".cl-tools").count(), 1);
    await page.evaluate(() => { state.delay = "ListShortcutCollections"; });
    await click("refresh");
    await page.evaluate(() => {
      state.controller.abort();
      state.release();
      document.querySelector(".ext-page").textContent = "next";
    });
    await request("ListShortcutCollections");
    assert.equal(await el(".ext-page").textContent(), "next");
    assert.equal(await el(".cl-tools").count(), 0);
    assert.deepEqual(errors, []);
  });
});
