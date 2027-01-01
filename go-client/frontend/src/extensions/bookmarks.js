import "./bookmarks.css";

const PAGE_SIZE = 40;

export function isBookmarkURL(value) {
  const raw = String(value || "").trim();
  if (!/^https?:\/\/[^/]/i.test(raw) || /[\s\\"<>\x00-\x1f]/.test(raw)) return false;
  try {
    const url = new URL(raw);
    return Boolean(url.hostname) && !url.username && !url.password && url.port !== "0";
  } catch {
    return false;
  }
}

// Indices belong to the immutable preview, not the visible page or the live library.
export function bookmarkSelection(data) {
  const existing = new Set(data.existing);
  const omitted = new Set();
  return {
    ...data, existing, omitted, replace: false, offset: 0,
    available(i) { return this.replace || !existing.has(i); },
    checked(i) { return this.available(i) && !omitted.has(i); },
    count() {
      let n = this.items.length - (this.replace ? 0 : existing.size);
      for (const i of omitted) if (this.available(i)) n--;
      return n;
    },
    selectAll(checked) {
      this.items.forEach((_, i) => {
        if (!this.available(i)) return;
        if (checked) omitted.delete(i);
        else omitted.add(i);
      });
    },
    selected() { return this.items.filter((_, i) => this.checked(i)); },
  };
}

export async function mount(root, ctx) {
  const {signal, esc} = ctx;
  if (signal.aborted) return;
  const t = (zh, en) => ctx.lang === "en-US" ? en : zh;
  const icon = name => `<i data-lucide="${name}"></i>`;
  const button = (action, glyph, label, style = "bm-icon", text = "") =>
    `<button type="button" class="${style}" data-bm="${action}" title="${label}" aria-label="${label}">${icon(glyph)}${text}</button>`;
  const box = root.ownerDocument.createElement("section");
  box.className = "gg-bookmarks";
  const searchLabel = t("搜索标题、拼音、文件夹或域名", "Search title, pinyin, folder or domain");
  const allFolders = t("全部文件夹", "All folders");
  const unfiled = t("未分类", "Unfiled");
  const importLabel = t("导入", "Import");
  const addLabel = t("添加书签", "Add bookmark");
  const clearLabel = t("清空本地书签", "Clear local bookmarks");
  box.innerHTML = `
    <div class="bm-library">
      <div class="bm-tools">
        <div class="bm-import">
          <select class="bm-source" aria-label="${t("导入来源", "Import source")}">
            <option value="file">HTML / JSON</option>
            ${["Chrome", "Edge", "Brave"].map(name => `<option value="${name.toLowerCase()}">${name} · ${t("本机", "Local")}</option>`).join("")}
          </select>
          ${button("preview", "folder-input", importLabel, "primary", importLabel)}
        </div>
        <div class="bm-actions">
          ${button("add", "plus", addLabel, "ghost", t("添加", "Add"))}
          ${button("export", "file-output", t("导出全部书签为 HTML", "Export all to HTML"))}
          ${button("clear", "trash-2", clearLabel, "bm-icon bm-danger")}
        </div>
      </div>
      <div class="bm-filters">
        <label class="bm-search">${icon("search")}
          <input type="search" maxlength="256" autocomplete="off" spellcheck="false" aria-label="${searchLabel}" placeholder="${searchLabel}">
        </label>
        <select class="bm-folder" aria-label="${t("文件夹", "Folder")}"><option value="">${allFolders}</option></select>
      </div>
    </div>
    <div class="bm-preview" hidden></div>
    <div class="bm-summary">
      <span class="bm-count" role="status"></span>
      <div class="bm-pager" hidden>
        ${button("prev", "chevron-left", t("上一页", "Previous page"))}
        <span></span>
        ${button("next", "chevron-right", t("下一页", "Next page"))}
      </div>
    </div>
    <div class="bm-rows"></div>`;
  root.replaceChildren(box);
  const $ = selector => box.querySelector(selector);
  const command = action => $(`[data-bm="${action}"]`);
  const search = $(".bm-search input");
  const folder = $(".bm-folder");
  const rows = $(".bm-rows");
  const pane = $(".bm-preview");
  let page = {items: [], count: 0, total: 0, offset: 0};
  let preview = null;
  let foldersReady = false;
  let busy = false;
  let request = 0;
  let timer;

  function renderRows() {
    const {offset, items} = preview || page;
    const total = preview ? items.length : page.total;
    const pager = $(".bm-pager");
    pager.hidden = total <= PAGE_SIZE;
    $(".bm-pager span").textContent = `${Math.floor(offset / PAGE_SIZE) + 1} / ${Math.max(1, Math.ceil(total / PAGE_SIZE))}`;
    command("prev").disabled = offset <= 0;
    command("next").disabled = offset + PAGE_SIZE >= total;
    const count = total === page.count
      ? t(`共 ${total} 条`, `${total} bookmarks`)
      : t(`${total} 条 · 共 ${page.count} 条`, `${total} of ${page.count} bookmarks`);
    $(".bm-count").textContent = preview ? t(`有效 ${total} 条`, `${total} valid`) : count;
    if (!items.length) {
      const empty = preview ? t("没有可导入的 HTTP(S) 书签", "No HTTP(S) bookmarks to import")
        : page.count ? t("没有匹配的书签", "No matches") : t("暂无书签", "No bookmarks yet");
      rows.innerHTML = `<div class="bm-empty">${icon(page.count ? "search-x" : "globe")}${empty}</div>`;
    } else {
      const visible = preview ? items.slice(offset, offset + PAGE_SIZE) : items;
      rows.innerHTML = visible.map((b, i) => {
        const index = preview ? offset + i : i;
        const path = esc(b.folder || unfiled);
        const title = esc(b.title);
        const url = esc(b.url);
        const summary = `<span class="bm-info"><strong dir="auto">${title}</strong><small dir="ltr">${url}</small></span>
          <span class="bm-location" title="${path}">${icon("folder")}<span>${path}</span></span>`;
        if (preview) {
          return `<label class="bm-row bm-choice" title="${title}&#10;${url}">
            <input type="checkbox" data-bm-item="${index}" aria-label="${title}" ${preview.checked(index) ? "checked" : ""} ${preview.available(index) ? "" : "disabled"}>
            ${summary}
            ${preview.existing.has(index) ? `<small class="bm-existing">${t("已收藏", "Saved")}</small>` : ""}
          </label>`;
        }
        return `<div class="bm-row" data-bm-index="${index}">
          <button type="button" class="bm-open" data-bm="open" title="${title}&#10;${url}" aria-label="${t("打开", "Open")} ${title}">${summary}</button>
          <div class="bm-actions">
            ${button("edit", "pencil", t("编辑书签", "Edit bookmark"))}
            ${button("remove", "trash-2", t("删除书签", "Delete bookmark"), "bm-icon bm-danger")}
          </div>
        </div>`;
      }).join("");
    }
    rows.scrollTop = 0;
    ctx.icons();
  }

  function syncSelection() {
    const count = preview.count();
    const available = preview.items.length - (preview.replace ? 0 : preview.existing.size);
    const all = $(".bm-all");
    all.disabled = available === 0;
    all.checked = available > 0 && count === available;
    all.indeterminate = count > 0 && count < available;
    command("confirm").disabled = count === 0;
    $(".bm-selected").textContent = t(`确认导入 ${count} 条`, `Import ${count}`);
  }

  function showPreview(data) {
    preview = bookmarkSelection(data);
    $(".bm-library").hidden = true;
    pane.hidden = false;
    pane.innerHTML = `
      <div class="bm-tools">
        <strong>${t("导入预览", "Import preview")}</strong>
        <span class="bm-file" title="${esc(data.file)}">${esc(data.file)}</span>
        ${button("cancel", "x", t("取消导入", "Cancel import"))}
      </div>
      <p>${esc(data.format)} · ${t(`文件内重复 ${data.duplicates} 条（保留首条） · 无效 ${data.invalid} 条`,
        `${data.duplicates} duplicates (first kept) · ${data.invalid} invalid`)}</p>
      <div class="bm-tools">
        <label><input class="bm-all" type="checkbox">${t("全选", "Select all")}</label>
        ${data.existing.length ? `<label><input class="bm-replace" type="checkbox">${t(`更新已有 ${data.existing.length} 条`, `Update ${data.existing.length} saved`)}</label>` : ""}
        ${button("confirm", "check", t("确认导入", "Confirm import"), "primary", '<span class="bm-selected"></span>')}
      </div>`;
    syncSelection();
    renderRows();
  }

  function closePreview() {
    preview = null;
    pane.hidden = true;
    pane.replaceChildren();
    $(".bm-library").hidden = false;
  }

  function resetFilters() {
    search.value = "";
    folder.value = "";
  }

  function message(err) {
    return String(err?.message || err || t("操作失败", "Operation failed"));
  }

  async function load(offset = 0, includeFolders = false) {
    clearTimeout(timer);
    // If typing supersedes the initial load, the next request still needs the folder list.
    if (includeFolders) foldersReady = false;
    includeFolders = !foldersReady;
    const ticket = ++request;
    const path = folder.value;
    rows.setAttribute("aria-busy", "true");
    try {
      const result = await ctx.api("ListBookmarks", {
        query: search.value.trim(), folder: path === "/" ? "" : path,
        unfiled: path === "/", offset, includeFolders,
      });
      if (signal.aborted || ticket !== request || preview) return;
      page = result;
      if (includeFolders) {
        folder.innerHTML = `<option value="">${allFolders}</option>` + result.folders.map(name =>
          `<option value="${esc(name || "/")}">${esc(name || unfiled)}</option>`).join("");
        folder.value = path;
        foldersReady = true;
        if (folder.selectedIndex < 0) {
          folder.value = "";
          return load();
        }
      }
      command("export").disabled = !page.count;
      command("clear").disabled = !page.count;
      renderRows();
    } catch (err) {
      if (signal.aborted || ticket !== request || preview) return;
      page = {items: [], count: 0, total: 0, offset: 0};
      command("export").disabled = true;
      command("clear").disabled = false;
      $(".bm-count").textContent = "";
      $(".bm-pager").hidden = true;
      rows.innerHTML = `<div class="bm-empty bm-error">${esc(message(err))}${button("retry", "refresh-cw", t("重试", "Retry"))}</div>`;
      ctx.icons();
    } finally {
      if (!signal.aborted && ticket === request) rows.removeAttribute("aria-busy");
    }
  }

  async function edit(item) {
    let draft = item || {title: "", url: "", folder: folder.value === "/" ? "" : folder.value};
    let error = "";
    while (!signal.aborted) {
      const next = await ctx.dialog({
        title: item ? t("编辑书签", "Edit bookmark") : addLabel,
        icon: item ? "pencil" : "plus", message: error, confirmLabel: t("保存", "Save"),
        fields: [
          {key: "url", label: t("网址 (HTTP / HTTPS)", "URL (HTTP / HTTPS)"), value: draft.url, required: true, maxlength: 8192},
          {key: "title", label: t("标题", "Title"), value: draft.title, maxlength: 512},
          {key: "folder", label: t("文件夹", "Folder"), value: draft.folder, maxlength: 1024},
        ],
      });
      if (!next || signal.aborted) return;
      draft = next;
      if (!isBookmarkURL(next.url)) {
        error = t("请输入有效的 HTTP 或 HTTPS 网址", "Enter a valid HTTP or HTTPS URL");
        continue;
      }
      try {
        await ctx.api("SaveBookmark", item?.url || "", next);
      } catch (err) {
        error = message(err);
        continue;
      }
      if (signal.aborted) return;
      ctx.toast(t("书签已保存", "Bookmark saved"));
      if (!item) resetFilters();
      return load(item ? page.offset : 0, true);
    }
  }

  async function act(action, item) {
    switch (action) {
      case "retry": return load(0, true);
      case "prev":
      case "next": {
        const step = action === "next" ? PAGE_SIZE : -PAGE_SIZE;
        if (!preview) return load(page.offset + step);
        preview.offset += step;
        return renderRows();
      }
      case "open":
        if (!isBookmarkURL(item.url)) throw new Error(t("无效网址", "Invalid URL"));
        return ctx.api("OpenURL", item.url);
      case "add":
      case "edit": return edit(item);
      case "remove":
      case "clear": {
        const clear = action === "clear";
        const confirmed = await ctx.dialog({
          title: clear ? clearLabel : t("删除书签", "Delete bookmark"),
          message: clear ? t("将永久删除 GGDesk 中的全部书签，不影响浏览器。", "Delete all GGDesk bookmarks permanently? Browser bookmarks are not affected.")
            : `${item.title}\n${item.url}`,
          confirmLabel: clear ? t("清空", "Clear") : t("删除", "Delete"),
          danger: true, icon: "trash-2",
        });
        if (!confirmed || signal.aborted) return;
        if (clear) await ctx.api("ClearBookmarks");
        else await ctx.api("DeleteBookmark", item.url);
        if (signal.aborted) return;
        if (clear) resetFilters();
        ctx.toast(clear ? t("本地书签已清空", "Local bookmarks cleared") : t("书签已删除", "Bookmark deleted"));
        return load(clear ? 0 : page.offset, true);
      }
      case "export": {
        const n = await ctx.native(() => ctx.api("ExportBookmarks"));
        if (!signal.aborted && n) ctx.toast(t(`已导出 ${n} 条书签`, `Exported ${n} bookmarks`));
        return;
      }
      case "preview": {
        const data = await ctx.native(() => ctx.api("PreviewBookmarks", $(".bm-source").value));
        if (signal.aborted || !data?.file) return;
        clearTimeout(timer);
        request++;
        rows.removeAttribute("aria-busy");
        return showPreview(data);
      }
      case "cancel":
        closePreview();
        return load(page.offset, true);
      case "confirm": {
        const chosen = preview.selected();
        if (!chosen.length) return;
        const {added, updated, skipped} = await ctx.api("ImportBookmarks", chosen, preview.replace);
        if (signal.aborted) return;
        closePreview();
        resetFilters();
        ctx.toast(t(`新增 ${added} 条，更新 ${updated} 条，跳过 ${skipped} 条`, `Added ${added}, updated ${updated}, skipped ${skipped}`));
        return load(0, true);
      }
    }
  }

  box.addEventListener("click", async event => {
    const target = event.target.closest("button[data-bm]");
    if (!target || busy || target.disabled) return;
    const index = target.closest("[data-bm-index]")?.dataset.bmIndex;
    busy = true;
    box.setAttribute("aria-busy", "true");
    try {
      await act(target.dataset.bm, page.items[index]);
    } catch (err) {
      if (!signal.aborted) ctx.toast(message(err), "error");
    } finally {
      busy = false;
      if (!signal.aborted) box.removeAttribute("aria-busy");
    }
  }, {signal});

  box.addEventListener("change", ({target}) => {
    if (target === folder) return void load();
    if (!preview) return;
    if (target.matches(".bm-all")) preview.selectAll(target.checked);
    else if (target.matches(".bm-replace")) preview.replace = target.checked;
    else if (target.matches("[data-bm-item]")) {
      const index = Number(target.dataset.bmItem);
      if (target.checked) preview.omitted.delete(index);
      else preview.omitted.add(index);
    } else return;
    syncSelection();
    if (!target.matches("[data-bm-item]")) renderRows();
  }, {signal});

  const schedule = event => {
    clearTimeout(timer);
    request++;
    if (!event.isComposing) timer = setTimeout(() => load(), 140);
  };
  search.addEventListener("input", schedule, {signal});
  search.addEventListener("compositionend", schedule, {signal});
  signal.addEventListener("abort", () => {
    clearTimeout(timer);
    preview = null;
    box.remove();
  }, {once: true});

  command("export").disabled = true;
  command("clear").disabled = true;
  ctx.icons();
  await load(0, true);
}
