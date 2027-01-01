import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { setImmediate } from "node:timers/promises";

// Node 不处理 Vite 的样式导入。仅在导入被测模块时跳过这一份 CSS。
const hook = registerHooks({
  load(url, context, nextLoad) {
    if (url.endsWith("/extensions/audio.css")) return { format: "module", source: "", shortCircuit: true };
    return nextLoad(url, context);
  },
});
const { mount } = await import("../src/extensions/audio.js");
hook.deregister();

class Control extends EventTarget {
  attributes = new Map();
  style = { setProperty: (name, value) => this.attributes.set(name, value) };
  classList = { toggle: (name, value) => this.attributes.set(name, value) };
  setAttribute(name, value) { this.attributes.set(name, value); }
  fire(type) { this.dispatchEvent(new Event(type)); }
  click() { if (!this.disabled) this.fire("click"); }
  slide(value) { this.value = String(value); this.fire("input"); }
}

function fixture(t, lang = "zh-CN") {
  const controller = new AbortController();
  t.after(() => controller.abort());
  const controls = Object.fromEntries(["input", "output", "status", "refresh", "down", "up", "mute"].map(k => [k, new Control()]));
  const muteLabel = {};
  controls.mute.querySelector = () => muteLabel;
  const win = new Control();
  const doc = new Control();
  doc.defaultView = win;
  const timers = new Set();
  win.setInterval = fn => { timers.add(fn); return fn; };
  win.clearInterval = fn => timers.delete(fn);
  const root = {
    ownerDocument: doc,
    querySelector(selector) {
      if (selector === '[role="status"]') return controls.status;
      return controls[selector.match(/^\[data-audio="(\w+)"\]$/)?.[1] ?? selector];
    },
  };
  const calls = [];
  const ctx = {
    signal: controller.signal, lang, icons() {},
    api(...args) {
      const request = Promise.withResolvers();
      calls.push({ args, ...request });
      return request.promise;
    },
  };
  return {
    ...controls, muteLabel, win, doc, root, calls, timers,
    start: () => mount(root, ctx),
    abort: () => controller.abort(),
    tick: () => timers.forEach(fn => fn()),
    async reply(volume, muted = false) {
      calls.at(-1).resolve({ volume, muted });
      await setImmediate();
    },
  };
}

test("默认设备：先读再启用，音量边界、静音动作和手动刷新同步回读值", async t => {
  const f = fixture(t);
  const ready = f.start();
  assert.equal(f.input.disabled, true);
  assert.deepEqual(f.calls[0].args, ["GetAudioState"]);
  await f.reply(0, true);
  await ready;
  assert.equal(f.input.disabled, false);
  assert.equal(f.down.disabled, true);
  assert.equal(f.mute.title, "解除静音");
  assert.equal(f.mute.attributes.get("aria-label"), "解除静音");
  f.mute.click();
  assert.deepEqual(f.calls.at(-1).args, ["ToggleAudioMute"]);
  await f.reply(0);
  assert.equal(f.muteLabel.textContent, "静音");
  f.refresh.click();
  assert.deepEqual(f.calls.at(-1).args, ["GetAudioState"]);
  await f.reply(100);
  assert.equal(f.up.disabled, true);
  assert.equal(f.input.attributes.get("aria-valuetext"), "100%");
  f.down.click();
  assert.deepEqual(f.calls.at(-1).args, ["AdjustAudioVolume", -5]);
  await f.reply(94);
  assert.equal(f.output.textContent, "94%");
});

test("轮询、快速拖动、加减及静音串行执行，中间响应不覆盖最后的预览", async t => {
  const f = fixture(t);
  f.start();
  await f.reply(25);
  f.tick();
  for (const value of [29, 40, 55]) f.input.slide(value);
  f.up.click();
  f.mute.click();
  for (const value of [78, 85]) f.input.slide(value);
  f.tick();
  f.win.fire("focus");
  assert.equal(f.calls.length, 2);
  assert.equal(f.output.textContent, "85%");
  assert.equal(f.mute.title, "解除静音");
  for (const [volume, muted] of [[30, false], [55, false], [60, false], [60, true]]) {
    await f.reply(volume, muted);
    assert.equal(f.input.value, "85");
    assert.equal(f.output.textContent, "85%");
  }
  assert.deepEqual(f.calls.map(call => call.args), [
    ["GetAudioState"], ["GetAudioState"], ["SetAudioVolume", 55],
    ["AdjustAudioVolume", 5], ["ToggleAudioMute"], ["SetAudioVolume", 85],
  ]);
  await f.reply(84, true);
  assert.equal(f.output.textContent, "84%");
  assert.equal(f.refresh.disabled, false);
});

test("断开时清空未提交写操作，轮询恢复，不将错误解析为 HTML", async t => {
  const f = fixture(t, "en-US");
  f.start();
  await f.reply(20);
  f.input.slide(40);
  f.input.slide(90);
  f.calls.at(-1).reject(new Error("<device disconnected>"));
  await setImmediate();
  assert.equal(f.status.textContent, "<device disconnected>");
  assert.equal(f.status.hidden, false);
  assert.equal(f.input.disabled, true);
  assert.equal(f.refresh.disabled, false);
  assert.equal(f.calls.length, 2);
  f.tick();
  await f.reply(101);
  assert.equal(f.status.textContent, "Volume unavailable");
  f.tick();
  await f.reply(63, true);
  assert.equal(f.status.hidden, true);
  assert.equal(f.input.disabled, false);
  assert.equal(f.mute.title, "Unmute");
  assert.deepEqual(f.calls.slice(2).map(call => call.args), [["GetAudioState"], ["GetAudioState"]]);
});

test("隐藏暂停，恢复只刷新一次，卸载取消监听、轮询、待写操作和迟到响应", async t => {
  const f = fixture(t);
  f.start();
  await f.reply(35);
  f.doc.hidden = true;
  f.tick();
  f.doc.fire("visibilitychange");
  assert.equal(f.calls.length, 1);
  f.doc.hidden = false;
  f.doc.fire("visibilitychange");
  f.win.fire("focus");
  f.tick();
  assert.equal(f.calls.length, 2);
  await f.reply(45);
  f.input.slide(70);
  f.input.slide(72);
  f.abort();
  assert.equal(f.timers.size, 0);
  f.win.fire("focus");
  f.doc.fire("visibilitychange");
  f.mute.click();
  await f.reply(70);
  assert.equal(f.calls.length, 3);
  assert.equal(f.output.textContent, "72%");
  assert.equal(f.status.hidden, true);
});

test("卸载早于挂载或初次读取，后续不再触碰页面", async t => {
  const f = fixture(t);
  f.abort();
  await f.start();
  assert.equal(f.root.innerHTML, undefined);
  assert.equal(f.calls.length, 0);
  const g = fixture(t);
  const ready = g.start();
  g.abort();
  g.calls[0].reject(new Error("late error"));
  await ready;
  assert.equal(g.status.textContent, undefined);
  assert.equal(g.timers.size, 0);
});
