import {test} from "node:test";
import assert from "node:assert/strict";
import {registerHooks} from "node:module";
import {setTimeout as wait} from "node:timers/promises";

// No DOM, WebView, browser profile or native APIs in these tests.
const hook = registerHooks({
  load(url, context, next) {
    if (url.endsWith("/extensions/bookmarks.css")) {
      return {format:"module", source:"", shortCircuit:true};
    }
    return next(url, context);
  },
});
const {bookmarkSelection, isBookmarkURL, mount} = await import("../src/extensions/bookmarks.js");
hook.deregister();

const fixture = n => Array.from({length:n}, (_, i) => ({
  title: `书签 ${i}`, url: `https://docs.test/${i}`, folder: "开发 / Go",
}));

test("打开和编辑仅允许完整的 HTTP(S) 网址", () => {
  for (const value of ["http://example.test", "HTTPS://文档.test/a?x=1&y=2", "http://[::1]:8080/docs#top"]) {
    assert.equal(isBookmarkURL(value), true, value);
  }
  for (const value of ["", "file:///x", "javascript:alert(1)", "data:text/html,x", "//x", "chrome://settings",
    "https://", "https:///path", "https://user@x.test", "https://x.test:0/", "https://x.test\\a", "https://x.test/\nx"]) {
    assert.equal(isBookmarkURL(value), false, value);
  }
});

test("预览按原始行号跨页勾选，默认跳过本地已有项", () => {
  const items = fixture(83);
  const p = bookmarkSelection({items, existing:[0, 42, 81]});
  assert.equal(p.count(), 80);
  assert.equal(p.checked(42), false);
  p.omitted.add(1);
  p.omitted.add(82);
  p.replace = true;
  assert.equal(p.count(), 81);
  assert.equal(p.checked(42), true);
  p.omitted.add(42);
  p.replace = false;
  assert.equal(p.count(), 78);
  assert.deepEqual(p.selected(), items.filter((_, i) => ![0,1,42,81,82].includes(i)));
  p.selectAll(false);
  assert.deepEqual(p.selected(), []);
  p.replace = true;
  assert.deepEqual(p.selected(), [items[0], items[81]]);
  p.selectAll(true);
  assert.deepEqual(p.selected(), items);
});

// Only the elements touched by async queries are needed. Collect handlers on
// EventTarget so AbortSignal removes them exactly as it does in a WebView.
function view(api) {
  const fields = new Map();
  const box = Object.assign(new EventTarget(), {
    remove() { this.removed = true; },
    querySelector(name) {
      if (!fields.has(name)) fields.set(name, Object.assign(new EventTarget(), {
        value: "", selectedIndex: 0, setAttribute() {}, removeAttribute() {},
      }));
      return fields.get(name);
    },
  });
  const root = {ownerDocument:{createElement:() => box}, replaceChildren() {}};
  const controller = new AbortController();
  const ctx = {signal:controller.signal, api, icons() {}, esc:String, lang:"zh-CN"};
  const ready = mount(root, ctx);
  return {
    ready, box, rows:box.querySelector(".bm-rows"),
    abort() { controller.abort(); },
    search(value) {
      const input = box.querySelector(".bm-search input");
      input.value = value;
      input.dispatchEvent(new Event("input"));
    },
  };
}

test("页面只请求本地列表，过期结果不覆盖新查询，卸载取消待发查询", async () => {
  const calls = [];
  const pending = Promise.withResolvers();
  const result = {items:fixture(1), count:1, total:1, offset:0, folders:[]};
  const ui = view(async (name, filter) => {
    calls.push([name, filter.query]);
    if (filter.query === "old") return pending.promise;
    return result;
  });
  await ui.ready;
  ui.search("old");
  await wait(180);
  ui.search("new");
  await wait(180);
  pending.resolve({...result, items:[], total:0});
  await wait(0);
  assert.match(ui.rows.innerHTML, /书签 0/);
  ui.search("queued");
  ui.abort();
  ui.search("detached");
  await wait(180);
  assert.equal(ui.box.removed, true);
  assert.deepEqual(calls, [["ListBookmarks",""], ["ListBookmarks","old"], ["ListBookmarks","new"]]);
});

test("初始化时离开，迟到的 API 不再绘制", async () => {
  const pending = Promise.withResolvers();
  const ui = view(() => pending.promise);
  ui.abort();
  pending.resolve({items:fixture(1), count:1, total:1, offset:0, folders:[]});
  await ui.ready;
  assert.equal(ui.rows.innerHTML, undefined);
});

test("首次载入被搜索抢先时仍拿到文件夹，后续查询只传当前页", async () => {
  const pending = Promise.withResolvers();
  const flags = [];
  const ui = view(async (_, filter) => {
    flags.push(filter.includeFolders);
    if (!filter.query) return pending.promise;
    return {items:fixture(1), count:1, total:1, offset:0, folders:filter.includeFolders ? ["开发 / Go"] : null};
  });
  ui.search("go");
  await wait(180);
  pending.resolve({items:[], count:0, total:0, offset:0, folders:[]});
  await ui.ready;
  ui.search("go lang");
  await wait(180);
  assert.match(ui.box.querySelector(".bm-folder").innerHTML, /开发 \/ Go/);
  assert.deepEqual(flags, [true, true, false]);
  ui.abort();
});
