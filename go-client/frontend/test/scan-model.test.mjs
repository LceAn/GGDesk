import {test} from "node:test";
import assert from "node:assert/strict";
import {scanScope, scanIdentity, markAdded, reconcileScan, scanPayload} from "../src/scan-model.js";

const rows = () => [
  {name:"Editor", exePath:"C:/Work/Editor.exe", args:"--profile=Work", sourceType:"start_menu", category:"办公", selected:true, status:"新增"},
  {name:"Editor", exePath:"C:/Work/Editor.exe", args:"--profile=Home", sourceType:"desktop", category:"个人", selected:false, status:"新增"},
  {name:"编辑器", exePath:"C:/Work/Pro.exe", sourceType:"custom", category:"办公", selected:true, status:"已存在"},
];

test("状态、来源、多词搜索组合，筛选后仍然定位原下标", () => {
  const items = rows();
  const scope = scanScope(items,{scanFilter:"  WORK 办公 ",scanStatus:"fresh"});
  assert.deepEqual(scope.stats,{all:2,fresh:1,existing:1,selected:2});
  assert.deepEqual(scope.selected,[items[0]]);
  assert.equal(scanScope(items,{scanStatus:"selected",scanSource:"custom"}).rows[0].index,2);
  assert.equal(scanScope(items,{scanFilter:"profile=Home"}).rows[0].index,1);
  assert.equal(scanScope(items,{scanFilter:"no-results"}).rows.length,0);
});

test("翻页不扩大筛选范围，也不遗漏其他页已选项目", () => {
  const items=Array.from({length:315},(_,i)=>({...rows()[0],name:"App "+i}));
  const scope=scanScope(items,{scanPage:9});
  assert.equal(scope.pages,6);
  assert.equal(scope.slice[0].index,300);
  assert.equal(scope.selected.length,315);
  assert.equal(scanScope(items,{scanFilter:"App 314",scanPage:6}).page,1);
});

test("重复扫描保留手动分类，不把不同参数当成同一入口", () => {
  const before=rows();
  before[1].category="工作室";
  before[1].categoryEdited=true;
  const after=reconcileScan(before,rows().reverse());
  assert.equal(after[1].category,"工作室");
  assert.equal(after[2].category,"办公");
  assert.notEqual(scanIdentity(after[1]),scanIdentity(after[2]));
  assert.equal(scanIdentity({exePath:"C:\\ONE.exe"}),scanIdentity({exePath:"c:/one.exe"}));
});

test("只保留手工选择，新的默认规则和库中已保存的分类优先", () => {
  const old = rows();
  Object.assign(old[0],{category:"临时",categoryEdited:true,selected:false,selectionEdited:true});
  Object.assign(old[1],{selected:true,selectionEdited:true,candidateEdited:true});
  const latest = rows();
  latest[0].status="已存在";
  latest[0].category="库里";
  latest[0].selected=false;
  latest[1].allExes=[{path:latest[1].exePath}];
  latest[2].selected=false;
  const [stored, choice, existing] = reconcileScan(old,latest);
  assert.equal(stored.category,"库里");
  assert.equal(choice.candidateEdited,true);
  assert.equal(choice.selected,true);
  assert.equal(existing.selected,false);
});

test("加入当前筛选后其余勾选保留；重扫已入库项不再自动勾选", () => {
  const items=rows();
  items[0].allExes=[{path:"candidate"}];
  const subset=scanScope(items,{scanStatus:"fresh"}).selected;
  assert.equal(scanPayload(subset)[0].allExes,undefined);
  markAdded(items,subset);
  assert.equal(items[0].status,"已存在");
  assert.equal(items[0].selected,false);
  assert.equal(items[1].status,"新增");
  assert.equal(items[2].selected,true);
  const after=reconcileScan(rows(),items);
  assert.equal(after[0].selected,false);
});
