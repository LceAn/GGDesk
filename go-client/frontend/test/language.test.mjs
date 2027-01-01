import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";
import { addEnglish, label, message } from "../src/extensions/locales/messages.js";
import { matchesSetting } from "../src/extensions/locales/search.js";
import { commands } from "../src/extensions/locales/commands.js";

test("界面词条覆盖各设置页、帮助、空状态和损坏提示", () => {
  const expected = {
    "搜索应用和文件夹": "Search apps and folders", "以管理员身份运行": "Run as administrator",
    "启用全局快捷键": "Enable global hotkeys", "原尺寸预览": "Full-size preview", "快捷方式": "Shortcuts",
    "开始扫描": "Start scan", "已存在": "Existing", "扫描规则": "Scan rules", "清理去重": "Duplicates",
    "鼠标边角": "Hot corners", "模型连接": "Model connection", "备份数据库": "Back up database",
    "检查更新": "Check for updates", "时钟": "Clock", "桌面布局": "Desktop layout",
    "快捷键": "Keyboard shortcuts", "添加第一个快捷方式": "Add your first shortcut",
    "快捷方式数据库损坏": "Shortcut database is damaged", "重试": "Retry",
  };
  for (const [key, value] of Object.entries(expected)) assert.equal(message(key), value);
  const source = readFileSync(new URL("../../system_commands.go", import.meta.url), "utf8");
  for (const [, value] of source.matchAll(/\b(?:Name|Group|Hint): "([^"]+)"/g)) {
    if (/\p{Script=Han}/u.test(value)) assert.ok(commands[value], value);
  }
});

test("整句模板保留引号、换行、路径、响应和美元符号，未知内容保持不变", () => {
  const name = "删除” · 设置 $& <tag>\n常规";
  assert.equal(message("删除分类“" + name + "”？"), "Delete category “" + name + "”?");
  assert.equal(message("已启动“" + name + "”"), "Launched “" + name + "”");
  assert.equal(message("连接成功，模型回复：" + name), "Connected. Reply: " + name);
  assert.equal(message("正在扫描自定义目录 · 已发现 3 项 · X:\\设置\\删除"), "Scanning Custom folder · 3 found · X:\\设置\\删除");
  assert.equal(message("扫描完成 · 发现 5 项 · 合并 2 项 · 跳过 1 项 · 原始警告"), "Scan complete · Found 5 · Merged 2 · Skipped 1 · 原始警告");
  assert.equal(message("已生成 1 个文件 · 新增 1 项 · 失败 0 项"), "Created 1 file · Added 1 · Failed 0");
  assert.equal(message("已完成 1/3 批，正在写第 2 批（已输出 42 字）"), "Batches: 1/3 · Writing 2 (42 chars)");
  assert.equal(message("共 1 个快捷方式"), "1 shortcut");
  assert.equal(message("共 2 个快捷方式"), "2 shortcuts");
  for (const text of ["设置与文件", "X:\\删除", "constructor", "__proto__", "英文 / 分类", name]) assert.equal(message(text), text);
});

test("补充词典可按任意顺序解绑，同名覆盖不污染原词条", () => {
  const first = addEnglish({ "常规": "Preferences", "附加词条": "Extra" });
  const last = addEnglish({ "常规": "Options" });
  assert.equal(label("常规"), "Options");
  assert.equal(label("附加词条"), "Extra");
  first();
  assert.equal(label("常规"), "Options");
  assert.equal(label("附加词条"), "附加词条");
  last();
  assert.equal(label("常规"), "General");
});

test("英文搜索支持大小写、多关键词和重绘前的中文标签", () => {
  for (const [id, query] of [
    ["appearance", " WALLPAPER  glass "], ["settings", "hotkey"], ["settings", "dark mode"],
    ["rules", "scan exclude"], ["ai", "API key"], ["corners", "hot corners"],
    ["data", "backup"], ["about", "check updates"], ["ggdesk.language", "English"],
  ]) assert.ok(matchesSetting(id, query), id);
  assert.equal(matchesSetting("data", "backup hotkey"), false);
  assert.equal(matchesSetting("other", "backup"), false);
});
