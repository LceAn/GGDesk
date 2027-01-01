import "./clipboard.css";

const maxText = 256 * 1024;
const translate = ctx => (zh, en) => ctx.lang === "en-US" ? en : zh;

export function clipboardMatches(text, query) {
  const term = query.trim().toLowerCase();
  return !term || text.toLowerCase().includes(term);
}

// No module-level history or persistence. An expired dialog or a late Wails
// response must never populate a later visit, even if the host reuses root.
export function clipboardSession(ctx) {
  const { signal } = ctx;
  const t = translate(ctx);
  const system = { items: [], status: "idle", skipped: 0 };
  const local = { items: [], status: "idle" };
  const confirm = async options => !signal.aborted && (await ctx.dialog(options)) === true && !signal.aborted;
  const discard = () => {
    system.items = [];
    local.items = [];
    system.status = local.status = "idle";
    system.skipped = 0;
  };
  signal.addEventListener("abort", discard, { once: true });

  async function read() {
    if (!await confirm({
      title: t("读取 Windows 剪贴板历史？", "Read Windows clipboard history?"),
      message: t("仅查看 Win + V 已保存的纯文本，可能含敏感信息。退出本页即清除预览，只有手动收藏的内容会留在本机。",
        "Saved Win + V text may contain sensitive information. Previews disappear when you leave. Only manual favorites are saved locally."),
      icon: "history", confirmLabel: t("读取一次", "Read once"),
    }) || signal.aborted) return;
    system.items = [];
    system.skipped = 0;
    system.status = "unavailable";
    const result = await ctx.api("ReadClipboardHistory", true);
    if (signal.aborted) return;
    if (result.status === "ok" && Array.isArray(result.items)) {
      system.items = result.items;
      system.skipped = Number(result.skipped) || 0;
      system.status = "ok";
    } else if (["denied", "disabled", "timeout"].includes(result.status)) {
      system.status = result.status;
    }
  }

  async function current() {
    if (!await confirm({
      title: t("读取当前剪贴板文本？", "Read current clipboard text?"),
      message: t("仅填入编辑框并替换草稿，确认收藏后才会保存到本机。", "This replaces the draft. Nothing is saved until you add it to favorites."),
      icon: "file-text", confirmLabel: t("读取文本", "Read text"),
    }) || signal.aborted) return;
    const text = await ctx.api("ReadClipboardCurrentText", true);
    if (!signal.aborted) return text;
  }

  async function favorites(method, ...args) {
    if (signal.aborted) return;
    if (method === "ListClipboardFavorites") {
      local.items = [];
      local.status = "unavailable";
    }
    const items = await ctx.api(method, ...args);
    if (signal.aborted) return;
    local.items = items;
    local.status = "ok";
  }

  async function clear(source) {
    const saved = source === local;
    const count = source.items.length;
    if (!count && !(saved && source.status === "unavailable")) return;
    if (!await confirm({
      title: saved ? t("清空本地收藏？", "Clear local favorites?") : t("清空本页预览？", "Clear this preview?"),
      message: saved
        ? t(`将永久移除全部本地收藏${count ? `（共 ${count} 条）` : ""}，不影响 Windows 历史。`,
            `Permanently remove all local favorites${count ? ` (${count})` : ""}. Windows history is unchanged.`)
        : t(`仅清除本页全部 ${count} 条预览，不影响 Win + V 或本地收藏。`,
            `Dismiss all ${count} previews. Win + V and local favorites are unchanged.`),
      icon: "trash-2", danger: true, confirmLabel: t("确认清空", "Clear all"),
    }) || signal.aborted) return;
    if (saved) await ctx.api("ClearClipboardFavorites", true);
    if (signal.aborted) return;
    source.items = [];
    source.status = saved ? "ok" : "idle";
    if (!saved) system.skipped = 0;
  }

  async function remove(source, item) {
    if (signal.aborted || !source.items.includes(item)) return;
    if (source === local) return favorites("RemoveClipboardFavorite", item.id);
    system.items = system.items.filter(row => row !== item);
  }

  return {
    system, local, read, current, clear, remove,
    load: () => favorites("ListClipboardFavorites"),
    save: text => favorites("SaveClipboardFavorite", text),
  };
}

export async function mount(root, ctx) {
  const { signal } = ctx;
  if (signal.aborted) return;
  const t = translate(ctx);
  const session = clipboardSession(ctx);
  const { system, local } = session;
  let source = system;
  const icon = name => `<i data-lucide="${name}"></i>`;
  const button = (action, name, label, style = "clip-icon") =>
    `<button type="button" data-clip="${action}" class="${style}" title="${label}" aria-label="${label}">${icon(name)}${style === "clip-icon" ? "" : `<span>${label}</span>`}</button>`;
  const searchLabel = t("搜索文本", "Search text");
  const draftLabel = t("输入或粘贴纯文本", "Type or paste plain text");
  root.innerHTML = `
    <fieldset class="gg-clipboard" aria-label="${t("剪贴板历史", "Clipboard history")}">
      <div class="clip-head">
        <div class="clip-sources" role="group" aria-label="${t("来源", "Source")}">
          ${button("system", "history", "Win + V", "clip-source")}
          ${button("local", "pin", t("本地收藏", "Local favorites"), "clip-source")}
        </div>
        ${button("add", "plus", t("添加文本", "Add text"), "ghost")}
      </div>
      <div class="clip-editor" hidden>
        <textarea rows="4" spellcheck="false" autocomplete="off" autocorrect="off" autocapitalize="off"
          aria-label="${draftLabel}" placeholder="${draftLabel}"></textarea>
        <div class="clip-actions">
          ${button("current", "file-text", t("读取当前文本", "Read current text"), "clip-link")}
          ${button("cancel", "x", t("放弃草稿", "Discard draft"))}
          ${button("save", "pin", t("收藏到本地", "Save locally"), "primary")}
        </div>
      </div>
      <div class="clip-tools">
        <label>${icon("search")}<input type="search" aria-label="${searchLabel}" placeholder="${searchLabel}"
          spellcheck="false" autocomplete="off" autocorrect="off" autocapitalize="off"></label>
        ${button("reload", "refresh-cw", t("刷新", "Refresh"))}
        ${button("settings", "settings", t("Windows 剪贴板设置", "Windows clipboard settings"))}
        ${button("clear", "trash-2", t("清空", "Clear"))}
      </div>
      <div class="clip-meta" role="status"></div>
      <div class="clip-empty">
        <p></p>
        ${button("read", "history", t("读取系统历史", "Read Windows history"), "primary")}
        ${button("open-settings", "external-link", t("打开剪贴板设置", "Open clipboard settings"), "ghost")}
      </div>
      <ul class="clip-rows"></ul>
    </fieldset>`;

  const page = root.firstElementChild;
  const find = selector => page.querySelector(selector);
  const control = action => find(`[data-clip="${action}"]`);
  const search = find("input");
  const editor = find(".clip-editor");
  const draft = find("textarea");
  const rows = find(".clip-rows");
  const meta = find(".clip-meta");
  const empty = find(".clip-empty");
  const stamp = new Intl.DateTimeFormat(ctx.lang, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  // A textarea normalizes CRLF to LF. Preserve the original until the first edit.
  let originalDraft = null;

  function filter() {
    let count = 0;
    source.items.forEach((entry, i) => {
      const match = clipboardMatches(entry.text, search.value);
      rows.children[i].hidden = !match;
      if (match) count++;
    });
    const total = source.items.length;
    const size = count === total ? total : `${count}/${total}`;
    const info = source === system
      ? t("系统预览 · 退出即清除", "Windows preview · Cleared on exit")
      : t("本机加密保存", "Encrypted locally");
    const skipped = source.skipped ? t(` · 已跳过 ${source.skipped} 条`, ` · ${source.skipped} skipped`) : "";
    meta.textContent = source.status === "ok" ? `${info} · ${size}${skipped}` : info;
    empty.hidden = count > 0;
    if (total && !count) empty.querySelector("p").textContent = t("没有匹配的文本", "No matching text");
  }

  function render() {
    const saved = source === local;
    const ready = source.status === "ok";
    const total = source.items.length;
    control("system").setAttribute("aria-pressed", String(!saved));
    control("local").setAttribute("aria-pressed", String(saved));
    control("settings").hidden = saved;
    control("reload").hidden = !saved && !ready;
    control("reload").title = saved ? t("刷新本地收藏", "Refresh favorites") : t("重新读取系统历史", "Read Windows history again");
    control("reload").setAttribute("aria-label", control("reload").title);
    control("clear").hidden = !total && !(saved && !ready);
    control("clear").title = saved ? t("清空本地收藏", "Clear local favorites") : t("清空本页预览", "Clear preview");
    control("clear").setAttribute("aria-label", control("clear").title);
    search.disabled = !total;
    const messages = {
      idle: t("尚未读取 Windows 剪贴板历史", "Windows history has not been read"),
      denied: t("Windows 拒绝访问剪贴板历史", "Windows denied access to clipboard history"),
      disabled: t("Windows 剪贴板历史记录未开启", "Windows clipboard history is off"),
      unavailable: saved ? t("本地收藏读取失败", "Could not load local favorites") :
        t("系统历史不可用，仍可手动添加文本", "Windows history is unavailable. You can still add text manually."),
      timeout: t("读取系统历史超时", "Reading Windows history timed out"),
      ok: saved ? t("还没有本地收藏", "No local favorites") : t("没有可显示的纯文本", "No plain text to show"),
    };
    empty.querySelector("p").textContent = messages[source.status];
    control("read").hidden = saved || ready;
    control("open-settings").hidden = saved || !["denied", "disabled", "unavailable"].includes(source.status);
    const removeLabel = saved ? t("移除本地收藏", "Remove favorite") : t("从本页预览移除", "Dismiss from preview");
    rows.innerHTML = source.items.map(({ timeMs }, i) => `
      <li data-index="${i}">
        <div class="clip-row-head">
          <time>${timeMs > 0 && timeMs <= 8640000000000000 ? stamp.format(timeMs) : ""}</time>
          ${button("expand", "chevron-down", t("展开文本", "Expand text"))}
          ${!saved ? button("favorite", "pin", t("收藏到本地", "Save locally")) : ""}
          ${button("copy", "copy", t("复制", "Copy"))}
          ${button("remove", saved ? "trash-2" : "x", removeLabel)}
        </div>
        <div class="clip-text" dir="auto"></div>
      </li>`).join("");
    source.items.forEach((entry, i) => {
      const row = rows.children[i];
      row.querySelector(".clip-text").textContent = entry.text;
      row.querySelector("[data-clip=expand]").setAttribute("aria-expanded", "false");
    });
    filter();
    ctx.icons();
  }

  function showEditor(open) {
    editor.hidden = !open;
    control("add").setAttribute("aria-expanded", String(open));
    if (open) draft.focus();
    else {
      originalDraft = null;
      draft.value = "";
    }
  }

  async function act(action, target) {
    const row = target.closest("li[data-index]");
    const item = row && source.items[Number(row.dataset.index)];
    switch (action) {
      case "add": showEditor(true); return;
      case "cancel": showEditor(false); return;
      case "expand": {
        const expanded = row.classList.toggle("is-open");
        target.setAttribute("aria-expanded", String(expanded));
        target.title = expanded ? t("收起文本", "Collapse text") : t("展开文本", "Expand text");
        target.setAttribute("aria-label", target.title);
        return;
      }
    }
    page.disabled = true;
    page.setAttribute("aria-busy", "true");
    const previousMeta = meta.textContent;
    meta.textContent = t("处理中…", "Working…");
    try {
      switch (action) {
        case "system":
        case "local":
          if ((action === "system") === (source === system)) return;
          source = action === "system" ? system : local;
          search.value = "";
          if (source === local) await session.load();
          break;
        case "read":
        case "reload":
          if (source === system) await session.read();
          else await session.load();
          break;
        case "current": {
          const text = await session.current();
          if (!signal.aborted && text !== undefined) {
            originalDraft = text;
            draft.value = text;
          }
          return;
        }
        case "settings":
        case "open-settings":
          await ctx.native(() => !signal.aborted && ctx.api("OpenClipboardSettings"));
          return;
        case "copy":
          if (await ctx.copy(item.text) === false) throw new Error();
          if (!signal.aborted) ctx.toast(t("已复制", "Copied"), "success");
          return;
        case "favorite":
        case "save": {
          const text = item ? item.text : (originalDraft ?? draft.value);
          if (!text.trim() || text.includes("\0") || new TextEncoder().encode(text).length > maxText) {
            ctx.toast(t("请输入有效纯文本，单条不超过 256 KiB", "Enter plain text up to 256 KiB"), "error");
            return;
          }
          await session.save(text);
          if (signal.aborted) return;
          if (!item) {
            source = local;
            showEditor(false);
            search.value = "";
          }
          ctx.toast(t("已收藏到本地", "Saved locally"), "success");
          break;
        }
        case "remove": await session.remove(source, item); break;
        case "clear": await session.clear(source); break;
      }
    } catch (error) {
      if (signal.aborted) return;
      const message = action === "current" ? t("未读到可用的纯文本，请手动粘贴", "No usable text. Paste manually.") :
        String(error?.message ?? error).includes("本地收藏已满") ? t("本地收藏已满，请先移除部分内容", "Favorites are full. Remove an item first.") :
        t("操作失败，请重试", "Operation failed. Try again.");
      ctx.toast(message, "error");
    } finally {
      if (!signal.aborted) {
        page.disabled = false;
        page.setAttribute("aria-busy", "false");
        meta.textContent = previousMeta;
        if (!["copy", "current", "settings", "open-settings"].includes(action)) render();
      }
    }
  }

  signal.addEventListener("abort", () => {
    originalDraft = null;
    search.value = draft.value = "";
    rows.replaceChildren();
    page.remove();
  }, { once: true });
  page.addEventListener("click", event => {
    const target = event.target.closest("button[data-clip]");
    if (!target || page.disabled || signal.aborted) return;
    event.stopPropagation();
    void act(target.dataset.clip, target);
  }, { signal });
  search.addEventListener("input", filter, { signal });
  draft.addEventListener("input", () => { originalDraft = null; }, { signal });
  showEditor(false);
  render();
}
