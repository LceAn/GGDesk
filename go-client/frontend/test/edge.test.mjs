import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { setImmediate } from "node:timers/promises";

const hook = registerHooks({
  load(url, context, next) {
    if (url.endsWith("/extensions/edge.css")) return { format: "module", source: "", shortCircuit: true };
    return next(url, context);
  },
});
const { mount } = await import("../src/extensions/edge.js");
hook.deregister();

class Control extends EventTarget {
  attributes = new Map();
  style = { setProperty: (key, value) => this.attributes.set(key, value) };
  setAttribute(key, value) { this.attributes.set(key, value); }
  fire(type, value) {
    if (value !== undefined) this.value = value;
    this.dispatchEvent(new Event(type));
  }
}

const settings = { enabled: false, side: "left", source: "frequent", delayMs: 400, category: "默认" };

async function fixture(t, names = ["默认", "A <B>"]) {
  const controller = new AbortController();
  t.after(() => controller.abort());
  const selectors = ["#edge-enabled", "#edge-delay", "output", "#edge-category", ".edge-category", "[role=status]"];
  const controls = Object.fromEntries(selectors.map(sel => [sel, new Control()]));
  const [enabled, delay, output, category, row, status] = Object.values(controls);
  const buttons = Object.fromEntries(["left", "right", "frequent", "recent", "pinned", "category"].map(value => [
    value, Object.assign(new Control(), { value, dataset: { edgeKey: ["left", "right"].includes(value) ? "side" : "source" } }),
  ]));
  const root = {
    querySelector: sel => controls[sel],
    querySelectorAll: sel => sel === "[data-edge-key]" ? Object.values(buttons) : [],
  };
  const calls = [], saves = [];
  await mount(root, {
    signal: controller.signal,
    lang: "zh-CN",
    icons() {},
    esc: value => value.replaceAll("<", "&lt;").replaceAll(">", "&gt;"),
    api(name, ...args) {
      calls.push([name, ...args]);
      if (name === "GetEdgeBarSettings") return Promise.resolve(settings);
      if (name === "GetCategories") return names ? Promise.resolve(names) : Promise.reject(new Error("offline"));
      assert.equal(name, "SaveEdgeBarSettings");
      const request = Promise.withResolvers();
      saves.push({ ...request, value: args[0] });
      return request.promise;
    },
  });
  return { root, enabled, delay, output, category, row, status, buttons, saves, calls, controller };
}

test("边缘栏：只读初始化、分类转义和停留时间预览", async t => {
  const f = await fixture(t);
  assert.deepEqual(f.calls, [["GetEdgeBarSettings"], ["GetCategories", false]]);
  assert.match(f.root.innerHTML, /A &lt;B&gt;/);
  assert.equal(f.enabled.checked, false);
  assert.equal(f.row.hidden, true);
  assert.equal(f.buttons.left.attributes.get("aria-pressed"), "true");
  f.delay.fire("input", "2000");
  assert.equal(f.output.textContent, "2000 毫秒");
  assert.equal(f.delay.attributes.get("--progress"), "100%");
  assert.equal(f.saves.length, 0);
  f.delay.fire("change", "2000");
  assert.deepEqual(f.saves[0].value, { ...settings, delayMs: 2000 });
  f.saves[0].resolve(f.saves[0].value);
  await setImmediate();
});

test("边缘栏：快速改动合并，失败恢复上次已保存值", async t => {
  const f = await fixture(t);
  f.enabled.checked = true;
  f.enabled.fire("change");
  f.buttons.right.fire("click");
  f.buttons.category.fire("click");
  f.category.fire("change", "A <B>");
  assert.equal(f.row.hidden, false);
  assert.equal(f.saves.length, 1);
  assert.deepEqual(f.saves[0].value, { ...settings, enabled: true });
  f.saves[0].resolve(f.saves[0].value);
  await setImmediate();
  assert.deepEqual(f.saves[1].value, { ...settings, enabled: true, side: "right", source: "category", category: "A <B>" });
  f.saves[1].reject(new Error("<write failed>"));
  await setImmediate();
  assert.equal(f.enabled.checked, true);
  assert.equal(f.buttons.left.attributes.get("aria-pressed"), "true");
  assert.equal(f.row.hidden, true);
  assert.equal(f.status.textContent, "<write failed>");
  f.buttons.pinned.fire("click");
  assert.equal(f.status.hidden, true);
  assert.equal(f.saves[2].value.source, "pinned");
  f.saves[2].resolve(f.saves[2].value);
  await setImmediate();
});

test("边缘栏：分类缺失不影响开关；离开时取消监听和待写入值", async t => {
  const f = await fixture(t, null);
  f.buttons.category.fire("click");
  assert.equal(f.status.textContent, "分类暂不可用");
  assert.equal(f.category.disabled, true);
  f.buttons.recent.fire("click");
  f.controller.abort();
  f.saves[0].resolve(f.saves[0].value);
  await setImmediate();
  f.delay.fire("change", "700");
  f.enabled.fire("change");
  f.buttons.pinned.fire("click");
  assert.equal(f.saves.length, 1);
  assert.equal(f.output.textContent, "400 毫秒");
});

test("边缘栏：卸载后的初始响应不更新页面", async () => {
  const root = {};
  const controller = new AbortController();
  const pending = mount(root, { signal: controller.signal, api: async () => [] });
  controller.abort();
  await pending;
  assert.equal(root.innerHTML, undefined);
});
