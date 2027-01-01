import "./archive.css";

export async function mount(root, ctx) {
  const { signal, esc, controls } = ctx;
  if (signal.aborted) return;
  const t = (zh, en) => ctx.lang === "en-US" ? en : zh;
  const date = new Intl.DateTimeFormat(ctx.lang, {
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23",
  });
  const size = bytes => bytes < 1024 ? bytes + " B" :
    bytes < 1048576 ? (bytes / 1024).toFixed(1) + " KiB" : (bytes / 1048576).toFixed(1) + " MiB";
  const count = n => t(n + " 个快捷方式", n + (n === 1 ? " shortcut" : " shortcuts"));
  const icon = name => `<i data-lucide="${name}" aria-hidden="true"></i>`;
  const tool = (action, name, label) =>
    `<button type="button" class="plugin-icon" data-archive="${action}" title="${label}" aria-label="${label}">${icon(name)}</button>`;
  const stamp = batch => date.format(batch.createdAt);
  const tag = batch => "#" + batch.id.slice(0, 8);
  let batches = [], selected, files, busy = false, problem = "", result;
  let query = "", retryAction = "refresh";

  controls.insertAdjacentHTML("beforeend", tool("refresh", "refresh-cw", t("刷新归档", "Refresh archives")));
  const refresh = controls.querySelector('[data-archive="refresh"]');
  signal.addEventListener("abort", () => refresh.remove(), { once: true });
  root.innerHTML = `<section class="ar-page" translate="no"><p class="ar-empty" role="status">${t("读取归档中…", "Loading archives…")}</p></section>`;
  const view = root.querySelector(".ar-page");

  function notice() {
    return problem ? `<div class="ar-error" role="alert">${icon("alert-triangle")}<span>${esc(problem)}</span>
      ${tool("retry", "refresh-cw", t("重试", "Retry"))}</div>` : "";
  }

  function renderList() {
    const bytes = batches.reduce((sum, batch) => sum + batch.bytes, 0);
    return `<div class="ar-summary">
      <strong>${t("归档批次", "Batches")} · ${batches.length}</strong>
      <span>${size(bytes)} / 256 MiB</span>
    </div>
    ${notice()}
    <ol class="ar-batches">${batches.map((batch, i) => `<li>
      <button type="button" class="ar-row" data-archive="open" data-index="${i}">
        <span class="ar-mark ${batch.issue ? "ar-warn" : ""}">${icon(batch.issue ? "alert-triangle" : "folder-open")}</span>
        <span class="ar-info">
          <strong>${esc(stamp(batch))}</strong>
          <span class="ar-path" title="${esc(batch.outputPath || batch.issue)}">${esc(batch.outputPath || batch.issue)}</span>
        </span>
        <span class="ar-stats">${batch.issue ? t("异常", "Issue") : count(batch.count)}<small>${size(batch.bytes)} · ${esc(tag(batch))}</small></span>
        ${icon("chevron-right")}
      </button>
    </li>`).join("")} </ol>
    ${!problem && !batches.length ? `<p class="ar-empty">${t("暂无归档", "No archives yet")}</p>` : ""}`;
  }

  function restoreResult() {
    if (!result) return "";
    const { restored, skipped, failures, directory } = result;
    const details = (label, items) => items.length ? `<details><summary>${label} · ${items.length}</summary>
      <ul>${items.map(value => `<li>${esc(value)}</li>`).join("")}</ul></details>` : "";
    return `<div class="ar-result" role="status">
      <strong>${t(`已恢复 ${restored} 项`, `Restored: ${restored}`)}</strong> · ${esc(directory)}
      ${details(t("已跳过同名项", "Skipped existing names"), skipped)}
      ${details(t("恢复失败", "Failed"), failures)}
    </div>`;
  }

  function renderFiles() {
    const term = query.trim().toLowerCase();
    const matches = files.filter(item => item.name.toLowerCase().includes(term));
    const list = view.querySelector(".ar-files");
    list.innerHTML = matches.map(item => `<li><details>
      <summary><span>${esc(item.name)}</span><small>${size(item.size)}</small></summary>
      <code>SHA-256 · ${esc(item.sha256)}</code>
    </details></li>`).join("") || `<li class="ar-empty">${t("没有匹配的文件", "No matching files")}</li>`;
  }

  function renderDetail() {
    const search = t("搜索文件名", "Search filenames");
    const verify = t("重新校验", "Verify again");
    return `<div class="ar-summary">
      ${tool("back", "arrow-left", t("全部归档", "All archives"))}
      <strong>${esc(stamp(selected))}</strong>
      <span>${esc(tag(selected))} · ${size(selected.bytes)}</span>
    </div>
    <div class="ar-source">${esc(selected.outputPath)}</div>
    <div class="ar-tools">
      ${files && !problem ? `<span class="ar-verified">${icon("shield-check")}${t("校验通过", "Verified")} · ${count(files.length)}</span>` : ""}
      <div class="ar-actions">
        <button type="button" class="primary compact" data-archive="restore" ${files ? "" : "disabled"}>
          ${icon("folder-input")}${t("恢复整批", "Restore batch")}
        </button>
        ${tool("verify", "shield-check", verify)}
        ${tool("remove", "trash-2", t("移除此批备份", "Remove this backup"))}
      </div>
    </div>
    ${notice()}${restoreResult()}
    ${files ? `<label class="ar-search">${icon("search")}<input type="search" aria-label="${search}" placeholder="${search}" value="${esc(query)}"></label>
      <ul class="ar-files"></ul>` : ""}`;
  }

  function draw() {
    view.innerHTML = selected ? renderDetail() : renderList();
    if (files) renderFiles();
    ctx.icons();
  }

  function showList() {
    selected = files = result = undefined;
    query = problem = "";
  }

  async function verify(batch) {
    selected = batch;
    files = result = undefined;
    const items = await ctx.api("VerifyShortcutArchive", batch.id);
    if (!signal.aborted) {
      files = items;
      problem = "";
    }
  }

  async function load(itemID) {
    const rows = await ctx.api("ListShortcutArchives");
    if (signal.aborted) return;
    batches = rows || [];
    const batch = batches.find(row => row.id === itemID);
    if (batch) await verify(batch);
    else showList();
  }

  async function restore() {
    const directory = await ctx.native(() => ctx.api("PickDirectory", t("选择恢复目录（跳过同名文件）", "Restore to (skip existing names)")));
    if (!directory || signal.aborted) return;
    result = undefined;
    const report = await ctx.api("RestoreShortcutArchive", selected.id, directory);
    if (signal.aborted) return;
    problem = "";
    result = { ...report, directory };
    const { restored, skipped, failures } = report;
    ctx.toast(t(`恢复 ${restored} 项，跳过 ${skipped.length} 项，失败 ${failures.length} 项`,
      `Restored ${restored}, skipped ${skipped.length}, failed ${failures.length}`), failures.length ? "error" : "success");
  }

  async function remove() {
    const batch = selected;
    const confirmed = await ctx.dialog({
      title: t("移除此批备份？", "Remove this backup?"),
      message: `${stamp(batch)} · ${tag(batch)} · ${size(batch.bytes)}${t("。", ". ")}` +
        t("仅移除这份归档，原件和已恢复的文件不受影响。此操作不可撤销。",
          "Only this backup will be removed. Original and restored files are unaffected. This cannot be undone."),
      danger: true, icon: "trash-2", confirmLabel: t("确认移除", "Remove backup"),
    });
    if (confirmed !== true || signal.aborted) return;
    await ctx.api("RemoveShortcutArchive", batch.id, true);
    if (signal.aborted) return;
    batches = batches.filter(item => item.id !== batch.id);
    showList();
    ctx.toast(t("已移除这批备份", "Backup removed"));
  }

  async function run(action, index) {
    if (busy || signal.aborted) return;
    if (action === "retry") action = retryAction;
    const previous = selected;
    busy = refresh.disabled = true;
    view.inert = true;
    view.setAttribute("aria-busy", "true");
    try {
      switch (action) {
        case "open": await verify(batches[index]); break;
        case "back": showList(); break;
        case "verify": await verify(selected); break;
        case "restore": await restore(); break;
        case "remove": await remove(); break;
        case "initial": await load(ctx.itemID); break;
        case "refresh": await load(selected?.id); break;
      }
    } catch (error) {
      if (signal.aborted) return;
      if (action === "remove" || action === "restore") retryAction = action;
      else retryAction = selected ? "verify" : "refresh";
      problem = ctx.error ? ctx.error(error) : String(error?.message || error);
    } finally {
      busy = false;
      if (!signal.aborted) {
        refresh.disabled = view.inert = false;
        view.removeAttribute("aria-busy");
        draw();
        if (action === "open") view.querySelector('[data-archive="back"]')?.focus();
        if (action === "back") view.querySelector(`[data-index="${batches.indexOf(previous)}"]`)?.focus();
      }
    }
  }

  refresh.addEventListener("click", () => run("refresh"), { signal });
  view.addEventListener("click", event => {
    const button = event.target.closest("button[data-archive]");
    if (button && !button.disabled) run(button.dataset.archive, button.dataset.index);
  }, { signal });
  view.addEventListener("input", event => {
    if (event.target.type !== "search" || !files) return;
    query = event.target.value;
    renderFiles();
  }, { signal });
  await run("initial");
}
