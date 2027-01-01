// 搜索框计算器和网址识别的测试：node --test frontend/test/calc.test.mjs
import assert from "node:assert/strict";
import { test } from "node:test";

import {
  convertUnits,
  evaluateExpression,
  fillSearchTemplate,
  looksLikeExpression,
  looksLikeWebURL,
  searchEngineName,
  searchQuery,
  searchURL,
  webAddress,
  withThousands,
} from "../src/calc.js";

test("四则运算按先乘除后加减算", () => {
  assert.equal(evaluateExpression("1+2"), "3");
  assert.equal(evaluateExpression("1+2*3"), "7");
  assert.equal(evaluateExpression("(1+2)*3"), "9");
  assert.equal(evaluateExpression("10/4"), "2.5");
  assert.equal(evaluateExpression("2^10"), "1024");
  assert.equal(evaluateExpression("-5+3"), "-2");
});

test("浮点误差抹平", () => {
  assert.equal(evaluateExpression("0.1+0.2"), "0.3");
  assert.equal(evaluateExpression("1/3"), "0.333333333333");
});

test("百分号：紧跟加减号时相对左边的数，别的时候是小数", () => {
  assert.equal(evaluateExpression("100+10%"), "110");
  assert.equal(evaluateExpression("100-10%"), "90");
  assert.equal(evaluateExpression("100*10%"), "10");
  assert.equal(evaluateExpression("50%"), "0.5");
});

test("中文排版的运算符和乘号 x 也认", () => {
  assert.equal(evaluateExpression("3×4"), "12");
  assert.equal(evaluateExpression("10÷4"), "2.5");
  assert.equal(evaluateExpression("3−1"), "2");
  assert.equal(evaluateExpression("2x3"), "6");
});

test("函数和常量", () => {
  assert.equal(evaluateExpression("sqrt(16)"), "4");
  assert.equal(evaluateExpression("2*pi"), "6.28318530718");
  assert.equal(evaluateExpression("round(2.7)"), "3");
});

test("不是算式的输入不给结果", () => {
  // 纯数字、单词、版本号、日期、电话：根本不算算式。
  for (const text of ["", "12", "abc", "1.2.3", "2024.06", "2023-01-15", "138-0000-0000", "c++", "wechat", "1.2", "3..4"]) {
    assert.equal(evaluateExpression(text), null, text);
    assert.equal(looksLikeExpression(text), false, text);
  }
  // 长得像算式但写得不完整 / 不认识的函数：算不出结果。
  for (const text of ["2+", "(1+2", "foo(1)", "2 3"]) {
    assert.equal(evaluateExpression(text), null, text);
  }
});

test("除以零、算不出结果的都返回 null", () => {
  assert.equal(evaluateExpression("5/0"), null);
  assert.equal(evaluateExpression("sqrt(-1)"), null);
});

test("千分位只加在整数部分", () => {
  assert.equal(withThousands("1234567"), "1,234,567");
  assert.equal(withThousands("1234567.891"), "1,234,567.891");
  assert.equal(withThousands("-1000"), "-1,000");
  assert.equal(withThousands("999"), "999");
  assert.equal(withThousands("abc"), "abc");
});

test("网址识别", () => {
  for (const text of ["https://example.com", "example.com", "example.com/path?a=1", "http://localhost:8080/x", "192.168.1.1:8080", "localhost"]) {
    assert.equal(looksLikeWebURL(text), true, text);
  }
  for (const text of ["", "a.b", "1.2", "we chat", "c++", "notepad", "example", "https://", "微信.com x"]) {
    assert.equal(looksLikeWebURL(text), false, text);
  }
  assert.equal(webAddress("example.com/x"), "https://example.com/x");
  assert.equal(webAddress("http://example.com"), "http://example.com");
});

test("搜索引擎网址", () => {
  assert.equal(searchURL("baidu", "微信 开发"), "https://www.baidu.com/s?wd=%E5%BE%AE%E4%BF%A1%20%E5%BC%80%E5%8F%91");
  assert.equal(searchURL("nope", "x"), "https://www.bing.com/search?q=x");
  assert.equal(searchEngineName("google"), "Google");
  assert.equal(searchEngineName("nope"), "必应");
});

test("单位换算：同类单位之间，中英文写法都认", () => {
  assert.equal(convertUnits("10km to mi")?.label, "10 km = 6.2137119 mi");
  assert.equal(convertUnits("10km to mi")?.copy, "6.2137119 mi");
  assert.equal(convertUnits("100f to c")?.value, "37.777778");
  assert.equal(convertUnits("-40C to F")?.value, "-40");
  assert.equal(convertUnits("32 F to C")?.copy, "0 °C");
  assert.equal(convertUnits("0.00000000001 m to km")?.value, "1e-14");
  assert.equal(convertUnits("32.000018 F to C")?.value, "0.00001");
  assert.equal(convertUnits("0k to c")?.value, "-273.15");
  assert.equal(convertUnits("1gb to mb")?.value, "1024");
  assert.equal(convertUnits("1.5 GB in MB")?.value, "1536");
  assert.equal(convertUnits("1公斤 转 磅")?.value, "2.2046226");
  assert.equal(convertUnits("10公里转英里")?.value, "6.2137119");
  assert.equal(convertUnits("1斤 to kg")?.value, "0.5");
  assert.equal(convertUnits("1kg to g")?.label, "1 kg = 1,000 g");
  assert.equal(convertUnits("2h to min")?.value, "120");
  assert.equal(convertUnits("100km/h to mph")?.value, "62.137119");
  assert.equal(convertUnits("1acre to m2")?.value, "4046.8564");
  assert.equal(convertUnits("1gal to l")?.value, "3.7854118");
  assert.equal(convertUnits("100cal to kj")?.value, "0.4184");
  assert.equal(convertUnits("100kcal to cal")?.value, "100000");
  assert.equal(convertUnits("1亩 to 平方米")?.value, "666.66667");
});

test("不是换算的不给结果", () => {
  // 同一个单位、不同类的单位、不认识的单位、只是长得像的句子。
  for (const text of ["", "10km", "10km to km", "10km in kilometers", "10kg to m", "10km to foo", "10 to 20", "2024 in review", "1 in 100", "2 ft in 3 m", "3g in 4g", "10kmto mi"]) {
    assert.equal(convertUnits(text), null, text);
  }
  // 换算不是算式：两种直达各走各的。
  assert.equal(evaluateExpression("10km to mi"), null);
});

test("搜索网址里的占位符换成搜索内容", () => {
  assert.equal(fillSearchTemplate("https://www.bing.com/search?q={q}", "微信 开发"), "https://www.bing.com/search?q=%E5%BE%AE%E4%BF%A1%20%E5%BC%80%E5%8F%91");
  assert.equal(fillSearchTemplate("https://example.com/s?wd=%s", "a&b"), "https://example.com/s?wd=a%26b");
  assert.equal(fillSearchTemplate("https://example.com/?q={query}", "x"), "https://example.com/?q=x");
  assert.equal(fillSearchTemplate("https://example.com/?q={searchTerms}", "x"), "https://example.com/?q=x");
  assert.equal(fillSearchTemplate("https://example.com/", "x"), "https://example.com/");
});

test("关键字搜索的拆法：第一段是关键字，其余是要搜的内容", () => {
  assert.deepEqual(searchQuery("gh wails"), { keyword: "gh", rest: "wails" });
  assert.deepEqual(searchQuery("Bing 微信 开发"), { keyword: "bing", rest: "微信 开发" });
  assert.equal(searchQuery("gh"), null);
  assert.equal(searchQuery(""), null);
  assert.equal(searchQuery("   "), null);
});
