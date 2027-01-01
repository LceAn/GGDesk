import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { test } from "node:test";

// Optional local Playwright driver; no downloads, dev server or Wails runtime.
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require(process.env.GGDESK_TEST_PLAYWRIGHT || "playwright"));
} catch (err) {
  if (process.env.GGDESK_TEST_PLAYWRIGHT || err.code !== "MODULE_NOT_FOUND") throw err;
}

const source = (file) => readFileSync(new URL("../" + file, import.meta.url), "utf8");

async function fixture(browser, panelID = "") {
  const page = await browser.newPage({ locale: "zh-CN", timezoneId: "Asia/Shanghai" });
  page.setDefaultTimeout(4000);
  const errors = [];
  page.on("pageerror", (err) => errors.push(err.message));
  await page.route("**/*", (route) => {
    const url = new URL(route.request().url());
    if (url.origin !== "http://notes.test") return route.abort();
    if (url.pathname === "/") return route.fulfill({
      contentType: "text/html",
      body: '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><body><main class="main"><div id="root"></div></main></body></html>',
    });
    if (url.pathname === "/notes.js") return route.fulfill({
      contentType: "text/javascript", body: source("src/extensions/notes.js"),
    });
    if (url.pathname === "/notes.css") return route.fulfill({
      contentType: "text/javascript",
      body: `const style = document.createElement("style");
             style.textContent = ${JSON.stringify(source("src/extensions/notes.css"))};
             document.head.append(style);`,
    });
    return route.abort();
  });
  await page.goto("http://notes.test/");
  await page.addStyleTag({ content: source("src/style.css") });
  await page.addStyleTag({ content: source("src/plugins.css") });
  await page.addScriptTag({ content: source("node_modules/lucide/dist/umd/lucide.min.js") });
  await page.evaluate(async (panelID) => {
    const { mount } = await import("/notes.js");
    const root = document.querySelector("#root");
    const mock = window.mock = {
      controller: new AbortController(), calls: [], toasts: [], confirm: false,
      rows: [], serial: 0,
    };
    if (panelID) {
      mock.rows = Array.from({ length: 40 }, (_, i) => ({
        id: i === 39 ? panelID : String(i + 1), text: "样本" + i, kind: "notes",
        due: "", pinned: false, done: false, revision: 1, updatedAt: Date.now(),
      }));
    }
    await mount(root, {
      id: "ggdesk.notes", itemID: panelID,
      lang: "zh-CN", signal: mock.controller.signal,
      icons: () => window.lucide.createIcons(),
      toast: (text, type) => mock.toasts.push({ text, type }),
      dialog: async () => mock.confirm,
      esc(value) {
        const node = document.createElement("div");
        node.textContent = value;
        return node.innerHTML.replaceAll('"', "&quot;");
      },
      async api(name, ...args) {
        mock.calls.push([name, ...args]);
        if (mock.fail) throw new Error(mock.fail);
        if (name === "SaveNote") {
          const [entry] = args;
          const id = entry.id || String(++mock.serial);
          mock.rows = mock.rows.filter((n) => n.id !== id);
          mock.rows.unshift({ ...entry, id, revision: (entry.revision || 0) + 1, updatedAt: Date.now() });
        } else if (name === "DeleteNote") {
          mock.rows = mock.rows.filter((n) => n.id !== args[0]);
        } else if (name !== "ListNotes") throw new Error(name);
        const result = structuredClone(mock.rows);
        if (name === "ListNotes" && mock.delay) {
          await new Promise((resolve) => { mock.release = resolve; });
        }
        return result;
      },
    });
    mock.slot = root.querySelector("[data-tool-desktop]");
    if (mock.slot.childNodes.length) throw new Error("desktop slot not empty");
    mock.slot.append(document.createElement("input"));
    mock.editor = root.querySelector("textarea");
    mock.search = root.querySelector("input[type=search]");
  }, panelID);
  const click = (key) => page.locator(`[data-nt="${key}"]`).first().click();
  return { page, click, errors };
}

test("便签管理页：隔离的浏览器交互", { skip: !chromium && "未指定本机 Playwright 驱动" }, async (t) => {
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const { page, click, errors } = await fixture(browser);
  const editor = page.locator("textarea");
  const search = page.locator("input[type=search]");
  const rows = page.locator(".nt-row");
  const date = page.locator("input[type=date]");

  await t.test("草稿切换、中文输入、搜索焦点、内容转义", async () => {
    await editor.fill("未提交的便签");
    await click("tasks");
    await editor.focus();
    await page.evaluate(() => {
      const el = mock.editor;
      el.dispatchEvent(new CompositionEvent("compositionstart", { bubbles: true }));
      el.value = "候选";
      el.dispatchEvent(new InputEvent("input", { bubbles: true, isComposing: true }));
      el.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, key: "Enter", isComposing: true }));
      el.value = "中文样本";
      el.dispatchEvent(new CompositionEvent("compositionend", { bubbles: true }));
    });
    assert.equal(await page.evaluate(() => mock.calls.length), 1);
    await date.fill("2028-02-29");
    await click("draft-pin");
    await editor.press("Enter");
    assert.equal(await rows.count(), 1);
    assert.equal(await page.evaluate(() => mock.rows[0].pinned && mock.rows[0].due), "2028-02-29");
    assert.ok(await editor.evaluate((el) => document.activeElement === el && el === mock.editor));
    await click("notes");
    assert.equal(await editor.inputValue(), "未提交的便签");
    await editor.fill('<img src=x onerror="throw 1">\n第二行');
    await editor.press("Control+Enter");
    assert.equal(await rows.locator("img").count(), 0);
    assert.match(await rows.innerText(), /第二行/);
    await search.fill("找不到");
    assert.equal(await rows.count(), 0);
    await search.fill("第二");
    assert.equal(await rows.count(), 1);
    assert.ok(await search.evaluate((el) => document.activeElement === el && el === mock.search && el.selectionStart === 2));
    await search.fill("");
    await click("edit");
    await editor.fill("修改内容");
    await click("save");
    assert.match(await rows.innerText(), /修改内容/);
    await click("delete");
    assert.equal(await rows.count(), 1);
    await page.evaluate(() => { mock.confirm = true; });
    await click("delete");
    assert.equal(await rows.count(), 0);
    assert.deepEqual(await page.evaluate(() => mock.calls.at(-1)), ["DeleteNote", "2", 2]);
  });

  await t.test("完成和恢复，失败反馈，外部完成不覆盖草稿", async () => {
    await click("tasks");
    const check = page.locator('[data-nt="done"]');
    await click("done");
    assert.equal(await check.isChecked(), true);
    await page.locator("select").selectOption("open");
    assert.equal(await rows.count(), 0);
    await page.locator("select").selectOption("all");
    await click("done");
    assert.equal(await check.isChecked(), false);
    await click("pin");
    assert.equal(await page.evaluate(() => mock.rows[0].pinned), false);
    await click("edit");
    await click("clear-date");
    await editor.fill("本地草稿");
    await page.evaluate(() => { mock.fail = "模拟写入失败"; });
    await click("save");
    assert.equal(await editor.inputValue(), "本地草稿");
    assert.equal(await page.locator(".nt-error").innerText(), "模拟写入失败");
    await page.evaluate(() => {
      mock.fail = "";
      mock.rows[0].revision++;
      mock.rows[0].done = true;
    });
    await click("refresh");
    assert.equal(await editor.inputValue(), "本地草稿");
    assert.equal(await page.locator('[data-nt="save"]').isDisabled(), true);
    await click("duplicate");
    assert.equal(await rows.count(), 2);
    assert.deepEqual(await page.evaluate(() => mock.rows.map(({ text, due, done }) => [text, due, done])),
      [["本地草稿", "", false], ["中文样本", "2028-02-29", true]]);
  });

  await t.test("迟到的读取不覆盖保存，注入挂载点不被列表替换", async () => {
    await page.evaluate(() => { mock.delay = true; });
    await click("refresh");
    await editor.fill("又一条");
    await click("save");
    await page.evaluate(() => { mock.delay = false; mock.release(); });
    assert.equal(await rows.count(), 3);
    assert.ok(await page.evaluate(() => mock.slot === document.querySelector("[data-tool-desktop]") &&
      mock.slot.firstElementChild?.tagName === "INPUT"));
    assert.deepEqual(errors, []);
  });

  await t.test("明暗主题、长文本和窄窗不越界，图标按钮有名称", async () => {
    await page.evaluate(() => {
      mock.rows[0].text = "长".repeat(300);
      mock.rows[0].due = "2020-03-02";
      mock.rows.push({ ...mock.rows[0], kind: "notes", id: "large", text: "W".repeat(300) });
    });
    await click("refresh");
    for (const kind of ["tasks", "notes"]) {
      await click(kind);
      await click("edit");
      for (const width of [870, 515, 353, 288, 248]) {
        await page.setViewportSize({ width, height: 720 });
        const problems = await page.evaluate((w) => {
          document.documentElement.dataset.theme = w % 2 ? "dark" : "light";
          const view = document.querySelector(".nt-page");
          const { left, right } = view.getBoundingClientRect();
          const out = [];
          for (const node of view.querySelectorAll("button, input, select, textarea, .nt-row, .nt-text, .nt-meta, .nt-toolbar")) {
            const box = node.getBoundingClientRect();
            if (!box.width) continue;
            if (box.right > right + 1 || box.left < left - 1) out.push(node.outerHTML.slice(0, 90));
            if (node.matches("button.nt-icon") && (!node.title || !node.getAttribute("aria-label") || !node.querySelector("svg"))) {
              out.push(node.outerHTML.slice(0, 90));
            }
          }
          return out;
        }, width);
        assert.deepEqual(problems, [], kind + " " + width);
      }
      await click("cancel");
    }
  });

  await t.test("卸载后不响应事件或在途结果", async () => {
    await page.evaluate(() => { mock.delay = true; mock.rows = []; });
    await click("refresh");
    const calls = await page.evaluate(() => {
      mock.controller.abort();
      mock.release();
      window.dispatchEvent(new Event("focus"));
      return mock.calls.length;
    });
    await click("tasks");
    assert.equal(await page.evaluate(() => mock.calls.length), calls);
    assert.equal(await rows.count(), 1);
    assert.deepEqual(errors, []);
  });

  await t.test("ctx.itemID 打开首批列表之外的指定便签，刷新保留编辑且保存命中原 ID", async () => {
    const panel = await fixture(browser, "a".repeat(32));
    const input = panel.page.locator("textarea");
    assert.equal(await input.inputValue(), "样本39");
    assert.ok(await input.evaluate((el) => document.activeElement === el && el.selectionStart === 0));
    await input.fill("继续编辑");
    await panel.click("refresh");
    assert.equal(await input.inputValue(), "继续编辑");
    await panel.click("save");
    const saved = await panel.page.evaluate(() => [mock.rows.length, mock.rows[0].id, mock.rows[0].text]);
    assert.deepEqual(saved, [40, "a".repeat(32), "继续编辑"]);
    assert.deepEqual(panel.errors, []);
    await panel.page.close();
  });
});
