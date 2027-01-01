import assert from "node:assert/strict";
import { createRequire, registerHooks } from "node:module";
import { test } from "node:test";
import { readFileSync } from "node:fs";

const css = new URL("../src/extensions/portable.css", import.meta.url).href;
const hooks = registerHooks({
  load(url, context, next) {
    return url === css ? { format: "module", source: "", shortCircuit: true } : next(url, context);
  },
});
const { mount, portableDiff, portableBytes } = await import("../src/extensions/portable.js");
hooks.deregister();

test("按实际落盘内容比较四份名单，保留大小写变化和清空操作", () => {
  const before = {
    rules: { enable_blacklist: "true", min_kb: "20" },
    lists: { blocklist: ["A.exe"], ignored_dirs: ["x"], prog_runtimes: [], bad_path_keywords: ["测试"] },
  };
  const after = structuredClone(before);
  assert.deepEqual(portableDiff(before, after), { rules: [], lists: [], changed: false });
  after.rules.min_kb = "80";
  after.lists.blocklist = ["a.exe"];
  after.lists.ignored_dirs = [];
  after.lists.prog_runtimes = ["node.exe"];
  after.lists.bad_path_keywords.push("new");
  assert.deepEqual(portableDiff(before, after), {
    changed: true, rules: ["min_kb"],
    lists: [
      { key: "blocklist", added: ["a.exe"], removed: ["A.exe"] },
      { key: "ignored_dirs", added: [], removed: ["x"] },
      { key: "prog_runtimes", added: ["node.exe"], removed: [] },
      { key: "bad_path_keywords", added: ["new"], removed: [] },
    ],
  });
  assert.deepEqual(before.lists.blocklist, ["A.exe"]);
});

test("字节数按二进制单位显示，卸载后的挂载不请求数据", async () => {
  for (const [bytes, expected] of [[0, "0 B"], [1024, "1 KiB"], [1536, "1.5 KiB"], [3 * 1024 ** 2, "3 MiB"]]) {
    assert.equal(portableBytes(bytes, "zh-CN"), expected);
  }
  await mount(null, { signal: AbortSignal.abort() });
});

// Use an installed driver only. The page has no network or native bindings.
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require(process.env.GGDESK_TEST_PLAYWRIGHT || process.argv[2] || "playwright"));
} catch (err) {
  if (process.env.GGDESK_TEST_PLAYWRIGHT || process.argv[2] || err.code !== "MODULE_NOT_FOUND") throw err;
}
const source = name => readFileSync(new URL("../" + name, import.meta.url), "utf8");

test("离线插件页：预览、确认、缓存和卸载", { skip: !chromium && "未指定本机 Playwright 驱动", timeout: 90000 }, async t => {
  const browser = await chromium.launch({ headless: true, args: ["--disable-background-networking", "--disable-sync"] });
  t.after(() => browser.close());
  const page = await browser.newPage({ offline: true, locale: "zh-CN", viewport: { width: 320, height: 680 } });
  page.setDefaultTimeout(4500);
  const errors = [];
  page.on("pageerror", err => errors.push(err.message));
  await page.setContent(`<!doctype html><html lang="zh-CN"><body>
    <div id="app"><div class="main-settings" style="width:100%;height:100vh;overflow:auto;padding:12px">
    <div class="ext-page" id="root"></div></div></div></body></html>`);
  for (const name of ["style", "prism", "preferences", "plugins", "extensions/portable"]) {
    await page.addStyleTag({ content: source("src/" + name + ".css") });
  }
  await page.addScriptTag({ content: source("node_modules/lucide/dist/umd/lucide.min.js") });
  await page.addScriptTag({ type: "module", content: source("src/extensions/portable.js")
    .replace('import "./portable.css";', "") + "\nwindow.mountPortable = mount;" });
  await page.waitForFunction(() => window.mountPortable);
  await page.evaluate(async () => {
    const before = {
      version: 1, rules: { min_kb: "50", max_mb: "0", enable_blacklist: "true", target_extensions: ".exe" },
      lists: { blocklist: ["old.exe"], ignored_dirs: ["X"], prog_runtimes: [], bad_path_keywords: [] },
    };
    const after = structuredClone(before);
    after.rules = { min_kb: "100", max_mb: "200", enable_blacklist: "false", target_extensions: ".exe, " + "a".repeat(120) };
    after.lists.blocklist = ["<img src=x onerror=bad()>", ...Array.from({ length: 38 }, (_, i) => "test" + i)];
    after.lists.ignored_dirs = [];
    after.lists.bad_path_keywords = ["x".repeat(1000)];
    const f = window.fixture = {
      ac: new AbortController(), calls: [], dialogs: [], toasts: [], native: 0, reloads: 0, clears: 0, draft: true,
      stats: { entries: 2, bytes: 1536 }, confirmed: false,
      result: { file: "sample" + "x".repeat(130) + ".json", token: "token-1", before, after },
    };
    f.mount = async lang => {
      f.ac.abort();
      f.ac = new AbortController();
      await window.mountPortable(document.querySelector("#root"), {
        lang, signal: f.ac.signal, icons: () => lucide.createIcons({ icons: lucide.icons }),
        esc(value) {
          const span = document.createElement("span");
          span.textContent = value;
          return span.innerHTML.replaceAll('"', "&quot;");
        },
        toast: (...args) => f.toasts.push(args),
        native(fn) { f.native++; return fn(); },
        async dialog(options) {
          f.dialogs.push(options);
          if (f.delayDialog) return new Promise(resolve => { f.release = resolve; });
          return f.confirmed;
        },
        hasRulesDraft: () => f.draft,
        async reloadSettings() { f.reloads++; f.draft = false; },
        clearIconCache() { f.clears++; },
        async api(name, ...args) {
          f.calls.push([name, ...args]);
          if (name === f.fail) throw new Error("合成错误 <i>");
          switch (name) {
            case "GetPortableRulesSummary":
              return { version: 1, rules: 14, lists: { blocklist: 1, ignored_dirs: 1, prog_runtimes: 0, bad_path_keywords: 0 } };
            case "GetPortableIconCacheStats": return structuredClone(f.stats);
            case "ExportPortableRules": return "rules.json";
            case "PreviewPortableRules": return structuredClone(f.result);
            case "ApplyPortableRules":
              if (f.delayWrite) return new Promise(resolve => { f.finishWrite = resolve; });
              return;
            case "ClearPortableIconCache": f.stats = { entries: 0, bytes: 0 }; return;
            default: throw new Error(name);
          }
        },
      });
    };
    await f.mount("zh-CN");
  });
  const click = action => page.locator(`[data-portable="${action}"]:visible`).first().click();
  const calls = name => page.evaluate(name => fixture.calls.filter(args => args[0] === name), name);
  const checkLayout = async () => {
    assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll(
      ".gg-portable, .pt-heading, .pt-counts, .pt-actions, .pt-change, .pt-preview, .gg-portable button, .gg-portable li"
    )].filter(el => el.clientWidth && el.scrollWidth > el.clientWidth + 1).map(el => el.className)), []);
    assert.equal(await page.locator(".gg-portable :is(img,i,button:not([title]),button:not([aria-label]))").count(), 0);
  };

  await t.test("首屏只读、取消文件选择、导出已保存的规则", async () => {
    assert.deepEqual(await page.evaluate(() => fixture.calls), [["GetPortableRulesSummary"], ["GetPortableIconCacheStats"]]);
    assert.match(await page.locator(".pt-stats").textContent(), /2 条 · 1.5 KiB/);
    assert.equal(await page.locator(".pt-counts dd").count(), 4);
    assert.ok(await page.locator(".pt-draft").isVisible());
    await checkLayout();
    await click("export");
    assert.equal((await calls("ExportPortableRules")).length, 1);
    await page.evaluate(() => { fixture.saved = fixture.result; fixture.result = {}; });
    await click("preview");
    assert.ok(await page.locator(".pt-preview").isHidden());
    assert.equal(await page.evaluate(() => fixture.native), 2);
    await page.evaluate(() => { fixture.result = fixture.saved; });
  });

  await t.test("转义、分页、窄窗和明暗主题、相同内容禁止应用", async () => {
    await click("preview");
    assert.equal(await page.locator(".pt-change").count(), 4);
    assert.equal(await page.locator(".pt-preview details").count(), 3);
    await page.locator(".pt-preview summary").first().click();
    assert.match(await page.locator(".pt-preview li").first().textContent(), /<img src=x/);
    assert.equal(await page.locator(".pt-preview li:visible").count(), 30);
    await click("next");
    assert.equal(await page.locator(".pt-preview li:visible").count(), 10);
    await page.locator(".pt-preview summary").last().click();
    for (const [width, theme] of [[250, "dark"], [320, "light"], [800, "dark"]]) {
      await page.setViewportSize({ width, height: 680 });
      await page.evaluate(theme => { document.documentElement.dataset.theme = theme; }, theme);
      await checkLayout();
    }
    await click("cancel");
    await page.evaluate(() => { fixture.result = { ...fixture.saved, after: fixture.saved.before }; });
    await click("preview");
    assert.equal(await page.locator('[data-portable="apply"]').count(), 0);
    assert.ok(await page.locator(".pt-preview").isVisible());
    await page.evaluate(() => { fixture.result = fixture.saved; });
  });

  await t.test("拒绝覆盖草稿、过期失败、成功应用仅重载一次", async () => {
    await click("preview");
    await click("apply");
    assert.match(await page.evaluate(() => fixture.dialogs.at(-1).message), /未保存的规则草稿/);
    assert.deepEqual(await calls("ApplyPortableRules"), []);
    assert.equal(await page.evaluate(() => fixture.reloads), 0);
    await page.evaluate(() => { fixture.confirmed = true; fixture.fail = "ApplyPortableRules"; });
    await click("apply");
    assert.ok(await page.locator(".pt-preview").isHidden());
    assert.equal(await page.locator(".pt-error").textContent(), "合成错误 <i>");
    assert.equal(await page.evaluate(() => fixture.reloads), 0);
    await page.evaluate(() => { fixture.fail = ""; });
    await click("preview");
    await click("apply");
    assert.deepEqual((await calls("ApplyPortableRules")).at(-1),
      ["ApplyPortableRules", await page.evaluate(() => fixture.saved.after), "token-1", true]);
    assert.equal(await page.evaluate(() => fixture.reloads), 1);
    assert.ok(await page.locator(".pt-draft").isHidden());
    assert.ok(await page.locator(".pt-preview").isHidden());
  });

  await t.test("缓存确认、失败保留内存、成功后清理并复查", async () => {
    await page.evaluate(() => { fixture.confirmed = false; });
    await click("clear");
    assert.deepEqual(await calls("ClearPortableIconCache"), []);
    assert.match(await page.evaluate(() => fixture.dialogs.at(-1).message), /自定义图标会保留/);
    await page.evaluate(() => { fixture.confirmed = true; fixture.fail = "ClearPortableIconCache"; });
    await click("clear");
    assert.equal(await page.evaluate(() => fixture.clears), 0);
    await page.evaluate(() => { fixture.fail = ""; });
    await click("clear");
    assert.deepEqual((await calls("ClearPortableIconCache")).at(-1), ["ClearPortableIconCache", true]);
    assert.equal(await page.evaluate(() => fixture.clears), 1);
    assert.equal(await page.locator(".pt-stats").textContent(), "0 条 · 0 B");
    await page.evaluate(() => { fixture.fail = "GetPortableIconCacheStats"; });
    await click("refresh");
    assert.ok(await page.locator('[data-portable="clear"]').isDisabled());
    await page.evaluate(() => { fixture.fail = ""; fixture.stats.entries = 3; });
    await click("refresh");
    assert.match(await page.locator(".pt-stats").textContent(), /3 条/);
  });

  await t.test("重复点击和卸载后的确认均不产生写入", async () => {
    await page.evaluate(async () => { await fixture.mount("en-US"); fixture.delayDialog = true; });
    await page.setViewportSize({ width: 320, height: 640 });
    await click("preview");
    await checkLayout();
    const n = (await calls("ApplyPortableRules")).length;
    const count = await page.evaluate(() => fixture.dialogs.length);
    await click("apply");
    await page.evaluate(() => {
      document.querySelector('[data-portable="apply"]').click();
      fixture.ac.abort();
      fixture.release(true);
    });
    assert.equal(await page.evaluate(() => fixture.dialogs.length), count + 1);
    assert.equal((await calls("ApplyPortableRules")).length, n);
    assert.equal(await page.locator(".gg-portable").count(), 0);
  });
  await t.test("已确认的写入返回时，不重置切页后新建的规则草稿", async () => {
    await page.evaluate(async () => {
      fixture.delayDialog = false;
      fixture.delayWrite = true;
      await fixture.mount("zh-CN");
    });
    await click("preview");
    await click("apply");
    assert.ok(await page.locator(".pt-progress").isVisible());
    const reloads = await page.evaluate(() => fixture.reloads);
    await page.evaluate(() => {
      fixture.ac.abort();
      fixture.draft = true;
      fixture.finishWrite();
    });
    assert.equal(await page.evaluate(() => fixture.reloads), reloads);
    assert.equal(await page.evaluate(() => fixture.draft), true);
  });
  assert.deepEqual(errors, []);
});
