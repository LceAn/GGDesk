const textLimit = 4096;
const pageSize = 36;
const emptyDraft = (kind) => ({ kind, text: "", due: "", pinned: false, done: false });

export function localDay(date = new Date()) {
  const pad = (part) => String(part).padStart(2, "0");
  return [String(date.getFullYear()).padStart(4, "0"), pad(date.getMonth() + 1), pad(date.getDate())].join("-");
}

export function filterNotes(items, kind, filter, query, today = localDay()) {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return items.filter((item) => {
    if (item.kind !== kind) return false;
    if (filter === "open" && item.done) return false;
    if (filter === "done" && !item.done) return false;
    if (filter === "pinned" && !item.pinned) return false;
    if (filter === "today" && (item.done || item.due !== today)) return false;
    if (filter === "overdue" && (item.done || !item.due || item.due >= today)) return false;
    if (!words.length) return true;
    const haystack = item.text.toLowerCase() + " " + item.due;
    return words.every((word) => haystack.includes(word));
  });
}

const icon = (name) => `<i data-lucide="${name}" aria-hidden="true"></i>`;
const iconButton = (action, name, label, attrs = "") => `
  <button type="button" class="nt-icon" data-nt="${action}" title="${label}" aria-label="${label}" ${attrs}>
    ${icon(name)}
  </button>`;

function markup() {
  return `
    <div data-tool-desktop></div>
    <section class="nt-page" aria-label="便签与待办">
      <div class="nt-toolbar">
        <div class="nt-kinds" role="group" aria-label="记录类型">
          <button type="button" data-nt="notes">${icon("file-text")}便签 <b></b></button>
          <button type="button" data-nt="tasks">${icon("check-circle-2")}待办 <b></b></button>
        </div>
        <label class="nt-search">${icon("search")}
          <input type="search" aria-label="搜索" placeholder="搜索内容或日期" autocomplete="off" maxlength="120">
        </label>
        ${iconButton("refresh", "refresh-cw", "刷新列表")}
      </div>
      <div class="nt-editor">
        <div class="nt-editing" hidden>正在编辑<span></span></div>
        <textarea rows="2" aria-label="内容" maxlength="${textLimit * 2}" spellcheck="false"></textarea>
        <div class="nt-editor-bar">
          ${iconButton("draft-pin", "pin", "置顶", 'aria-pressed="false"')}
          <label class="nt-date">
            <span aria-hidden="true">截止日期</span>
            <input type="date" aria-label="截止日期" title="截止日期" min="0001-01-01" max="9999-12-31">
          </label>
          ${iconButton("clear-date", "x", "清除截止日期", "hidden")}
          <small class="nt-count" aria-live="polite"></small>
          <div class="nt-submit">
            <button type="button" class="ghost compact" data-nt="cancel" hidden>取消</button>
            <button type="button" class="primary compact" data-nt="save">${icon("plus")}${icon("check")}<span></span></button>
          </div>
        </div>
        <div class="nt-conflict" role="status" hidden>
          <span>这条记录已有变动，草稿已保留。</span>
          <button type="button" data-nt="latest">载入最新</button>
          <button type="button" data-nt="duplicate">另存为新记录</button>
        </div>
      </div>
      <div class="nt-error" role="alert" hidden></div>
      <div class="nt-summary">
        <span role="status"></span>
        <select aria-label="筛选">
          <option value="all">全部</option>
          <option value="open">未完成</option>
          <option value="done">已完成</option>
          <option value="pinned">已置顶</option>
          <option value="today">今天到期</option>
          <option value="overdue">已逾期</option>
        </select>
      </div>
      <div class="nt-list" role="list"></div>
      <div class="nt-empty" hidden><span></span><button type="button" data-nt="reset">清除筛选</button></div>
      <button type="button" class="ghost compact" data-nt="more" hidden>显示更多</button>
    </section>`;
}

function dueLabel(item, today, esc) {
  if (!item.due) return "";
  const late = !item.done && item.due < today;
  const now = !item.done && item.due === today;
  const label = now ? "今天到期" : (late ? "已逾期 " : "") + item.due;
  return `<time class="nt-due${late ? " is-late" : now ? " is-today" : ""}" datetime="${esc(item.due)}" title="截止日期：${esc(item.due)}">
    ${icon("calendar-days")}${esc(label)}</time>`;
}

function noteRow(item, today, ctx, editing) {
  const task = item.kind === "tasks";
  const toggle = item.done ? "恢复待办" : "完成待办";
  const date = new Date(item.updatedAt);
  const stamp = localDay(date) === today ? date.toLocaleTimeString(ctx.lang, { hour: "2-digit", minute: "2-digit" }) : localDay(date);
  const [title, ...body] = item.text.split("\n");
  return `
    <article role="listitem" class="nt-row${item.done ? " is-done" : ""}${editing ? " is-editing" : ""}" data-note-id="${ctx.esc(item.id)}">
      ${task ? `<input type="checkbox" data-nt="done" title="${toggle}" aria-label="${toggle}" ${item.done ? "checked" : ""}>` : ""}
      <div class="nt-text" dir="auto"><strong>${ctx.esc(title)}</strong>${body.length ? `<div>${ctx.esc(body.join("\n"))}</div>` : ""}</div>
      <div class="nt-meta">
        ${item.done ? '<span class="nt-finished">已完成</span>' : ""}
        ${dueLabel(item, today, ctx.esc)}
        ${!item.due ? `<span title="更新于 ${ctx.esc(date.toLocaleString(ctx.lang))}">${ctx.esc(stamp)}</span>` : ""}
      </div>
      <div class="nt-actions">
        ${iconButton("pin", item.pinned ? "pin-off" : "pin", item.pinned ? "取消置顶" : "置顶", `aria-pressed="${item.pinned}"`)}
        ${iconButton("edit", "pencil", "编辑")}
        ${iconButton("delete", "trash-2", "删除")}
      </div>
    </article>`;
}

export async function mount(root, ctx) {
  const { signal } = ctx;
  if (signal.aborted) return;
  root.innerHTML = markup();
  await import("./notes.css");
  if (signal.aborted) return;
  const view = root.querySelector(".nt-page");
  const $ = (selector) => view.querySelector(selector);
  const action = (name) => $(`[data-nt="${name}"]`);
  const text = $("textarea");
  const date = $('input[type="date"]');
  const search = $('input[type="search"]');
  const filter = $("select");
  const list = $(".nt-list");
  const error = $(".nt-error");
  const modes = {
    notes: { draft: emptyDraft("notes"), edit: null, query: "", filter: "all" },
    tasks: { draft: emptyDraft("tasks"), edit: null, query: "", filter: "all" },
  };
  let kind = ctx.itemID === "tasks" ? "tasks" : "notes";
  let mode = modes[kind];
  const current = () => mode.edit || mode.draft;
  let items = [];
  let limit = pageSize;
  let ready = false;
  let writing = false;
  let reading = false;
  let generation = 0;
  let composing = null;
  let today = localDay();
  const panelID = ctx.itemID === "tasks" ? "" : ctx.itemID;

  function feedback(reason) {
    error.hidden = !reason;
    error.textContent = reason ? String(reason.message || reason) : "";
    if (reason) ctx.toast(error.textContent, "error");
  }

  function updateControls() {
    const draft = current();
    const count = Array.from(text.value).length;
    const original = mode.edit && items.find((item) => item.id === mode.edit.id);
    const conflict = !!mode.edit && original?.revision !== mode.edit.revision;
    const invalid = !ready || writing || !text.value.trim() || count > textLimit || !date.validity.valid;
    $(".nt-conflict").hidden = !conflict;
    action("latest").hidden = !original;
    action("duplicate").disabled = invalid;
    action("save").disabled = invalid || conflict;
    action("refresh").disabled = reading || writing;
    action("draft-pin").setAttribute("aria-pressed", draft.pinned);
    $(".nt-date").classList.toggle("is-empty", !date.value && date.validity.valid);
    action("clear-date").hidden = !date.value && date.validity.valid;
    const counter = $(".nt-count");
    counter.textContent = count >= textLimit - 256 ? `${count} / ${textLimit}` : "";
    counter.classList.toggle("is-over", count > textLimit);
    text.setAttribute("aria-invalid", count > textLimit);
    view.setAttribute("aria-busy", writing || reading);
  }

  // 只在主动切换草稿时写入控件；搜索、刷新和桌面回写都不重建输入节点。
  function showEditor() {
    const draft = current();
    text.value = draft.text;
    text.placeholder = kind === "notes" ? "记下想法…" : "添加待办…";
    date.value = draft.due;
    $(".nt-editing").hidden = !mode.edit;
    $(".nt-editing span").textContent = kind === "notes" ? "便签" : "待办";
    action("cancel").hidden = !mode.edit;
    action("save").querySelector("span").textContent = mode.edit ? "保存" : "添加";
    view.classList.toggle("is-editing", !!mode.edit);
    updateControls();
  }

  function renderList() {
    const tasks = items.filter((item) => item.kind === "tasks");
    const left = tasks.filter((item) => !item.done).length;
    action("notes").querySelector("b").textContent = items.length - tasks.length;
    action("tasks").querySelector("b").textContent = left;
    action("tasks").title = `未完成 ${left}，共 ${tasks.length} 条`;
    const matches = filterNotes(items, kind, mode.filter, mode.query, today);
    const filtered = !!mode.query.trim() || mode.filter !== "all";
    const summary = kind === "tasks" ? `${left} 条未完成 · ${tasks.length - left} 条已完成` : `共 ${matches.length} 条便签`;
    $(".nt-summary span").textContent = !ready ? (reading ? "正在读取…" : "读取失败") :
      filtered ? `找到 ${matches.length} 条` : summary;
    $(".nt-empty").hidden = !ready || !!matches.length;
    $(".nt-empty span").textContent = filtered ? "没有匹配的记录" : kind === "tasks" ? "暂无待办" : "暂无便签";
    action("reset").hidden = !filtered;
    action("more").hidden = matches.length <= limit;
    const focus = document.activeElement;
    const row = focus?.closest("[data-note-id]");
    const index = row && list.contains(row) ? [...list.children].indexOf(row) : -1;
    list.innerHTML = matches.slice(0, limit).map((item) => noteRow(item, today, ctx, item.id === mode.edit?.id)).join("");
    updateControls();
    ctx.icons();
    if (index >= 0) {
      const next = [...list.children].find((el) => el.dataset.noteId === row.dataset.noteId)
        || list.children[Math.min(index, list.children.length - 1)];
      (next?.querySelector(`[data-nt="${focus.dataset.nt}"]`) || search).focus({ preventScroll: true });
    }
  }

  function showMode(next) {
    kind = next;
    mode = modes[kind];
    view.dataset.kind = kind;
    for (const key of Object.keys(modes)) action(key).setAttribute("aria-pressed", key === kind);
    for (const option of filter.options) {
      option.hidden = kind === "notes" && ["open", "done"].includes(option.value);
    }
    search.value = mode.query;
    filter.value = mode.filter;
    limit = pageSize;
    showEditor();
    renderList();
  }

  async function reload() {
    if (signal.aborted || writing || reading) return;
    const token = ++generation;
    const initial = !ready;
    reading = true;
    updateControls();
    try {
      const result = await ctx.api("ListNotes");
      if (signal.aborted || token !== generation) return;
      items = result;
      ready = true;
      feedback(null);
    } catch (reason) {
      if (signal.aborted || token !== generation) return;
      feedback(reason);
    }
    if (signal.aborted || token !== generation) return;
    today = localDay();
    reading = false;
    if (initial && ready && panelID && kind === "notes" && !composing && !mode.draft.text && !mode.query) {
      const target = items.find((item) => item.id === panelID && item.kind === "notes");
      if (target) {
        edit(target);
        text.setSelectionRange(0, 0);
        text.scrollTop = 0;
        return;
      }
      ctx.toast("未找到这条便签", "error");
    }
    renderList();
  }

  async function write(name, args, onSuccess) {
    if (!ready || writing || signal.aborted) return;
    // 已发出的异步读取可能在保存之后才返回。
    generation++;
    reading = false;
    writing = true;
    text.readOnly = date.readOnly = true;
    updateControls();
    try {
      items = await ctx.api(name, ...args);
    } catch (reason) {
      if (signal.aborted) return;
      writing = false;
      text.readOnly = date.readOnly = false;
      renderList();
      feedback(reason);
      return;
    }
    if (signal.aborted) return;
    writing = false;
    text.readOnly = date.readOnly = false;
    feedback(null);
    onSuccess?.();
    renderList();
  }

  async function save(duplicate = false) {
    if (composing || action(duplicate ? "duplicate" : "save").disabled) return;
    const draft = current();
    const data = { ...draft, text: text.value, due: date.value };
    if (duplicate) {
      delete data.id;
      delete data.revision;
      delete data.updatedAt;
      data.done = false;
    }
    await write("SaveNote", [data], () => {
      const editing = !!mode.edit;
      if (editing) mode.edit = null;
      else mode.draft = emptyDraft(kind);
      showEditor();
      if (document.activeElement !== search && document.activeElement !== filter) text.focus();
      ctx.toast(editing && !duplicate ? "已保存" : kind === "tasks" ? "已添加待办" : "已添加便签", "success");
    });
  }

  function edit(item) {
    mode.edit = item ? { ...item } : null;
    showEditor();
    renderList();
    text.focus();
    text.setSelectionRange(text.value.length, text.value.length);
    $(".nt-editor").scrollIntoView({ block: "nearest" });
  }

  async function rowAction(key, item) {
    const active = mode.edit?.id === item.id;
    if (key === "edit") {
      if (active) {
        text.focus();
        return;
      }
      if (mode.edit && !await ctx.dialog({ title: ctx.lang === "en-US" ? "Discard changes?" : "放弃正在编辑的内容？", confirmLabel: ctx.lang === "en-US" ? "Discard" : "放弃", danger: true })) return;
      if (!signal.aborted) edit(item);
    } else if (key === "delete") {
      const en = ctx.lang === "en-US";
      const confirmed = await ctx.dialog({
        title: en ? (kind === "tasks" ? "Delete this task?" : "Delete this note?") : (kind === "tasks" ? "删除这条待办？" : "删除这条便签？"),
        message: Array.from(item.text).slice(0, 100).join("") + (active ? (en ? "\nUnsaved changes will be lost." : "\n未保存的修改也将删除。") : ""),
        confirmLabel: en ? "Delete" : "删除", danger: true, icon: "trash-2",
      });
      if (!confirmed || signal.aborted) return;
      await write("DeleteNote", [item.id, item.revision], () => {
        if (active) {
          mode.edit = null;
          showEditor();
        }
        ctx.toast("已删除", "success");
      });
    } else if (key === "pin" || key === "done") {
      const field = key === "done" ? "done" : "pinned";
      await write("SaveNote", [{ ...item, [field]: !item[field] }], () => {
        if (active && mode.edit.revision === item.revision) {
          const saved = items.find((entry) => entry.id === item.id);
          mode.edit.revision = saved.revision;
          mode.edit[field] = saved[field];
        }
      });
    }
  }

  function applyFilter() {
    mode.query = search.value;
    mode.filter = filter.value;
    limit = pageSize;
    renderList();
  }

  async function handleClick(event) {
    const control = event.target.closest("[data-nt]");
    if (!control) return;
    const key = control.dataset.nt;
    // 复选框以写入结果为准，出错时保持原状态。
    if (key === "done") event.preventDefault();
    if (writing || composing) return;
    const id = control.closest("[data-note-id]")?.dataset.noteId;
    if (id) {
      const item = items.find((entry) => entry.id === id);
      if (item) await rowAction(key, item);
      return;
    }
    switch (key) {
      case "notes":
      case "tasks":
        if (key !== kind) showMode(key);
        break;
      case "draft-pin":
        current().pinned = !current().pinned;
        updateControls();
        break;
      case "clear-date":
        date.value = current().due = "";
        updateControls();
        date.focus();
        break;
      case "cancel": edit(null); break;
      case "latest": edit(items.find((entry) => entry.id === mode.edit.id)); break;
      case "save": await save(); break;
      case "duplicate": await save(true); break;
      case "refresh": await reload(); break;
      case "reset":
        search.value = "";
        filter.value = "all";
        applyFilter();
        search.focus();
        break;
      case "more":
        limit += pageSize;
        renderList();
        break;
    }
  }

  function handleInput(event) {
    if (event.isComposing || composing) return;
    if (event.target === search) {
      if (mode.query !== search.value) applyFilter();
    } else if (event.target === text || event.target === date) {
      current().text = text.value;
      current().due = date.value;
      updateControls();
    }
  }

  function handleKey(event) {
    if (event.isComposing || event.keyCode === 229 || composing) return;
    if (event.target === text && event.key === "Enter" && !event.shiftKey &&
        (event.ctrlKey || event.metaKey || kind === "tasks")) {
      event.preventDefault();
      void save();
    } else if (event.target === text && event.key === "Escape" && mode.edit && !writing) {
      event.preventDefault();
      edit(null);
    } else if (event.ctrlKey && event.key.toLowerCase() === "f") {
      event.preventDefault();
      event.stopPropagation();
      search.focus();
      search.select();
    }
  }

  view.addEventListener("compositionstart", (event) => { composing = event.target; }, { signal });
  view.addEventListener("compositionend", (event) => {
    composing = null;
    handleInput(event);
  }, { signal });
  view.addEventListener("input", handleInput, { signal });
  view.addEventListener("keydown", handleKey, { signal });
  view.addEventListener("click", (event) => {
    handleClick(event).catch((err) => { if (!signal.aborted) feedback(err); });
  }, { signal });
  filter.addEventListener("change", applyFilter, { signal });
  window.addEventListener("focus", reload, { signal });
  const clock = setInterval(() => {
    if (today !== localDay()) {
      today = localDay();
      renderList();
    }
  }, 60000);
  signal.addEventListener("abort", () => clearInterval(clock), { once: true });

  const loaded = reload();
  showMode(kind);
  await loaded;
}
