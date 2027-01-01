import "./collections.css";

const pageSize = 60;
const icon = name => `<i data-lucide="${name}"></i>`;
const folderKey = row => row.folder.toLowerCase();
const tagKeys = row => row.tagIDs.length ? row.tagIDs : [""];

function groupsFor(items, tags, folders, t, lang) {
  const groups = new Map();
  if (!folders) {
    groups.set("", { name:t("未标记", "Untagged"), icon:"tag", count:0 });
    for (const tag of tags) groups.set(tag.id, { ...tag, icon:"tag", count:0 });
  }
  for (const row of items) {
    if (folders) {
      const key = folderKey(row);
      if (!groups.has(key)) {
        const name = row.folder || t("无文件夹", "No folder");
        const parts = row.folder.split(/[\\/]/).filter(Boolean);
        const caption = parts.length > 1 ? parts.slice(-2).join("\\") : name;
        groups.set(key, { name, caption, icon:key ? "folder" : "layers", count:0 });
      }
      groups.get(key).count++;
    } else {
      for (const key of tagKeys(row)) groups.get(key).count++;
    }
  }
  const rest = Array.from(groups, ([key, group]) => ({ key, ...group }));
  if (folders) {
    const collator = new Intl.Collator(lang, { numeric:true, sensitivity:"base" });
    rest.sort((a, b) => Number(!a.key) - Number(!b.key) || collator.compare(a.name, b.name));
  }
  return [{ key:null, name:t("全部", "All"), icon:"layers", count:items.length }, ...rest];
}

function matches(row, query, names) {
  const s = row.shortcut;
  return !query || [s.name, s.aliases, s.category, s.exePath, s.lnkPath, row.folder, ...row.tagIDs.map(id => names.get(id))]
    .some(value => value?.toLowerCase().includes(query));
}

function tagDraft(rows) {
  const counts = new Map();
  for (const row of rows) {
    for (const id of row.tagIDs) counts.set(id, (counts.get(id) || 0) + 1);
  }
  return { rows, counts, changes:new Map() };
}

export async function mount(root, ctx) {
  const { signal, esc, controls } = ctx;
  if (signal.aborted) return;
  const t = (zh, en) => ctx.lang === "en-US" ? en : zh;
  const $ = selector => root.querySelector(selector);
  const tool = (action, glyph, label, extra = "") => `<button type="button" class="plugin-icon${action === "delete" ? " danger-icon" : ""}"
    data-cl="${action}" title="${esc(label)}" aria-label="${esc(label)}" ${extra}>${icon(glyph)}</button>`;
  const search = (label, value = "") => `<label class="ext-find">${icon("search")}<input type="search" autocomplete="off"
    placeholder="${label}" aria-label="${label}" value="${esc(value)}"></label>`;
  // 长路径保留末端，避免不同目录截断后只剩相同的盘符和用户目录。
  const location = path => `<span class="cl-location" dir="rtl"><bdi dir="ltr">${esc(path)}</bdi></span>`;
  const createLabel = t("新建标签", "New tag");
  const editLabel = t("编辑标签", "Edit tags");
  const tabs = [t("标签", "Tags"), t("文件夹", "Folders")];
  let folders = false, group = null, query = "", page = 0;
  let data = await ctx.api("ListShortcutCollections");
  if (signal.aborted) return;
  let groups, filtered, draft, busy = false;
  const selected = new Set();
  const tools = document.createElement("div");
  tools.className = "cl-tools";
  tools.innerHTML = tool("create", "plus", createLabel) + tool("refresh", "refresh-cw", t("刷新", "Refresh"));
  controls.append(tools);
  signal.addEventListener("abort", () => tools.remove(), { once:true });

  function browse() {
    draft = null;
    tools.hidden = false;
    groups = groupsFor(data.items, data.tags, folders, t, ctx.lang);
    if (!groups.some(g => g.key === group)) group = null;
    const active = current();
    root.innerHTML = `<section class="cl-view" translate="no">
      <div class="cl-toolbar">
        <div class="cl-modes" role="group" aria-label="${t("分组方式", "Group by")}">
          ${tabs.map((name, i) => `<button data-cl="mode" data-index="${i}" aria-pressed="${Boolean(i) === folders}">
            ${icon(i ? "folder-open" : "tags")}${name}</button>`).join("")}
        </div>
        ${search(t("名称、标签、路径或分类", "Name, tag, path or category"), query)}
      </div>
      <div class="cl-layout">
        <nav class="cl-groups" aria-label="${tabs[+folders]}">
          ${groups.map((g, i) => `<button data-cl="group" data-index="${i}" title="${esc(g.name)}" aria-pressed="${group === g.key}">
            ${icon(g.icon)}${folders && g.key ? location(g.name) : `<span dir="auto">${esc(g.name)}</span>`}<small>${g.count}</small>
          </button>`).join("")}
        </nav>
        <div class="cl-content">
          <div class="cl-heading">
            <strong title="${esc(active.name)}">${folders && group ? location(active.name) : esc(active.name)}</strong>
            <select aria-label="${tabs[+folders]}" title="${esc(active.name)}">${groups.map(g => `<option title="${esc(g.name)}"
              ${group === g.key ? "selected" : ""}>${esc(g.caption || g.name)} (${g.count})</option>`).join("")}</select>
            ${active.id ? tool("rename", "pencil", t("重命名标签", "Rename tag")) + tool("delete", "trash-2", t("删除标签", "Delete tag")) : ""}
          </div>
          <div class="cl-selection">
            <label><input type="checkbox" data-all aria-label="${t("选择全部筛选结果", "Select all results")}"><span aria-live="polite"></span></label>
            <button class="ghost" data-cl="batch">${icon("tags")}${editLabel}</button>
          </div>
          <div class="cl-results"></div>
          <div class="cl-pages"></div>
        </div>
      </div>
    </section>`;
    $(".cl-groups [aria-pressed=true]")?.scrollIntoView({block:"nearest"});
    filter();
  }

  function current() {
    return groups.find(g => g.key === group);
  }

  function filter() {
    const text = query.trim().toLowerCase();
    const names = new Map(data.tags.map(tag => [tag.id, tag.name]));
    filtered = data.items.filter(row =>
      (group === null || (folders ? folderKey(row) === group : tagKeys(row).includes(group))) && matches(row, text, names));
    if (folders && group === null) {
      const order = new Map(groups.map((g, i) => [g.key, i]));
      filtered.sort((a, b) => order.get(folderKey(a)) - order.get(folderKey(b)));
    }
    const pages = Math.ceil(filtered.length / pageSize);
    page = Math.min(page, Math.max(0, pages - 1));
    const start = page * pageSize;
    let previous;
    const rows = filtered.slice(start, start + pageSize).map(row => {
      const s = row.shortcut;
      const path = s.exePath || s.lnkPath || "";
      const key = folderKey(row);
      let heading = "";
      if (folders && group === null && previous !== key) {
        const name = row.folder || t("无文件夹", "No folder");
        heading = `<h3 title="${esc(name)}">${icon(key ? "folder" : "layers")}${location(name)}</h3>`;
        previous = key;
      }
      const attrs = `data-id="${s.id}"`;
      return `${heading}<div class="cl-row">
        <input type="checkbox" ${attrs} aria-label="${esc(t("选择 ", "Select ") + s.name)}" ${selected.has(s.id) ? "checked" : ""}>
        <div class="cl-item">
          <div class="cl-name">${s.pinned ? icon("pin") : ""}<strong title="${esc(s.name)}">${esc(s.name)}</strong>
            <small title="${esc(s.category)}">${esc(s.category)}</small></div>
          <span class="cl-path" title="${esc(path)}">${key ? location(path) : esc(path)}</span>
          ${row.tagIDs.length ? `<div class="cl-chips">${row.tagIDs.map(id => `<button data-cl="tag" data-tag="${esc(id)}"
            title="${esc(names.get(id))}">${esc(names.get(id))}</button>`).join("")}</div>` : ""}
        </div>
        ${tool("edit", "tag", editLabel + " · " + s.name, attrs)}
        ${tool("start", "play", t("启动 ", "Launch ") + s.name, attrs)}
      </div>`;
    });
    $(".cl-results").innerHTML = rows.join("") || `<p class="cl-empty">${icon("search-x")}${t("没有匹配的快捷方式", "No matching shortcuts")}</p>`;
    $(".cl-results").scrollTop = 0;
    $(".cl-pages").innerHTML = pages > 1 ? tool("prev", "chevron-left", t("上一页", "Previous"), page ? "" : "disabled")
      + `<span>${page + 1} / ${pages}</span>` + tool("next", "chevron-right", t("下一页", "Next"), page + 1 === pages ? "disabled" : "") : "";
    selection();
    ctx.icons();
  }

  function selection() {
    const all = $("[data-all]");
    all.checked = selected.size > 0 && selected.size === filtered.length;
    all.indeterminate = selected.size > 0 && !all.checked;
    all.disabled = !filtered.length;
    $(".cl-selection span").textContent = selected.size ? t(`已选 ${selected.size} / ${filtered.length}`, `${selected.size} / ${filtered.length} selected`)
      : t(`${filtered.length} 项`, `${filtered.length} items`);
    $('[data-cl="batch"]').disabled = !selected.size;
  }

  function edit(rows) {
    draft = tagDraft(rows);
    tools.hidden = true;
    const title = rows.length === 1 ? rows[0].shortcut.name : t(`已选 ${rows.length} 项`, `${rows.length} selected`);
    root.innerHTML = `<section class="cl-view cl-editor" translate="no">
      <div class="cl-heading">${icon("tags")}<strong>${editLabel}</strong>
        <span title="${esc(title)}">${esc(title)}</span></div>
      <div class="cl-toolbar">
        ${search(t("搜索标签", "Find tags"))}
        <button class="ghost" data-cl="create">${icon("plus")}${createLabel}</button>
      </div>
      <div class="cl-options"></div>
      <div class="cl-footer">
        ${tool("undo", "undo-2", t("还原选择", "Reset selection"))}
        <button class="ghost" data-cl="cancel">${t("取消", "Cancel")}</button>
        <button class="primary" data-cl="save">${icon("check")}${t("保存", "Save")}</button>
      </div>
    </section>`;
    options();
    $("input[type=search]").focus();
  }

  function options() {
    const text = $("input[type=search]").value.trim().toLowerCase();
    const tags = data.tags.filter(tag => tag.name.toLowerCase().includes(text));
    $(".cl-options").innerHTML = tags.map(tag => {
      const count = draft.changes.has(tag.id) ? (draft.changes.get(tag.id) ? draft.rows.length : 0) : draft.counts.get(tag.id) || 0;
      const checked = count === draft.rows.length;
      const mixed = count > 0 && !checked;
      return `<label>
        <input type="checkbox" data-tag="${esc(tag.id)}" ${checked ? "checked" : ""} ${mixed ? "data-mixed" : ""}>
        <span>${esc(tag.name)}</span>
        ${draft.rows.length > 1 ? `<small>${count} / ${draft.rows.length}</small>` : ""}
      </label>`;
    }).join("") || `<p class="cl-empty">${text ? t("没有匹配的标签", "No matching tags") : t("暂无标签", "No tags yet")}</p>`;
    for (const input of root.querySelectorAll("[data-mixed]")) input.indeterminate = true;
    draftActions();
    ctx.icons();
  }

  function draftActions() {
    $('[data-cl="save"]').disabled = $('[data-cl="undo"]').disabled = !draft.changes.size;
  }

  async function apply() {
    const add = [], remove = [];
    for (const [id, checked] of draft.changes) (checked ? add : remove).push(id);
    const editor = $(".cl-editor");
    editor.inert = true;
    try {
      await ctx.api("UpdateShortcutTags", draft.rows.map(row => row.shortcut.id), add, remove);
    } finally {
      if (!signal.aborted) editor.inert = false;
    }
    if (signal.aborted) return;
    for (const row of draft.rows) {
      const ids = new Set(row.tagIDs);
      for (const [id, checked] of draft.changes) checked ? ids.add(id) : ids.delete(id);
      row.tagIDs = data.tags.filter(tag => ids.has(tag.id)).map(tag => tag.id);
    }
    selected.clear();
    browse();
    ctx.toast(t("标签已更新", "Tags updated"));
  }

  async function saveTag(existing) {
    const result = await ctx.dialog({
      title:existing ? t("重命名标签", "Rename tag") : createLabel,
      fields:[{ key:"name", label:t("标签名称", "Tag name"), value:existing?.name || "", required:true, maxlength:64 }],
      icon:"tag", confirmLabel:t("保存", "Save"),
    });
    if (signal.aborted || !result) return;
    const tag = await ctx.api("SaveCollectionTag", existing?.id || "", result.name.trim());
    if (signal.aborted) return;
    if (existing) data.tags = data.tags.filter(item => item.id !== existing.id);
    data.tags.push(tag);
    data.tags.sort((a, b) => a.name.localeCompare(b.name, ctx.lang));
    if (draft) {
      draft.changes.set(tag.id, true);
      $("input[type=search]").value = "";
      options();
      Array.from(root.querySelectorAll(".cl-options input")).find(el => el.dataset.tag === tag.id)?.focus();
    } else {
      browse();
      ctx.toast(existing ? t("标签已重命名", "Tag renamed") : t("标签已创建", "Tag created"));
    }
  }

  async function deleteTag() {
    const { id, name } = current();
    const ok = await ctx.dialog({
      title:t("删除标签", "Delete tag"),
      message:t(`删除“${name}”及全部关联？快捷方式和分类将保留。`, `Delete “${name}” from all shortcuts? Shortcuts and categories will be kept.`),
      icon:"trash-2", danger:true, confirmLabel:t("删除", "Delete"),
    });
    if (!ok || signal.aborted) return;
    await ctx.api("DeleteCollectionTag", id);
    if (signal.aborted) return;
    data.tags = data.tags.filter(tag => tag.id !== id);
    for (const row of data.items) row.tagIDs = row.tagIDs.filter(key => key !== id);
    navigate(false, null);
    ctx.toast(t("标签已删除", "Tag deleted"));
  }

  function navigate(nextFolders, nextGroup) {
    folders = nextFolders;
    group = nextGroup;
    selected.clear();
    page = 0;
    browse();
  }

  async function action(button) {
    const { cl, index, id, tag } = button.dataset;
    switch (cl) {
      case "refresh":
        data = await ctx.api("ListShortcutCollections");
        if (!signal.aborted) navigate(folders, group);
        break;
      case "mode": return navigate(index === "1", null);
      case "group": return navigate(folders, groups[index].key);
      case "tag": return navigate(false, tag);
      case "create": return saveTag();
      case "rename": return saveTag(current());
      case "delete": return deleteTag();
      case "prev": page--; return filter();
      case "next": page++; return filter();
      case "batch": return edit(filtered.filter(row => selected.has(row.shortcut.id)));
      case "edit": return edit([filtered.find(row => row.shortcut.id === Number(id))]);
      case "start": return ctx.startShortcut(filtered.find(row => row.shortcut.id === Number(id)).shortcut);
      case "undo": draft.changes.clear(); return options();
      case "cancel": return browse();
      case "save": return apply();
    }
  }

  async function click(event) {
    const button = event.target.closest("button[data-cl]");
    if (!button || button.disabled || busy) return;
    busy = true;
    try {
      await action(button);
    } catch (err) {
      if (!signal.aborted) ctx.toast(ctx.error?.(err) || err?.message || String(err), "error");
    } finally {
      busy = false;
    }
  }
  tools.addEventListener("click", click, { signal });
  root.addEventListener("click", click, { signal });
  root.addEventListener("input", event => {
    if (event.target.type !== "search" || event.isComposing) return;
    if (draft) return options();
    query = event.target.value;
    selected.clear();
    page = 0;
    filter();
  }, { signal });
  root.addEventListener("change", event => {
    const input = event.target;
    if (input.matches("select")) return navigate(folders, groups[input.selectedIndex].key);
    if (input.type !== "checkbox") return;
    if (draft) {
      const id = input.dataset.tag;
      const count = draft.counts.get(id) || 0;
      const next = input.checked ? draft.rows.length : 0;
      if (count === next) draft.changes.delete(id);
      else draft.changes.set(id, input.checked);
      const label = input.closest("label").querySelector("small");
      if (label) label.textContent = `${next} / ${draft.rows.length}`;
      draftActions();
      return;
    }
    if (input.hasAttribute("data-all")) {
      selected.clear();
      if (input.checked) for (const row of filtered) selected.add(row.shortcut.id);
      for (const box of root.querySelectorAll(".cl-row input")) box.checked = input.checked;
    } else {
      const id = Number(input.dataset.id);
      input.checked ? selected.add(id) : selected.delete(id);
    }
    selection();
  }, { signal });

  const item = Number(ctx.itemID);
  const row = item && data.items.find(row => row.shortcut.id === item);
  if (row) edit([row]);
  else {
    browse();
    if (item) ctx.toast(t("快捷方式已不存在", "Shortcut no longer exists"), "error");
  }
}
