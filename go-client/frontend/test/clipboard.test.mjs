import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";

// Vite supplies the stylesheet in production. Ignore only this module's CSS.
const css = new URL("../src/extensions/clipboard.css", import.meta.url).href;
const hooks = registerHooks({
  load(url, context, nextLoad) {
    return url === css ? { format: "module", source: "", shortCircuit: true } : nextLoad(url, context);
  },
});
const { clipboardMatches, clipboardSession, mount } = await import("../src/extensions/clipboard.js");
hooks.deregister();

function setup() {
  const ac = new AbortController();
  const calls = [], dialogs = [];
  const ctx = {
    signal: ac.signal, lang: "zh-CN",
    dialog: async options => { dialogs.push(options); return true; },
    api: async (...args) => { calls.push(args); return { status: "ok", items: [{ text: "synthetic" }] }; },
  };
  const session = clipboardSession(ctx);
  return { ac, ctx, session, calls, dialogs };
}

test("创建会话不读取内容；拒绝和过期确认不会触发任何 API", async () => {
  const { session, ctx, ac, calls } = setup();
  ctx.dialog = async () => null;
  await session.read();
  await session.current();
  session.local.items = [{ id: "1", text: "test" }];
  await session.clear(session.local);
  assert.equal(session.local.items.length, 1);
  ctx.dialog = async () => { ac.abort(); return true; };
  await session.read();
  await session.current();
  await session.load();
  await session.save("test");
  await mount(null, ctx);
  assert.deepEqual(calls, []);
  assert.deepEqual(session.local.items, []);
});

test("仅在确认后读取一次，刷新再次确认，拒绝访问或关闭时不沿用旧内容", async () => {
  const { session, ctx, calls, dialogs } = setup();
  await session.read();
  assert.deepEqual(calls, [["ReadClipboardHistory", true]]);
  assert.deepEqual(session.system.items, [{ text: "synthetic" }]);
  for (const status of ["disabled", "denied", "timeout", "unavailable", "unknown"]) {
    ctx.api = async (name, confirmed) => {
      assert.equal(name, "ReadClipboardHistory");
      assert.equal(confirmed, true);
      return { status, items: [{ text: "ignore" }] };
    };
    await session.read();
    assert.deepEqual(session.system.items, []);
    assert.equal(session.system.status, status === "unknown" ? "unavailable" : status);
  }
  assert.equal(dialogs.length, 6);
  assert.ok(dialogs.every(d => d.confirmLabel === "读取一次" && !d.message.includes("synthetic")));
});

test("读取当前文本不隐式收藏；收藏、移除和清空只调用本地接口", async () => {
  const { session, ctx, dialogs, calls } = setup();
  const item = { id: "local-id", text: "  模拟\r\n文本  " };
  ctx.api = async (name, ...args) => {
    calls.push([name, ...args]);
    if (name === "ReadClipboardCurrentText") return item.text;
    if (name === "RemoveClipboardFavorite") return [];
    return [item];
  };
  assert.equal(await session.current(), item.text);
  assert.deepEqual(session.local.items, []);
  await session.save(item.text);
  await session.remove(session.local, session.local.items[0]);
  await session.load();
  await session.clear(session.local);
  assert.deepEqual(calls, [
    ["ReadClipboardCurrentText", true], ["SaveClipboardFavorite", item.text],
    ["RemoveClipboardFavorite", "local-id"], ["ListClipboardFavorites"], ["ClearClipboardFavorites", true],
  ]);
  assert.equal(dialogs.at(-1).danger, true);
  assert.match(dialogs.at(-1).message, /1 条/);
  assert.deepEqual(session.local.items, []);
});

test("系统预览中的同文不同条目分别移除，清空仅丢弃预览", async () => {
  const { session, dialogs, calls } = setup();
  const a = { text: "<script>", timeMs: 1 }, b = { ...a, timeMs: 2 };
  session.system.items = [a, b];
  session.local.items = [{ id: "1", text: "local" }];
  await session.remove(session.system, b);
  assert.deepEqual(session.system.items, [a]);
  await session.clear(session.system);
  assert.equal(dialogs[0].danger, true);
  assert.deepEqual(session.system.items, []);
  assert.equal(session.local.items.length, 1);
  assert.deepEqual(calls, []);
});

test("退出后丢弃晚到的系统、本地和当前文本，重新进入是空会话", async () => {
  const { session, ctx, ac } = setup();
  const pending = [];
  ctx.api = name => new Promise(resolve => pending.push({ name, resolve }));
  const requests = [session.read(), session.current(), session.load()];
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(pending.length, 3);
  ac.abort();
  const items = [{ text: "late" }];
  for (const { name, resolve } of pending) {
    resolve(name === "ReadClipboardHistory" ? { status: "ok", items } : name === "ReadClipboardCurrentText" ? "late" : items);
  }
  assert.deepEqual(await Promise.all(requests), [undefined, undefined, undefined]);
  assert.deepEqual(session.system.items, []);
  assert.deepEqual(session.local.items, []);
  assert.deepEqual(setup().session.system.items, []);
});

test("搜索忽略大小写，保留正文空白和特殊字符，不执行表达式", () => {
  assert.ok(clipboardMatches("甲\nHello 中文.*", "  HELLO 中文  "));
  assert.ok(clipboardMatches("a [b]", "[b]"));
  assert.ok(!clipboardMatches("abcdef", ".*"));
  assert.ok(clipboardMatches("abc", " "));
});
