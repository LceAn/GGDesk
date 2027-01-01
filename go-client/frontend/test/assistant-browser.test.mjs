import assert from "node:assert/strict";
import { after, test } from "node:test";
import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { delimiter, resolve } from "node:path";

const require = createRequire(import.meta.url);
const read = path => readFileSync(new URL("../" + path, import.meta.url), "utf8");

// 与其他扩展的离线 DOM 测试共用本机已有的 Node 或 Python Playwright 驱动。
function driver() {
  try {
    return require(process.env.GGDESK_TEST_PLAYWRIGHT || "playwright").chromium;
  } catch (error) {
    if (error.code !== "MODULE_NOT_FOUND") throw error;
  }
  for (const dir of process.env.PATH.split(delimiter).filter(p => /[\\/]Scripts[\\/]?$/i.test(p))) {
    const path = resolve(dir, "../Lib/site-packages/playwright/driver/package/index.js");
    if (existsSync(path)) return require(path).chromium;
  }
}

const chromium = driver();
const options = { skip: chromium && existsSync(chromium.executablePath()) ? false : "可选：需本机 Playwright 与 Chromium" };
let browser;
after(async () => browser?.close());

async function fixture(t) {
  browser ??= await chromium.launch({ headless: true, args: ["--disable-background-networking"] });
  const page = await browser.newPage({ offline: true, serviceWorkers: "block", viewport: { width: 360, height: 740 } });
  t.after(() => page.close());
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  t.after(() => assert.deepEqual(errors, []));
  await page.route("**/*", route => route.abort());
  await page.setContent(`<!doctype html><html lang="zh-CN"><body>
    <div id="app"><div class="main-settings"><div class="settings-content">
      <div id="options"></div><div id="review"></div>
    </div></div></div></body></html>`);
  for (const name of ["style", "preferences", "scan", "extensions/assistant"]) {
    await page.addStyleTag({ content: read("src/" + name + ".css") });
  }
  await page.addStyleTag({ content: `#app, #app .main-settings, #app .settings-content {
    width:100%; min-width:0; height:auto; padding:0; display:block; overflow:visible;
  } body { display:block; overflow:auto; min-width:0; }` });
  await page.addScriptTag({ content: read("node_modules/lucide/dist/umd/lucide.min.js") });
  const module = read("src/extensions/assistant.js").replace('import "./assistant.css";', "");
  await page.addScriptTag({ type: "module", content: module + "\nwindow.assistant = {mount, review};" });
  await page.waitForFunction(() => !!window.assistant);
  await page.evaluate(() => {
    const controller = new AbortController();
    const state = window.fixture = {
      controller, calls: [], confirmations: [], excluded: [], messages: [], suggestions: [],
      options: {
        preset: "balanced", cacheEntries: 12, promptLimit: 1200,
        presets: [
          { id: "balanced", name: "通用整理", prompt: "原始提示词", defaultPrompt: "原始提示词" },
          { id: "work", name: "办公协作", prompt: "办公提示词", defaultPrompt: "办公提示词" },
        ],
      },
    };
    const ctx = {
      signal: controller.signal,
      esc(value) {
        const node = document.createElement("div");
        node.textContent = value;
        return node.innerHTML.replaceAll('"', "&quot;");
      },
      icons: () => window.lucide.createIcons(),
      toast: (...args) => state.messages.push(args),
      dialog: async () => state.confirmations.shift(),
      async api(name, ...args) {
        state.calls.push([name, ...args]);
        if (state.fail) throw new Error("fixture-key-never-render");
        if (name === "AIReviewScan") return state.suggestions;
        if (name === "ClearAIClassifyCache") {
          state.options.cacheEntries = 0;
          return;
        }
        if (name === "SaveAIClassifyOptions") {
          state.options.preset = args[0];
          for (const p of state.options.presets) p.prompt = args[1][p.id];
        } else if (name !== "GetAIClassifyOptions") {
          throw new Error("unexpected API");
        }
        return structuredClone(state.options);
      },
    };
    state.mount = () => window.assistant.mount(document.querySelector("#options"), ctx);
    state.review = items => window.assistant.review(document.querySelector("#review"), ctx, items, indices => {
      state.excluded.push(indices);
      return state.accepted;
    });
  });
  return page;
}

const control = name => `[data-ai="${name}"]`;

test("预设切换保留草稿，校验、还原、失败重试、保存和清缓存相互独立", options, async t => {
  const page = await fixture(t);
  await page.evaluate(() => fixture.mount());
  const prompt = page.locator(control("prompt"));
  const save = page.locator(control("save"));
  assert.equal(await save.isDisabled(), true);
  await prompt.fill("草稿 </textarea> & 示例");
  await page.selectOption(control("preset"), "work");
  assert.equal(await prompt.inputValue(), "办公提示词");
  await prompt.fill(" ");
  assert.equal(await save.isDisabled(), true);
  await prompt.fill("很".repeat(1201));
  assert.equal(await save.isDisabled(), true);
  await page.click(control("reset"));
  assert.equal(await prompt.inputValue(), "办公提示词");
  await prompt.fill("新的办公规则");
  await page.evaluate(() => { fixture.fail = true; });
  await save.click();
  assert.equal(await prompt.inputValue(), "新的办公规则");
  assert.equal(await save.isEnabled(), true);
  assert.doesNotMatch(await page.evaluate(() => JSON.stringify(fixture.messages)), /fixture-key/);
  await page.evaluate(() => { fixture.fail = false; });
  await save.click();
  assert.deepEqual(await page.evaluate(() => fixture.calls.at(-1)), [
    "SaveAIClassifyOptions", "work", { balanced: "草稿 </textarea> & 示例", work: "新的办公规则" },
  ]);
  await page.evaluate(() => fixture.mount());
  assert.equal(await page.inputValue(control("preset")), "work");
  await page.selectOption(control("preset"), "balanced");
  assert.equal(await prompt.inputValue(), "草稿 </textarea> & 示例");
  await page.evaluate(() => fixture.confirmations.push(null, true));
  await page.click(control("clear"));
  assert.equal(await page.textContent(control("entries")), "12 条");
  await page.click(control("clear"));
  assert.equal(await page.textContent(control("entries")), "0 条");
  assert.equal(await page.isDisabled(control("clear")), true);
  assert.equal(await save.isEnabled(), true);
  assert.equal(await page.evaluate(() => fixture.calls.filter(([name]) => name === "ClearAIClassifyCache").length), 1);
  await page.evaluate(() => fixture.controller.abort());
  await save.click();
  assert.equal(await page.evaluate(() => fixture.calls.at(-1)[0]), "ClearAIClassifyCache");
});

test("可疑项预览只接受本批编号，勾选与第二次确认才触发一次原下标回调", options, async t => {
  const page = await fixture(t);
  await page.evaluate(async () => {
    fixture.confirmations.push(true, null, true, true);
    fixture.suggestions = [
      { index: 2, reason: "<img src=x onerror=alert(1)>", command: "never-persist" },
      { index: 0, reason: "卸载入口" }, { index: 2, reason: "重复" }, { index: 9, reason: "越界" },
      { index: "1", reason: "错误类型" }, { index: 1, reason: "" },
    ];
    await fixture.review([{ name: "卸载" }, { name: "主程序" }, { name: "说明", lnkPath: "C:\\private\\readme.lnk" }]);
  });
  const choices = page.locator(".assistant-suggestion input");
  const apply = page.locator(control("exclude"));
  assert.equal(await choices.count(), 2);
  assert.equal(await page.locator("#review input:checked, #review img").count(), 0);
  assert.equal(await apply.isDisabled(), true);
  assert.doesNotMatch(await page.textContent("#review"), /private|主程序|越界|never-persist|重复/);
  assert.match(await page.textContent("#review"), /<img src=/);
  await choices.nth(1).check();
  await apply.click();
  assert.deepEqual(await page.evaluate(() => fixture.excluded), []);
  await apply.click();
  assert.deepEqual(await page.evaluate(() => fixture.excluded), [[2]]);
  assert.equal(await choices.nth(1).isDisabled(), true);
  assert.equal(await apply.isDisabled(), true);
  await choices.nth(0).check();
  await apply.click();
  assert.deepEqual(await page.evaluate(() => fixture.excluded), [[2], [0]]);
  assert.equal(await page.evaluate(() => fixture.calls.length), 1);
  assert.match(await page.textContent("#review"), /已取消勾选 2 项/);
});

test("批次过期时不标为成功，模型错误不显示为无可疑项或回显错误正文", options, async t => {
  const page = await fixture(t);
  await page.evaluate(async () => {
    fixture.confirmations.push(true, true, true, true);
    fixture.accepted = false;
    fixture.suggestions = [{ index: 0, reason: "疑似说明文件" }];
    await fixture.review([{ name: "说明" }]);
  });
  await page.locator(".assistant-suggestion input").check();
  await page.click(control("exclude"));
  assert.match(await page.textContent("#review"), /已变化/);
  await page.evaluate(async () => {
    fixture.fail = true;
    await fixture.review([{ name: "说明" }]);
  });
  assert.match(await page.textContent("#review"), /中断/);
  assert.doesNotMatch(await page.textContent("#review"), /无可疑项|fixture-key/);
  await page.evaluate(async () => {
    fixture.fail = false;
    fixture.suggestions = [];
    await fixture.review([{ name: "主程序" }]);
  });
  assert.match(await page.textContent("#review"), /无可疑项/);
  assert.equal(await page.locator(control("exclude")).count(), 0);
});

test("窄窗、宽窗与明暗主题下长文案不溢出；离开后预览事件解绑", options, async t => {
  const page = await fixture(t);
  await page.evaluate(async () => {
    await fixture.mount();
    fixture.confirmations.push(true, true);
    fixture.suggestions = [{ index: 0, reason: "这是很长的原因".repeat(20) }];
    await fixture.review([{ name: "a".repeat(120), exePath: "C:\\test\\demo.exe" }]);
  });
  for (const width of [300, 360, 900]) {
    await page.setViewportSize({ width, height: 800 });
    for (const theme of ["light", "dark"]) {
      const problems = await page.evaluate(theme => {
        document.documentElement.dataset.theme = theme;
        const parts = document.querySelectorAll(".assistant-options, .assistant-review, .assistant-row, .assistant-suggestion, button, select");
        return [...parts].filter(node => {
          if (node.tagName === "BUTTON" && (!node.title || !node.getAttribute("aria-label") || !node.querySelector("svg"))) return true;
          return node.scrollWidth > node.clientWidth + 1 || node.getBoundingClientRect().right > innerWidth + 1;
        }).map(node => node.className);
      }, theme);
      assert.deepEqual(problems, [], `${width}px ${theme}`);
    }
  }
  await page.locator(".assistant-suggestion input").check();
  await page.evaluate(() => fixture.controller.abort());
  await page.click(control("exclude"));
  assert.deepEqual(await page.evaluate(() => fixture.excluded), []);
});
