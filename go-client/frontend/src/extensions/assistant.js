import "./assistant.css";

function iconButton(action, icon, label) {
  return `<button type="button" class="ghost compact assistant-icon" data-ai="${action}" title="${label}" aria-label="${label}"><i data-lucide="${icon}"></i></button>`;
}

export async function mount(root, ctx) {
  const { signal, esc } = ctx;
  if (signal.aborted) return;
  const panel = root.ownerDocument.createElement("section");
  panel.className = "panel assistant-options";
  panel.setAttribute("aria-label", "分类提示词");
  panel.textContent = "正在读取分类预设…";
  root.replaceChildren(panel);
  const active = () => !signal.aborted && panel.parentNode === root;
  const get = name => panel.querySelector(`[data-ai="${name}"]`);
  let options;
  try {
    options = await ctx.api("GetAIClassifyOptions");
  } catch {
    if (!active()) return;
    panel.innerHTML = `<div class="assistant-row"><span role="alert">未能读取分类预设</span>${iconButton("retry", "refresh-cw", "重新读取")}</div>`;
    get("retry").addEventListener("click", () => mount(root, ctx), { signal });
    ctx.icons();
    return;
  }
  if (!active()) return;
  panel.innerHTML = `
    <div class="assistant-row">
      <span class="panel-icon"><i data-lucide="sliders-horizontal"></i></span>
      <h2>分类提示词</h2>
      <div class="assistant-presets">
        <select data-ai="preset" aria-label="分类预设">
          ${options.presets.map(p => `<option value="${esc(p.id)}">${esc(p.name)}</option>`).join("")}
        </select>
        ${iconButton("reset", "rotate-ccw", "还原当前预设")}
      </div>
    </div>
    <textarea rows="3" data-ai="prompt" aria-label="分类提示词" spellcheck="false" autocomplete="off"></textarea>
    <div class="assistant-row">
      <span class="ai-status" data-ai="status" role="status"></span>
      <span class="assistant-count" data-ai="count"></span>
      <button type="button" class="primary compact" data-ai="save" title="保存所有预设" aria-label="保存所有预设">
        <i data-lucide="check"></i>保存预设
      </button>
    </div>
    <div class="assistant-row assistant-cache">
      <i data-lucide="database"></i><strong>本地分类缓存</strong>
      <span data-ai="entries" role="status"></span>
      ${iconButton("clear", "trash-2", "清空分类缓存")}
    </div>`;

  const preset = get("preset");
  const prompt = get("prompt");
  const drafts = new Map();
  const current = () => options.presets.find(p => p.id === preset.value);
  const invalid = text => !text.trim() || [...text].length > options.promptLimit;
  let busy = false;

  function sync() {
    const problem = options.presets.find(p => invalid(drafts.get(p.id)));
    const dirty = preset.value !== options.preset || options.presets.some(p => p.prompt !== drafts.get(p.id));
    const status = get("status");
    status.textContent = problem ? `“${problem.name}”提示词为空或超长` : dirty ? "有未保存的更改" : "当前：" + current().name;
    status.classList.toggle("is-error", !!problem);
    get("count").textContent = `${[...prompt.value].length} / ${options.promptLimit}`;
    get("entries").textContent = `${options.cacheEntries} 条`;
    prompt.setAttribute("aria-invalid", String(invalid(prompt.value)));
    preset.disabled = prompt.disabled = busy;
    get("save").disabled = busy || !!problem || !dirty;
    get("reset").disabled = busy || prompt.value === current().defaultPrompt;
    get("clear").disabled = busy || !options.cacheEntries;
  }

  function loadDrafts() {
    for (const p of options.presets) drafts.set(p.id, p.prompt);
    preset.value = options.preset;
    prompt.value = drafts.get(preset.value);
    sync();
  }
  loadDrafts();
  preset.addEventListener("change", () => {
    prompt.value = drafts.get(preset.value);
    sync();
  }, { signal });
  prompt.addEventListener("input", () => {
    drafts.set(preset.value, prompt.value);
    sync();
  }, { signal });
  get("reset").addEventListener("click", () => {
    prompt.value = current().defaultPrompt;
    drafts.set(preset.value, prompt.value);
    sync();
  }, { signal });

  async function commit(clear) {
    if (busy || !active()) return;
    busy = true;
    sync();
    try {
      if (clear) {
        const confirmed = await ctx.dialog({
          title: "清空分类缓存？", icon: "trash-2", confirmLabel: "清空",
          message: "现有分类和提示词会保留。下次分类将重新请求模型，可能产生费用。",
        });
        if (!active() || confirmed !== true) return;
        await ctx.api("ClearAIClassifyCache");
        if (!active()) return;
        options.cacheEntries = 0;
        ctx.toast("已清空分类缓存");
      } else {
        const saved = await ctx.api("SaveAIClassifyOptions", preset.value, Object.fromEntries(drafts));
        if (!active()) return;
        options = saved;
        loadDrafts();
        ctx.toast("已保存分类预设");
      }
    } catch {
      if (active()) ctx.toast(clear ? "未能清空缓存，请在分类结束后重试" : "未能保存预设，草稿已保留", "error");
    } finally {
      busy = false;
      if (active()) sync();
    }
  }
  get("save").addEventListener("click", () => commit(false), { signal });
  get("clear").addEventListener("click", () => commit(true), { signal });
  ctx.icons();
}

const batchSize = 40; // 与 Go aiBatchSize 一致，每批开始前检查页面是否仍在。
const filename = /^[\p{L}\p{M}\p{N} ._()+-]+\.(exe|lnk|msc|bat|cmd|ps1|msi|chm|url|pdf|html?)$/iu;

function reviewInput(items) {
  const rows = [];
  items.forEach((item, index) => {
    const label = String(item?.name || "").trim();
    const name = /[\\/:|?*<>"%#\p{Cc}]/u.test(label) ? "" : [...label].slice(0, 120).join("");
    const target = String(item?.exePath || item?.lnkPath || "").trim().replace(/^"([^"]+)"$/, "$1");
    const base = target.split(/[\\/]/).at(-1);
    const program = !target.includes("://") && filename.test(base) && [...base].length <= 80 ? base : "";
    if (name || program) rows.push({ index, name, program });
  });
  return rows;
}

const reviewing = new WeakMap();

const closeReview = () => iconButton("close-review", "x", "关闭 AI 建议");

function reviewStatus(panel, ctx, text) {
  panel.innerHTML = `<div class="assistant-row"><span role="status">${ctx.esc(text)}</span>${closeReview()}</div>`;
  ctx.icons();
}

// 由扫描页按钮调用。确认前既不读取连接设置，也不把原始扫描对象交给 Wails。
export async function review(root, ctx, items, onExclude) {
  const { signal } = ctx;
  if (signal.aborted || reviewing.get(root)?.aborted === false) return;
  const rows = reviewInput(items);
  if (!rows.length) {
    root.textContent = "没有可检查的条目";
    return;
  }
  reviewing.set(root, signal);
  try {
    const confirmed = await ctx.dialog({
      title: "用 AI 检查可疑项？", icon: "brain-circuit", confirmLabel: "发送并检查",
      message: `将向当前已保存的模型发送 ${rows.length} 项的编号、名称和程序文件名，不含路径。可能产生费用。仅预览建议，不会改动文件或快捷方式。`,
    });
    if (signal.aborted || confirmed !== true) return;
    const panel = root.ownerDocument.createElement("section");
    panel.className = "assistant-review";
    panel.setAttribute("aria-label", "AI 清洗建议");
    panel.setAttribute("aria-busy", "true");
    root.replaceChildren(panel);
    const active = () => !signal.aborted && panel.parentNode === root;
    const suggestions = [];
    let done = 0;
    try {
      for (let start = 0; start < rows.length; start += batchSize) {
        const batch = rows.slice(start, start + batchSize);
        reviewStatus(panel, ctx, `AI 检查中 · ${done} / ${rows.length}`);
        const result = await ctx.api("AIReviewScan", batch, true);
        if (!active()) return;
        const reasons = new Map();
        for (const row of result) {
          if (typeof row?.reason === "string" && row.reason.trim() && !reasons.has(row.index)) {
            reasons.set(row.index, row.reason.trim());
          }
        }
        for (const item of batch) {
          if (reasons.has(item.index)) suggestions.push({ ...item, reason: reasons.get(item.index) });
        }
        done += batch.length;
      }
    } catch {
      if (!active()) return;
      ctx.toast("检查未完成，请确认 AI 插件已启用且模型连接可用", "error");
    }
    if (!active()) return;
    panel.removeAttribute("aria-busy");
    const status = done < rows.length
      ? `检查中断 · 已检查 ${done} / ${rows.length} 项`
      : `已检查 ${done} 项` + (suggestions.length ? "" : " · 无可疑项");
    showPreview(panel, ctx, suggestions, status, onExclude, active);
  } finally {
    if (reviewing.get(root) === signal) reviewing.delete(root);
  }
}

function showPreview(panel, ctx, suggestions, status, onExclude, active) {
  const { signal, esc } = ctx;
  panel.innerHTML = `
    <div class="assistant-row">
      <i data-lucide="list-checks"></i><strong>AI 清洗建议</strong>
      <span role="status">${esc(status)}</span>${closeReview()}
    </div>
    ${suggestions.length ? `<div class="assistant-list">
      ${suggestions.map(item => `<label class="assistant-suggestion">
        <input type="checkbox" value="${item.index}">
        <span><strong>${esc(item.name || item.program)}</strong>
          <small>${ctx.lang === "en-US" ? "Item " + (item.index + 1) : `第 ${item.index + 1} 项`}${item.name && item.program ? " · " + esc(item.program) : ""}</small>
          <span>${esc(item.reason)}</span>
        </span>
      </label>`).join("")}
    </div>
    <div class="assistant-row">
      <span data-ai="selected" role="status"></span>
      <button type="button" class="primary compact" data-ai="exclude" title="取消扫描列表中对应项的勾选" aria-label="取消扫描列表中对应项的勾选" disabled>
        <i data-lucide="check"></i>取消扫描勾选
      </button>
    </div>` : ""}`;
  ctx.icons();
  if (!suggestions.length) return;
  const boxes = [...panel.querySelectorAll('input[type="checkbox"]')];
  const apply = panel.querySelector('[data-ai="exclude"]');
  const counter = panel.querySelector('[data-ai="selected"]');
  const applied = new Set();
  const selected = () => suggestions.filter((row, i) => boxes[i].checked && !applied.has(row.index)).map(row => row.index);
  let busy = false;
  function sync() {
    const count = selected().length;
    counter.textContent = `已选 ${count} / ${boxes.length - applied.size} 项`;
    apply.disabled = busy || !count;
    boxes.forEach((box, i) => { box.disabled = busy || applied.has(suggestions[i].index); });
  }
  sync();
  panel.addEventListener("change", sync, { signal });
  apply.addEventListener("click", async () => {
    const indices = selected();
    if (!active() || !panel.contains(apply) || busy || !indices.length) return;
    busy = true;
    sync();
    try {
      const confirmed = await ctx.dialog({
        title: `取消勾选 ${indices.length} 个扫描项？`, icon: "list-checks", confirmLabel: "取消勾选",
        message: "只影响本次扫描的选择，不会删除文件或快捷方式。",
      });
      if (!active() || confirmed !== true) return;
      const accepted = await onExclude(indices);
      if (!active()) return;
      if (accepted === false) {
        reviewStatus(panel, ctx, "扫描结果已变化，请重新检查");
        return;
      }
      for (const index of indices) applied.add(index);
      if (applied.size === boxes.length) {
        reviewStatus(panel, ctx, `已取消勾选 ${applied.size} 项`);
        return;
      }
      // 留下其余建议供分次处理，无需再次发送扫描数据。
      boxes.forEach((box, i) => {
        if (!box.checked || !applied.has(suggestions[i].index)) return;
        box.checked = false;
        box.closest("label").querySelector("small").append(ctx.lang === "en-US" ? " · Deselected" : " · 已取消勾选");
      });
    } catch {
      if (active()) ctx.toast("未能更新扫描勾选，请重试", "error");
    } finally {
      busy = false;
      if (active() && panel.contains(apply)) sync();
    }
  }, { signal });
}
