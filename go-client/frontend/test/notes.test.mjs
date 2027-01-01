import assert from "node:assert/strict";
import { test } from "node:test";
import { filterNotes, localDay, mount } from "../src/extensions/notes.js";

const today = "2028-02-29";
const items = [
  { kind: "notes", text: "便签\n样本", due: today, pinned: true },
  { kind: "tasks", text: "Review 甲", due: "2028-02-27", pinned: true },
  { kind: "tasks", text: "Review 乙", due: today },
  { kind: "tasks", text: "处理订单", due: "2028-03-01" },
  { kind: "tasks", text: "无日期", due: "" },
  { kind: "tasks", text: "已处理", due: "2028-02-28", done: true },
];

test("截止日使用本地年月日，不将午夜换算为 UTC", () => {
  assert.equal(localDay(new Date(2028, 1, 29, 0, 0)), today);
  assert.equal(localDay(new Date(2028, 1, 29, 23, 59)), today);
  assert.equal(localDay(new Date(2028, 2, 1)), "2028-03-01");
});

test("按类型、完成状态、置顶和截止日筛选，保留存储顺序", () => {
  const tasks = (filter) => filterNotes(items, "tasks", filter, "", today);
  assert.deepEqual(tasks("all"), items.slice(1));
  assert.deepEqual(tasks("open"), items.slice(1, 5));
  assert.deepEqual(tasks("done"), [items[5]]);
  assert.deepEqual(tasks("pinned"), [items[1]]);
  assert.deepEqual(tasks("today"), [items[2]]);
  assert.deepEqual(tasks("overdue"), [items[1]]);
  assert.deepEqual(filterNotes(items, "notes", "today", "", today), [items[0]]);
});

test("混合中英文、换行、日期多词匹配，搜索不执行正则", () => {
  assert.deepEqual(filterNotes(items, "tasks", "open", " 乙   rEVIEW  02-29 ", today), [items[2]]);
  assert.deepEqual(filterNotes(items, "notes", "all", "样 便", today), [items[0]]);
  assert.deepEqual(filterNotes(items, "tasks", "all", ".*", today), []);
  assert.deepEqual(filterNotes(items, "tasks", "done", "订单", today), []);
});

test("已卸载页面不挂载 DOM 或发起请求", async () => {
  const root = { innerHTML: "unchanged" };
  await mount(root, { signal: AbortSignal.abort(), api: assert.fail });
  assert.equal(root.innerHTML, "unchanged");
});
