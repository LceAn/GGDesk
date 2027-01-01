import "./edge.css";

export async function mount(root, ctx) {
  const { signal, esc } = ctx;
  if (signal.aborted) return;
  const t = (zh, en) => ctx.lang === "en-US" ? en : zh;
  const [initial, names] = await Promise.all([
    ctx.api("GetEdgeBarSettings"),
    ctx.api("GetCategories", false).catch(() => null),
  ]);
  if (signal.aborted) return;

  const sides = [
    ["left", "panel-left", t("左侧", "Left")],
    ["right", "panel-left", t("右侧", "Right")],
  ];
  const sources = [
    ["frequent", "chart-no-axes-column", t("常用", "Frequent")],
    ["recent", "history", t("最近", "Recent")],
    ["pinned", "pin", t("置顶", "Pinned")],
    ["category", "folder", t("指定分类", "Category")],
  ];
  const label = t("边缘唤出", "Edge activation");
  const categories = [...new Set([...(names || []), initial.category])];
  const segment = (key, title, options) => `
    <div class="edge-row">
      <span>${title}</span>
      <div role="group" aria-label="${title}" class="edge-options edge-${key}">
        ${options.map(([value, icon, text]) => `
          <button type="button" data-edge-key="${key}" value="${value}" title="${text}" aria-label="${text}">
            <i data-lucide="${icon}" aria-hidden="true"></i>${text}
          </button>`).join("")}
      </div>
    </div>`;

  root.innerHTML = `<section class="ext-edge" translate="no">
    <div class="edge-row">
      <label for="edge-enabled">${label}</label>
      <label class="ext-switch">
        <input id="edge-enabled" type="checkbox" role="switch" aria-label="${label}"><span></span>
      </label>
    </div>
    ${segment("side", t("屏幕边缘", "Screen edge"), sides)}
    <div class="edge-row">
      <label for="edge-delay">${t("停留时间", "Hover delay")}</label>
      <div class="edge-delay">
        <input id="edge-delay" type="range" min="100" max="2000" step="50">
        <output for="edge-delay"></output>
      </div>
    </div>
    ${segment("source", t("快捷方式", "Shortcuts"), sources)}
    <div class="edge-row edge-category">
      <label for="edge-category">${t("分类", "Category")}</label>
      <select id="edge-category">${categories.map(name =>
        `<option value="${esc(name)}">${esc(name)}</option>`).join("")}
      </select>
    </div>
    <p role="status" hidden></p>
  </section>`;

  const enabled = root.querySelector("#edge-enabled");
  const delay = root.querySelector("#edge-delay");
  const output = root.querySelector("output");
  const category = root.querySelector("#edge-category");
  const row = root.querySelector(".edge-category");
  const buttons = root.querySelectorAll("[data-edge-key]");
  const status = root.querySelector("[role=status]");
  let saved = initial;
  let draft = initial;
  let saving = false;

  function showDelay(value) {
    const text = `${value} ${t("毫秒", "ms")}`;
    output.textContent = text;
    delay.setAttribute("aria-valuetext", text);
    delay.style.setProperty("--progress", `${100 * (value - 100) / 1900}%`);
  }

  function render(error = "") {
    enabled.checked = draft.enabled;
    delay.value = String(draft.delayMs);
    showDelay(draft.delayMs);
    for (const button of buttons) {
      button.setAttribute("aria-pressed", String(draft[button.dataset.edgeKey] === button.value));
    }
    row.hidden = draft.source !== "category";
    category.value = draft.category;
    category.title = draft.category;
    category.disabled = !names?.length;
    if (!error && !row.hidden && !names?.includes(draft.category)) {
      error = names ? t("该分类已移除，请重新选择", "Category removed. Choose another.")
        : t("分类暂不可用", "Categories unavailable");
    }
    status.textContent = error;
    status.hidden = !error;
  }

  // 合并一次写入期间的改动。迟到的回包不能覆盖较新的选择或卸载后的页面。
  async function change(key, value) {
    if (signal.aborted || draft[key] === value) return;
    draft = { ...draft, [key]: value };
    render();
    if (saving) return;
    saving = true;
    try {
      while (!signal.aborted && draft !== saved) {
        const sent = draft;
        saved = await ctx.api("SaveEdgeBarSettings", sent);
        if (draft === sent) draft = saved;
      }
    } catch (error) {
      if (!signal.aborted) {
        draft = saved;
        render(ctx.error?.(error) || error?.message || String(error));
      }
    } finally {
      saving = false;
    }
  }

  enabled.addEventListener("change", () => change("enabled", enabled.checked), { signal });
  delay.addEventListener("input", () => showDelay(Number(delay.value)), { signal });
  delay.addEventListener("change", () => change("delayMs", Number(delay.value)), { signal });
  category.addEventListener("change", () => change("category", category.value), { signal });
  for (const button of buttons) {
    button.addEventListener("click", () => change(button.dataset.edgeKey, button.value), { signal });
  }
  render();
  ctx.icons();
}
