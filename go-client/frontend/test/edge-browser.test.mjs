import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { test } from "node:test";

const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require(process.env.GGDESK_TEST_PLAYWRIGHT || "playwright"));
} catch (err) {
  if (process.env.GGDESK_TEST_PLAYWRIGHT || err.code !== "MODULE_NOT_FOUND") throw err;
}

const read = path => readFileSync(new URL("../" + path, import.meta.url), "utf8");

test("边缘栏：隔离 DOM 中验证主题、图标、窄窗及分类切换", {
  skip: !chromium && "未指定本机 Playwright 驱动",
}, async t => {
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin !== "http://edge.test") return route.abort();
    if (url.pathname === "/") return route.fulfill({
      contentType: "text/html",
      body: '<!doctype html><meta charset="utf-8"><div id="app"><main class="main-settings"><div class="ext-page"></div></main></div>',
    });
    if (url.pathname === "/edge.js") return route.fulfill({
      contentType: "text/javascript", body: read("src/extensions/edge.js"),
    });
    if (url.pathname === "/edge.css") return route.fulfill({ contentType: "text/javascript", body: "" });
    return route.abort();
  });
  await page.goto("http://edge.test/");
  for (const name of ["style", "plugins", "prism", "preferences", "extensions/edge"]) {
    await page.addStyleTag({ content: read("src/" + name + ".css") });
  }
  await page.addScriptTag({ content: read("node_modules/lucide/dist/umd/lucide.min.js") });

  for (const lang of ["zh-CN", "en-US"]) {
    const result = await page.evaluate(async lang => {
      const { mount } = await import("/edge.js");
      const root = document.querySelector(".ext-page");
      const controller = new AbortController();
      const category = '研发"<img src=x> & ' + "长分类".repeat(55);
      const saves = [];
      await mount(root, {
        lang, signal: controller.signal,
        esc(text) {
          const node = document.createElement("div");
          node.textContent = text;
          return node.innerHTML.replaceAll('"', "&quot;");
        },
        icons: () => window.lucide.createIcons(),
        async api(name, value) {
          if (name === "GetCategories") return ["默认", category];
          if (name === "GetEdgeBarSettings") return { enabled: false, side: "left", delayMs: 400, source: "frequent", category: "默认" };
          if (name !== "SaveEdgeBarSettings") throw new Error(name);
          saves.push(value);
          return value;
        },
      });
      const fire = async selector => {
        root.querySelector(selector).click();
        await Promise.resolve();
      };
      await fire("#edge-enabled");
      await fire("button[value=right]");
      await fire("button[value=category]");
      const select = root.querySelector("select");
      select.value = category;
      select.dispatchEvent(new Event("change", { bubbles: true }));
      await Promise.resolve();
      const overflow = [];
      const colors = new Set();
      for (const theme of ["light", "dark"]) {
        document.documentElement.dataset.theme = theme;
        for (const width of [190, 240, 300, 331, 400, 510, 511, 700]) {
          root.style.width = width + "px";
          const r = root.getBoundingClientRect();
          const inputs = root.querySelectorAll("button, select, .edge-delay, output, .ext-switch, .edge-options");
          for (const el of inputs) {
            const box = el.getBoundingClientRect();
            if (box.width === 0 || box.left < r.left - 1 || box.right > r.right + 1 ||
              (el.tagName !== "SELECT" && el.scrollWidth > el.clientWidth + 1)) {
              overflow.push([theme, width, el.outerHTML.slice(0, 60), el.scrollWidth, el.clientWidth]);
            }
          }
        }
        colors.add(getComputedStyle(root.querySelector(".ext-edge")).color);
      }
      controller.abort();
      await fire('button[value="recent"]');
      return {
        overflow, saves: saves.map(x => x.source), category: saves.at(-1).category === category, colors: colors.size,
        icons: root.querySelectorAll("button[aria-label][title] svg").length,
        selected: root.querySelectorAll('button[aria-pressed="true"]').length,
        injected: !!root.querySelector("img"),
      };
    }, lang);
    assert.deepEqual(result, {
      overflow: [], saves: ["frequent", "frequent", "category", "category"], category: true,
      colors: 2, icons: 6, selected: 2, injected: false,
    }, lang);
  }
  assert.deepEqual(errors, []);
});
