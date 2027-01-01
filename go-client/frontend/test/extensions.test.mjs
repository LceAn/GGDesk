import assert from "node:assert/strict";
import test from "node:test";
import {readFileSync} from "node:fs";
import {fillSearchTemplate} from "../src/calc.js";
import {enabled, pluginActions, pluginSearches, extensionHost} from "../src/extensions/host.js";
import {filterPlugins, pluginNav, pluginStorePage, pluginPin, pluginIcon, pluginName, pluginFeatures, pluginPermissionText, pluginViewID, pluginRows, officialTool, tileColorVars, tileMaterial, materialChoice} from "../src/plugins.js";

const json = path => JSON.parse(readFileSync(new URL("../../plugins/" + path, import.meta.url), "utf8"));
const catalog = json("catalog.json").filter(({id}) => id.startsWith("ggdesk."));
const active = info => ({ info, installed:true, enabled:true, offline:true });
const state = {plugins:catalog.map(active), lang:"zh-CN"};

test("发行目录中的扩展都具有专属图标、双语说明和权限映射", () => {
  const schema = json("manifest.schema.json").properties;
  assert.equal(catalog.length,25);
  assert.deepEqual(new Set(schema.tool.enum),new Set(catalog.map(p=>p.tool).filter(Boolean)));
  assert.deepEqual(new Set(schema.id.anyOf[1].enum),new Set(catalog.map(p=>p.id)));
  for (const info of catalog) {
    assert.equal(officialTool(info.id),info.id.slice(7));
    assert.notEqual(pluginIcon(info.id),"puzzle");
    assert.equal(pluginName(info,"zh-CN"),info.name);
    assert.doesNotMatch(pluginFeatures(info,"en-US"),/\p{Script=Han}/u);
    assert.notEqual(pluginName(info,"en-US"),info.name);
    for (const p of info.permissions) {
      for (const lang of ["en-US","zh-CN"]) assert.notEqual(pluginPermissionText({permissions:[p]},lang),p);
    }
    assert.equal(filterPlugins(state.plugins,"enabled",info.id)[0].info.id,info.id);
  }
  assert.equal(pluginViewID("ggdesk.updates"),"about");
  assert.equal(pluginViewID("ggdesk.panels"),"desktop");
  assert.equal(officialTool("ggdesk.constructor"),"");
});

test("插件快捷搜索按启用状态隔离，直接动作 ID 不碰撞", () => {
  const all = pluginActions(state,"!");
  assert.equal(all.length,catalog.length);
  assert.equal(new Set(all.map(x=>x.id)).size,catalog.length);
  assert.deepEqual(pluginActions(state,"！"),all);
  assert.equal(pluginActions(state,"tasks")[0].quick.itemID,"tasks");
  assert.equal(pluginActions(state,"vol -10")[0].quick.value,-10);
  assert.equal(pluginActions(state,"vol 101").length,0);
  assert.equal(pluginActions(state,"静音")[0].quick.value,true);
  const disabled = {plugins:state.plugins.map((p,i)=>i%2 ? {...p,enabled:false}:{...p,issue:"checksum"})};
  for (const term of ["!", "tasks", "静音", "vol 8", "自动更新"]) assert.deepEqual(pluginActions(disabled,term),[]);
  assert.equal(enabled(disabled,"audio"),false);
  assert.equal(filterPlugins(disabled.plugins,"enabled","").length,0);
});

test("插件前缀只打开启用的页面，按名称、别名和双语关键词筛选", () => {
  const ids = (query, current = state) => pluginActions(current,query).map(x=>x.quick.plugin);
  assert.deepEqual(ids("! 书签"),["ggdesk.bookmarks"]);
  assert.deepEqual(ids("！浏览器 书签"),["ggdesk.bookmarks"]);
  assert.deepEqual(ids("!CPU"),["ggdesk.monitor"]);
  assert.deepEqual(ids("!声音"),["ggdesk.audio"]);
  assert.deepEqual(ids("!browser bookmarks"),["ggdesk.bookmarks"]);
  assert.deepEqual(ids("!vol +5"),[]);
  assert.equal(pluginActions(state,"！ 待办")[0].quick.itemID,"tasks");
  const demo = active({id:"demo.local", name:"自选分组",author:"User"});
  assert.deepEqual(ids("!自选",{plugins:[demo]}),["demo.local"]);
  for (const flags of [{enabled:false}, {issue:"invalid"}]) {
    const plugins = [demo, ...state.plugins].map(item => ({...item, ...flags}));
    assert.deepEqual(ids("!自选",{plugins}),[]);
    assert.deepEqual(ids("!音量",{plugins}),[]);
    assert.equal(filterPlugins(plugins,"all","音量").length,1);
  }
});
test("插件导航不会因为切页、返回或取消置顶而丢失入口", () => {
  const entries = [
    active({id:"ggdesk.monitor",name:"监视"}),
    active({id:"ggdesk.notes",name:"便签"}),
    active({id:"demo.local",name:"本地页面"}),
    {...active({id:"ggdesk.audio",name:"音量"}),enabled:false},
    {...active({id:"ggdesk.archive",name:"归档"}),issue:"checksum"},
    active({id:"ggdesk.ai",name:"AI"}),
    active({id:"ggdesk.files",name:"搜索"}),
  ];
  const pins = new Set(["ggdesk.notes"]);
  const options = {...state, plugins:entries,pluginPins:pins,pluginID:"ggdesk.monitor"};
  const links = view => pluginNav({...options,view},String);
  const ids = view => [...links(view).matchAll(/data-plugin-page="([^"]+)"/g)].map(m=>m[1]);
  for (const v of ["plugins","tool","settings","extension"]) assert.deepEqual(ids(v),["ggdesk.notes","ggdesk.monitor","demo.local"]);
  assert.match(links("tool"),/aria-current="page"/);
  assert.doesNotMatch(links("plugins"),/aria-current="page"/);
  assert.match(pluginPin(options,entries[1].info,String),/取消置顶/);
  pins.clear();
  assert.deepEqual(ids("plugins"),["ggdesk.monitor","ggdesk.notes","demo.local"]);
  assert.match(pluginPin(options,entries[1].info,String),/置顶/);
});

test("已安装默认可见；每个可用插件都有明确入口，停用和损坏项不可打开", () => {
  const inactive = {...state.plugins[2],enabled:false};
  const broken = {...state.plugins[3],catalog:true,issue:"checksum"};
  const other = {...state.plugins[4],installed:false,enabled:false,catalog:true};
  const options = {...state,plugins:[state.plugins[0],inactive,broken,other]};
  const html = pluginStorePage(options,String);
  assert.match(html,/data-plugin-scope="installed" aria-pressed="true"/);
  assert.equal([...html.matchAll(/data-plugin-id=/g)].length,3);
  assert.doesNotMatch(html,new RegExp('data-plugin-id="'+other.info.id+'"'));
  assert.equal([...html.matchAll(/class="ext-open"/g)].length,1);
  assert.match(html,/data-plugin-action="enable"/);
  assert.match(html,/data-plugin-action="install"/);
  const all = pluginRows(state,String);
  for (const {info} of state.plugins) assert.ok(all.includes('data-plugin-page="'+info.id+'"'), info.id);
  assert.equal([...all.matchAll(/class="ext-open"/g)].length,catalog.length);
  assert.match(pluginStorePage({...options,pluginFilter:"available",lang:"en-US"},String),/Discover/);
});

test("插件空结果可带着关键词查看跨分组的匹配，不把无结果当成发现项", () => {
  const plugins = [
    active({id:"ggdesk.insights",name:"使用统计与智能排序"}),
    {...active({id:"ggdesk.notes",name:"便签与待办"}),installed:false,enabled:false},
  ];
  const opts = {...state,plugins,pluginQuery:"便签",pluginFilter:"installed"};
  assert.match(pluginRows(opts,String),/data-plugin-scope="available".*发现插件.*1/);
  assert.match(pluginRows({...opts,pluginQuery:"usage",pluginFilter:"available",lang:"en-US"},String),/data-plugin-scope="installed".*Installed.*1/);
  assert.match(pluginRows({...opts,pluginQuery:"统计",pluginGroup:"系统"},String),/data-plugin-scope="all"/);
  assert.match(pluginRows({...opts,pluginQuery:"no_such_plugin"},String),/data-clear-filter/);
  const nav = pluginNav(opts,String);
  assert.match(nav,/aria-label="使用统计与智能排序"/);
  assert.match(nav,/>统计与智能排序<\/span>/);
});

test("自定义颜色仅接受六位色值，预览与 Windows 透明色和明暗前景一致", () => {
  for (const [style, fg] of [["#000000","#fff"],["#ffffff","#000"],["#ff00ff","#000"],["#717171","#fff"],["#0066FF","#fff"],["#ffbc43","#000"]]) {
    const fence = { panels:{ tiles:{ clock:{style} } } };
    assert.equal(tileMaterial(fence,"clock"),style.toLowerCase());
    assert.ok(tileColorVars(style).endsWith("--tile-ink:"+fg+";"));
    assert.match(materialChoice(fence,"clock","Clock",String),/data-finish="custom"/);
  }
  assert.match(tileColorVars("#FF00ff"),/--tile-fill:#ff01ff;/);
  for (const style of ["#FFF","#01234567","transparent","var(--text)","#123456;position:fixed","constructor",null]) {
    assert.equal(tileColorVars(style),"");
    assert.equal(tileMaterial({panels:{tiles:{clock:{style}}}},"clock"),"glass");
  }
});

test("社区搜索保留来源域名，关键词编码且不载入第三方模块", async () => {
  const pkg = json("examples/demo.reference-1.0.0.ggplugin");
  const entry = { ...active(pkg), searches:pkg.searches };
  const providers = pluginSearches([entry,{...entry,issue:"checksum"},{...entry,enabled:false}]);
  assert.equal(providers.length,2);
  assert.equal(providers[0].site,"developer.mozilla.org");
  const query = "空 格 #&{}+@";
  const u = new URL(fillSearchTemplate(providers[0].url,query));
  assert.equal(u.hostname,providers[0].site);
  assert.equal(u.searchParams.get("q"),query);
  const local = {plugins:[entry]};
  assert.equal(pluginActions(local,"!")[0].quick.plugin,pkg.id);
  assert.equal(pluginViewID(pkg.id),"extension");
  await extensionHost(local,{}).mount({},entry);
  const esc = text => String(text).replaceAll("<","&lt;");
  entry.info.name = "<button>外部包";
  assert.doesNotMatch(pluginRows(local,esc),/<button>外部包/);
});
