import "./portable.css";

const listNames = {
  blocklist: ["文件黑名单", "Blocked files", "shield-check"],
  ignored_dirs: ["忽略目录", "Ignored folders", "folder-open"],
  prog_runtimes: ["运行时程序", "Runtimes", "monitor"],
  bad_path_keywords: ["低质量路径关键词", "Path keywords", "alert-triangle"],
};
const ruleNames = {
  enable_blacklist: ["启用黑名单", "Block files"],
  enable_ignored_dirs: ["忽略指定目录", "Ignore folders"],
  enable_prog_filter: ["过滤编程运行时", "Filter runtimes"],
  enable_bad_path: ["排除低质量路径", "Filter paths"],
  enable_size_filter: ["文件大小过滤", "Filter by file size"],
  min_kb: ["最小文件大小", "Minimum file size"],
  max_mb: ["最大文件大小", "Maximum file size"],
  enable_deduplication: ["扫描时去重", "Remove duplicates"],
  dedup_threshold: ["去重阈值", "Duplicate threshold"],
  default_check_new: ["默认勾选新增程序", "Select new apps"],
  default_check_existing: ["默认勾选已有程序", "Select existing apps"],
  enable_smart_root: ["识别主程序", "Detect main program"],
  exclude_uninstallers: ["过滤卸载入口", "Exclude uninstallers"],
  target_extensions: ["扫描扩展名", "File extensions"],
};

// The backend already sorted and deduplicated both snapshots. Include casing
// changes too: those are visible on disk even for a case-insensitive scan.
export function portableDiff(before, after) {
  const rules = Object.keys(after.rules).filter(key => before.rules[key] !== after.rules[key]);
  const lists = [];
  for (const key of Object.keys(listNames)) {
    const prev = new Set(before.lists[key]);
    const next = new Set(after.lists[key]);
    const added = after.lists[key].filter(value => !prev.has(value));
    const removed = before.lists[key].filter(value => !next.has(value));
    if (added.length || removed.length) lists.push({ key, added, removed });
  }
  return { rules, lists, changed: Boolean(rules.length || lists.length) };
}

export function portableBytes(bytes, lang) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let i = 0;
  while (bytes >= 1024 && i < units.length - 1) {
    bytes /= 1024;
    i++;
  }
  return bytes.toLocaleString(lang, { maximumFractionDigits: 2 }) + " " + units[i];
}

export async function mount(root, ctx) {
  const { esc, signal, lang } = ctx;
  if (signal.aborted) return;
  const t = (zh, en) => lang === "en-US" ? en : zh;
  const num = value => value.toLocaleString(lang);
  const icon = name => `<i data-lucide="${name}" aria-hidden="true"></i>`;
  const button = (action, symbol, label, style = "plugin-icon") =>
    `<button type="button" data-portable="${action}" class="${style}" title="${label}" aria-label="${label}">${icon(symbol)}${style === "plugin-icon" ? "" : `<span>${label}</span>`}</button>`;
  const errorText = err => err?.message || String(err);
  const view = root.ownerDocument.createElement("div");
  view.className = "gg-portable";
  view.setAttribute("translate", "no");
  view.innerHTML = `
    <section>
      <div class="pt-heading">
        <div><h2>${icon("sliders-horizontal")}${t("扫描规则", "Scan rules")}</h2>
          <p class="pt-summary"></p></div>
        <div class="pt-actions">
          ${button("export", "file-output", t("导出 JSON", "Export JSON"), "ghost compact")}
          ${button("preview", "folder-input", t("导入预览", "Preview import"), "primary compact")}
        </div>
      </div>
      <dl class="pt-counts"></dl>
      <p class="pt-draft" hidden>${icon("pencil")}${t("有未保存的规则草稿，导出仅包含已保存的内容。", "Unsaved drafts are excluded from exports.")}</p>
      <div class="pt-preview" hidden></div>
    </section>
    <section>
      <div class="pt-heading">
        <div><h2>${icon("database")}${t("图标缓存", "Icon cache")}</h2>
          <p class="pt-stats" role="status"></p></div>
        <div class="pt-actions">
          ${button("refresh", "refresh-cw", t("刷新缓存统计", "Refresh cache statistics"))}
          ${button("clear", "trash-2", t("清理缓存", "Clear cache"), "ghost compact")}
        </div>
      </div>
    </section>
    <p class="pt-progress" role="status" hidden></p>
    <p class="pt-error" role="alert" hidden></p>`;
  root.replaceChildren(view);
  const $ = selector => view.querySelector(selector);
  const panel = $(".pt-preview");
  const status = $(".pt-error");
  let stats, preview, diff, busy = false;
  signal.addEventListener("abort", () => {
    preview = diff = null;
    view.remove();
  }, { once: true });

  async function loadSummary() {
    try {
      const { version, rules, lists } = await ctx.api("GetPortableRulesSummary");
      if (signal.aborted) return;
      $(".pt-summary").textContent = t(`已保存 ${num(rules)} 项规则`, `${num(rules)} saved rules`) + ` · JSON v${version}`;
      $(".pt-counts").innerHTML = Object.entries(listNames).map(([key, names]) =>
        `<div><dt>${icon(names[2])}${t(...names)}</dt><dd>${num(lists[key])}</dd></div>`).join("");
      $(".pt-draft").hidden = !ctx.hasRulesDraft();
      ctx.icons();
    } catch (err) {
      if (!signal.aborted) {
        $(".pt-summary").textContent = errorText(err);
        $(".pt-counts").replaceChildren();
      }
    }
  }

  async function loadStats() {
    try {
      const result = await ctx.api("GetPortableIconCacheStats");
      if (signal.aborted) return;
      stats = result;
      $(".pt-stats").textContent = t(`${num(stats.entries)} 条`, `${num(stats.entries)} entries`) + " · " + portableBytes(stats.bytes, lang);
    } catch (err) {
      if (signal.aborted) return;
      stats = null;
      $(".pt-stats").textContent = errorText(err);
    }
  }

  function formatRule(key, value) {
    if (key === "target_extensions") return esc(value);
    if (value === "true") return t("开启", "On");
    if (value === "false") return t("关闭", "Off");
    if (key === "min_kb") return value + " KB";
    if (key === "max_mb") return value === "0" ? t("不限", "Unlimited") : value + " MB";
    return esc(value);
  }

  const pageSize = 30;
  function paintItems(details, index) {
    const { added, removed } = diff.lists[Number(details.dataset.listIndex)];
    const total = added.length + removed.length;
    const pages = Math.ceil(total / pageSize);
    const page = Math.max(0, Math.min(index, pages - 1));
    const rows = [];
    for (let i = page * pageSize; i < Math.min(total, (page + 1) * pageSize); i++) {
      const add = i < added.length;
      const value = add ? added[i] : removed[i - added.length];
      rows.push(`<li class="${add ? "pt-add" : "pt-remove"}"><b>${add ? "+" : "-"}</b><bdi>${esc(value)}</bdi></li>`);
    }
    details.dataset.page = String(page);
    const list = details.querySelector("ul");
    list.innerHTML = rows.join("");
    list.scrollTop = 0;
    if (pages > 1) {
      details.querySelector("output").textContent = `${page + 1} / ${pages}`;
      details.querySelector('[data-portable="prev"]').disabled = page === 0;
      details.querySelector('[data-portable="next"]').disabled = page === pages - 1;
    }
  }

  function changeSummary() {
    const n = diff.rules.length, m = diff.lists.length;
    return t(`${n} 项规则、${m} 份名单有变化`, `${n} rules and ${m} lists changed`);
  }

  function closePreview() {
    preview = diff = null;
    panel.hidden = true;
    panel.replaceChildren();
  }

  function paintPreview(result) {
    const { before, after } = result;
    preview = result;
    diff = portableDiff(before, after);
    const message = diff.changed ? changeSummary() : t("与已保存的规则和名单一致", "No changes to saved rules or lists");
    panel.innerHTML = `
      <div class="pt-heading">
        <div><h3><bdi>${esc(result.file)}</bdi></h3><p role="status">${message}</p></div>
        ${button("cancel", "x", t("关闭预览", "Close preview"))}
      </div>
      ${diff.rules.map(key => `<div class="pt-change">
        <span>${ruleNames[key] ? t(...ruleNames[key]) : esc(key)}</span>
        <del>${formatRule(key, before.rules[key])}</del>${icon("chevron-right")}
        <ins>${formatRule(key, after.rules[key])}</ins>
      </div>`).join("")}
      ${diff.lists.map(({ key, added, removed }, index) => `
        <details data-list-index="${index}">
          <summary>${icon("chevron-right")}<span>${t(...listNames[key])}</span>
            <strong class="pt-add">+${num(added.length)}</strong>
            <strong class="pt-remove">-${num(removed.length)}</strong>
          </summary>
          <ul></ul>
          ${added.length + removed.length > pageSize ? `<div class="pt-pages">
            ${button("prev", "chevron-left", t("上一页", "Previous page"))}<output></output>
            ${button("next", "chevron-right", t("下一页", "Next page"))}
          </div>` : ""}
        </details>`).join("")}
      ${diff.changed ? `<div class="pt-actions">
        ${button("apply", "check", t("应用变更", "Apply changes"), "primary compact")}
      </div>` : ""}`;
    panel.querySelectorAll("details").forEach(details => paintItems(details, 0));
    panel.hidden = false;
    ctx.icons();
  }

  function progress(message) {
    $(".pt-progress").textContent = message;
    $(".pt-progress").hidden = !message;
  }

  async function apply() {
    if (!diff?.changed || !preview?.token) return;
    const draft = ctx.hasRulesDraft();
    const confirmed = await ctx.dialog({
      title: t("应用扫描规则？", "Apply scan rules?"),
      message: changeSummary() + t("。仅覆盖对应的扫描规则和名单。", ". Only the affected rules and lists will be replaced.") +
        (draft ? t("未保存的规则草稿将被丢弃。", " Your unsaved draft will be discarded.") : ""),
      confirmLabel: draft ? t("放弃草稿并应用", "Discard and apply") : t("确认应用", "Apply"),
      danger: true, icon: "folder-input",
    });
    if (!confirmed || signal.aborted) return;
    if (!draft && ctx.hasRulesDraft()) throw new Error(t("检测到新草稿，请重新确认", "A new draft needs confirmation"));
    progress(t("正在应用扫描规则…", "Applying scan rules…"));
    try {
      await ctx.api("ApplyPortableRules", preview.after, preview.token, true);
    } finally {
      if (!signal.aborted) closePreview();
    }
    // reloadSettings also resets the draft. A draft on a different page
    // may have been started after this confirmation, while the files changed.
    if (signal.aborted && ctx.hasRulesDraft()) return;
    try {
      await ctx.reloadSettings();
    } catch (err) {
      if (!signal.aborted) await loadSummary();
      throw new Error(t("规则已写入，但重新加载失败：", "Rules saved, but reload failed: ") + errorText(err));
    }
    if (signal.aborted) return;
    await loadSummary();
    if (!signal.aborted) ctx.toast(t("已导入扫描规则和名单", "Scan rules and lists imported"), "success");
  }

  async function clearCache() {
    if (!stats) return;
    const confirmed = await ctx.dialog({
      title: t("清理图标缓存？", "Clear the icon cache?"),
      message: $(".pt-stats").textContent + t("。缓存将按需重建，快捷方式和自定义图标会保留。", ". Icons will be cached again as needed. Shortcuts and custom icons are kept."),
      confirmLabel: t("确认清理", "Clear cache"), danger: true, icon: "trash-2",
    });
    if (!confirmed || signal.aborted) return;
    progress(t("正在清理图标缓存…", "Clearing icon cache…"));
    await ctx.api("ClearPortableIconCache", true);
    try {
      await ctx.clearIconCache();
    } catch (err) {
      throw new Error(t("数据库缓存已清理，界面缓存刷新失败：", "Cache cleared, but UI refresh failed: ") + errorText(err));
    } finally {
      if (!signal.aborted) await loadStats();
    }
    if (!signal.aborted) ctx.toast(t("已清理图标缓存", "Icon cache cleared"), "success");
  }

  function setBusy(value) {
    busy = value;
    view.setAttribute("aria-busy", String(value));
    for (const btn of view.querySelectorAll("button[data-portable]")) {
      const action = btn.dataset.portable;
      if (action !== "next" && action !== "prev") btn.disabled = value || (action === "clear" && !stats);
    }
    if (!value) progress("");
  }

  view.addEventListener("click", async event => {
    const btn = event.target.closest("button[data-portable]");
    if (!btn || btn.disabled || busy || signal.aborted) return;
    const action = btn.dataset.portable;
    if (action === "prev" || action === "next") {
      const details = btn.closest("details");
      paintItems(details, Number(details.dataset.page) + (action === "prev" ? -1 : 1));
      return;
    }
    setBusy(true);
    status.hidden = true;
    try {
      if (action === "cancel") closePreview();
      if (action === "export") {
        const file = await ctx.native(() => ctx.api("ExportPortableRules"));
        if (file && !signal.aborted) ctx.toast(t("已导出 ", "Exported ") + file, "success");
      }
      if (action === "preview") {
        closePreview();
        const result = await ctx.native(() => ctx.api("PreviewPortableRules"));
        if (!signal.aborted && result?.token) paintPreview(result);
      }
      if (action === "apply") await apply();
      if (action === "refresh") await loadStats();
      if (action === "clear") await clearCache();
    } catch (err) {
      if (!signal.aborted) {
        status.textContent = errorText(err);
        status.hidden = false;
      }
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  }, { signal });

  setBusy(true);
  await Promise.all([loadSummary(), loadStats()]);
  if (!signal.aborted) {
    setBusy(false);
    ctx.icons();
  }
}
