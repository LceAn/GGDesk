import assert from "node:assert/strict";
import { test } from "node:test";
import { launcherSections, validSort, smartHint } from "../src/sections.js";

const rows = [
  { id: 7, pinned: true },
  { id: 5, runCount: 10, lastRunAt: "2026-12-26 14:00:00" },
  { id: 4, runCount: 1, lastRunAt: "2026-12-30 12:00:00" },
  { id: 2 },
];
const state = { query: "", selectedCategory: "全部", sortBy: "smart" };

test("smart preserves backend order, separates pins, used and never launched", () => {
  const result = launcherSections(rows, state);
  assert.deepEqual(result.items.map(x => x.id), [7,5,4,2]);
  assert.deepEqual(result.sections.map(x => [x.label,x.count]), [["已固定",1],["常用优先",2],["尚未使用",1]]);
  assert.deepEqual(launcherSections([], state), {items:[],sections:[]});
});
test("normal layout keeps the recent group and never duplicates a pin", () => {
  const result = launcherSections(rows, {...state,sortBy:"count"});
  assert.deepEqual(result.items.map(x => x.id), [4,5,7,2]);
  assert.equal(result.sections[0].label,"最近使用");
  assert.deepEqual(rows.map(x => x.id),[7,5,4,2]);
});
test("search and category results never reorder keyboard positions", () => {
  const reordered=[rows[2],rows[0],rows[3]];
  for (const patch of [{query:"a"},{selectedCategory:"编辑"}]) {
    const result=launcherSections(reordered,{...state,...patch});
    assert.deepEqual(result.items,reordered);
    assert.equal(result.sections.length,1);
  }
});
test("persisted sort and hints remain understandable", () => {
  assert.ok(validSort("smart"));
  assert.ok(!validSort("unknown"));
  assert.match(smartHint(rows[1]), /10 次/);
  assert.match(smartHint(rows[3]), /尚未使用/);
  assert.match(smartHint(rows[1],"en-US"),/Launched 10 times/);
});

test("recent order survives a settings reload without pulling pins into a separate group", () => {
  assert.ok(validSort("recent"));
  const result = launcherSections(rows, { ...state, sortBy: "recent" });
  assert.deepEqual(result.items, rows);
  assert.equal(result.sections.length, 1);
});

test("the desktop snapshot groups by category except during search, manual sort or minimal mode", () => {
  const desktop = { ...state, selectedCategory: "Windows 桌面", categories: ["工具", "办公"] };
  const items = [{ id: 1, category: "办公" }, { id: 2, category: "工具" }, { id: 3, category: "办公" }];
  const arrange = patch => launcherSections(items, { ...desktop, ...patch }, "Windows 桌面");
  assert.deepEqual(arrange({}).items.map(item => item.id), [2, 1, 3]);
  assert.deepEqual(arrange({}).sections.map(s => [s.label, s.count]), [["工具", 1], ["办公", 2]]);
  for (const patch of [{ query: "a" }, { sortBy: "custom" }, { layout: "minimal" }, { selectedCategory: "桌面" }]) {
    assert.deepEqual(arrange(patch).items, items);
  }
});
