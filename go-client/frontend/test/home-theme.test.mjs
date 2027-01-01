import assert from "node:assert/strict";
import { test } from "node:test";
import {
  BACKGROUNDS, ORIGINAL, LIMITS, inkForColor, preset, readTheme, resolvedInk, sameTheme, sampleWallpaper,
  glassRecipe, applyGlass, glassOptics,
} from "../src/home-theme-model.js";

test("默认只用原生液态玻璃，旧流光主题保留材质和自定义参数但不再铺图", () => {
  assert.equal(readTheme("").background, "glass");
  assert.equal(readTheme("").material, "liquid");
  assert.equal(readTheme("").tint, 0);
  assert.equal(Object.hasOwn(BACKGROUNDS, "prism"), false);
  const former = readTheme({background:"prism", density:25, radius:14, inset:12});
  assert.equal(former.background, "glass");
  assert.equal(former.density, 25);
  assert.equal(former.radius, 14);
  assert.equal(former.inset, 12);
  const legacy = readTheme({background: "glass", corners:"system", density:43, frost:0});
  assert.equal(legacy.background, "glass");
  assert.equal(legacy.density, 43);
  assert.equal(legacy.frost, 0);
  assert.equal(legacy.corners, "system");
  assert.equal(resolvedInk(legacy, true), "light");
  assert.equal(resolvedInk(legacy, false), "dark");
});
test("玻璃档位只改材质，保留背景、图标、边距和文字偏好，能从配置识别", () => {
  const custom = {...preset("photo"), photo:"a".repeat(32), tint:39, radius:13, inset:17, accent:"#217654", ink:"dark"};
  for (const mode of ["clear", "rich", "flow"]) {
    const next = applyGlass(custom,mode);
    assert.equal(glassRecipe(readTheme(JSON.stringify(next))), mode);
    for (const key of Object.keys(custom)) {
      if (!["material","frost","gleam","density"].includes(key)) assert.equal(next[key],custom[key],key);
    }
    assert.equal(glassRecipe({...next,gleam:next.gleam - 1}), "");
  }
  assert.equal(glassRecipe({...custom,material:"flat"}), "");
  assert.deepEqual(applyGlass(custom,"__proto__"),custom);
  const flow = applyGlass(ORIGINAL,"flow");
  assert.deepEqual([flow.material,flow.frost,flow.density,flow.gleam],["liquid",40,0,100]);
  assert.equal(flow.background,"glass");
  assert.equal(ORIGINAL.density,14);
});

test("原生毛玻璃的雾度、高光和厚度彼此独立，实色和关闭高光不会残留玻璃边", () => {
  const rich = applyGlass(ORIGINAL,"rich");
  const clear = glassOptics(applyGlass(ORIGINAL,"clear"));
  const optics = glassOptics(rich);
  assert.equal(rich.material,"frost");
  assert.ok(optics.haze > clear.haze && optics.spread > clear.spread);
  assert.ok(optics.shine > 0);
  assert.equal(glassOptics({...rich,gleam:0}).shine,0);
  assert.equal(glassOptics({...rich,frost:0}).haze,0);
  assert.equal(glassOptics({...rich,material:"flat"}).shine,0);
  assert.equal(glassOptics({...rich,material:"flat"}).haze,0);
});

test("默认蓝色强调按钮使用白字，明亮的薄荷色按钮使用深色文字", () => {
  assert.equal(inkForColor(ORIGINAL.accent), "light");
  assert.equal(inkForColor("#77ebd8"), "dark");
});

test("异常数据使用默认主题，不接受路径、链接和 CSS 片段", () => {
  for (const value of ["", "{", "null", null, "false", undefined, 17, {}]) {
    assert.deepEqual(readTheme(value), ORIGINAL);
  }
  assert.deepEqual(readTheme({
    background: "__proto__", fit: "constructor", photo: "../home.jpg", shadow: 1,
    color: "#fff; opacity:0", accent: "url(https://example.invalid)", blur: NaN,
    position: "8", ink: [], material: "custom",
  }), ORIGINAL);
});

test("各滑块读回时取整、限制范围，零值不会丢失", () => {
  for (const [key, [min, max]] of Object.entries({...LIMITS, position:[0,8]})) {
    assert.equal(readTheme({[key]: -999})[key], min);
    assert.equal(readTheme({[key]: 0})[key], min);
    assert.equal(readTheme({[key]: 5.9})[key], 6);
    assert.equal(readTheme({[key]: 999})[key], max);
    assert.equal(readTheme({[key]: Infinity})[key], ORIGINAL[key]);
  }
});

test("深色天空与明亮前景混合时选浅色文字，生成可复用的主题色", () => {
  assert.equal(sampleWallpaper([]).accent, ORIGINAL.accent);
  const dark = [8, 65, 95, 255], light = [254, 248, 240, 255];
  const { ink, accent } = sampleWallpaper([...dark, ...light]);
  assert.equal(ink, "light");
  assert.equal(sampleWallpaper([...light, ...dark]).ink, "dark");
  assert.match(accent, /^#[0-9a-f]{6}$/);
  assert.equal(readTheme({photoAccent:accent}).photoAccent, accent);
});

test("预设往返保持照片引用和外框偏好，主题间不共享修改", () => {
  const current = { ...ORIGINAL, photo: "abc0123456789def".repeat(2), photoInk:"dark", corners:"small" };
  for (const id of Object.keys(BACKGROUNDS)) {
    const theme = preset(id, current);
    assert.deepEqual(readTheme(JSON.stringify(theme)), theme);
    assert.equal(theme.photo, current.photo);
    assert.equal(theme.corners, "small");
    assert.equal(theme.background, id);
    theme.blur = 16;
    assert.equal(sameTheme(theme, preset(id, current)), false);
  }
  assert.deepEqual(preset("invalid"), ORIGINAL);
});

test("自动前景色兼顾系统、照片与自选颜色，显式选择优先", () => {
  assert.equal(inkForColor("#ffffff"), "dark");
  assert.equal(inkForColor("#000000"), "light");
  assert.equal(resolvedInk(ORIGINAL, true), "light");
  assert.equal(resolvedInk(ORIGINAL, false), "dark");
  assert.equal(resolvedInk(preset("coast"), false), "light");
  assert.equal(resolvedInk(preset("dawn"), true), "dark");
  assert.equal(resolvedInk({...preset("photo"), photoInk:"dark"}, true), "dark");
  assert.equal(resolvedInk({...preset("solid"), color:"#080808"}, false), "light");
  assert.equal(resolvedInk({...preset("dusk"), ink: "dark"}, true), "dark");
});
