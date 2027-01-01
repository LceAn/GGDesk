import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";

const hook = registerHooks({
  load(url, context, next) {
    if (url.endsWith("/extensions/assistant.css")) return { format: "module", source: "", shortCircuit: true };
    return next(url, context);
  },
});
const { mount, review } = await import("../src/extensions/assistant.js");
hook.deregister();

function fixture() {
  const controller = new AbortController();
  const requests = [];
  const root = {
    ownerDocument: { createElement: () => ({ setAttribute() {} }) },
    replaceChildren(node) { this.panel = node; node.parentNode = this; },
  };
  const ctx = {
    signal: controller.signal,
    esc: text => String(text).replaceAll("&", "&amp;").replaceAll("<", "&lt;"),
    icons() {},
    toast: assert.fail,
    dialog: async () => true,
    api: async (...args) => { requests.push(args); return []; },
  };
  return { controller, root, ctx, requests };
}

test("扫描取消、未明确确认、离开页面或无有效条目时不调用模型", async () => {
  const { root, ctx, requests, controller } = fixture();
  for (const value of [null, false, "yes", undefined]) {
    ctx.dialog = async () => value;
    await review(root, ctx, [{ name: "样例" }], assert.fail);
  }
  ctx.dialog = assert.fail;
  await review(root, ctx, [null, { name: "C:\\private", exePath: "https://host/app.exe" }], assert.fail);
  assert.match(root.textContent, /没有可检查/);
  controller.abort();
  await review(root, ctx, [{ name: "样例" }], assert.fail);
  await mount(root, ctx);
  assert.deepEqual(requests, []);
});

test("确认和请求期间防重入，跨批只提交脱敏字段，卸载后不提交下一批", async () => {
  const { root, ctx, requests, controller } = fixture();
  const items = [
    { name: "C:\\private\\app", exePath: "https://private/file.exe" },
    { name: "卸载", exePath: '"C:\\private\\Uninstall.exe"', args: "private", category: "private" },
    { name: "帮助", lnkPath: "\\\\private\\folder\\说明.lnk" },
    { name: "版本", exePath: "/private/app.exe --secret=private" },
    { name: "line\nprivate", exePath: "D:/private/test.exe" },
    ...Array.from({ length: 80 }, (_, i) => ({ name: "条目" + i, exePath: "D:\\private\\app.exe" })),
  ];
  const original = structuredClone(items);
  const approval = Promise.withResolvers();
  let dialogs = 0;
  ctx.dialog = async prompt => {
    dialogs++;
    assert.doesNotMatch(prompt.message, /private/);
    return approval.promise;
  };
  ctx.api = async (...args) => {
    requests.push(args);
    if (requests.length === 2) controller.abort();
    return [];
  };
  const pending = review(root, ctx, items, assert.fail);
  await review(root, ctx, items, assert.fail);
  assert.equal(dialogs, 1);
  assert.deepEqual(requests, []);
  approval.resolve(true);
  await pending;
  assert.equal(requests.length, 2);
  assert.equal(requests[0][0], "AIReviewScan");
  assert.equal(requests[0][2], true);
  assert.equal(requests[0][1].length, 40);
  assert.equal(requests[1][1][0].index, 41);
  assert.deepEqual(requests[0][1].slice(0, 4), [
    { index: 1, name: "卸载", program: "Uninstall.exe" },
    { index: 2, name: "帮助", program: "说明.lnk" },
    { index: 3, name: "版本", program: "" },
    { index: 4, name: "", program: "test.exe" },
  ]);
  assert.doesNotMatch(JSON.stringify(requests), /private|exePath|lnkPath|category|args/);
  assert.deepEqual(items, original);
});

test("确认弹窗或预设读取尚未结束时离开，不渲染旧页面、不调用模型", async () => {
  const { root, ctx, requests, controller } = fixture();
  const waiting = Promise.withResolvers();
  ctx.api = ctx.dialog = (...args) => {
    requests.push(args);
    return waiting.promise;
  };
  const mounted = mount(root, ctx);
  const reviewed = review(root, ctx, [{ name: "测试项" }], assert.fail);
  controller.abort();
  waiting.resolve(true);
  await Promise.all([mounted, reviewed]);
  assert.equal(requests.length, 2);
  assert.deepEqual(requests[0], ["GetAIClassifyOptions"]);
  assert.equal(root.panel.innerHTML, undefined);
});
