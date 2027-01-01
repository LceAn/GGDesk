import "./library.css";

export async function mount(root, ctx) {
  const {esc, signal} = ctx;
  const taskbar = ctx.id === "ggdesk.taskbar";
  const t = (zh,en) => ctx.lang === "en-US" ? en : zh;
  const items = (await ctx.api("ListShortcuts",{category:"",query:"",sortBy:"name"}) || []).filter(item => {
    if (["url","system","desktop_shell"].includes(item.sourceType)) return false;
    return taskbar || (!["folder","uwp"].includes(item.sourceType) && /\.(exe|lnk)$/i.test(item.exePath || item.lnkPath));
  });
  if (signal.aborted) return;
  const label = t("查找快捷方式","Find shortcuts");
  root.innerHTML = `<div class="styler shortcut-picker" translate="no">
    <aside>
      <label class="ext-find"><i data-lucide="search"></i><input type="search" autocomplete="off" placeholder="${label}" aria-label="${label}"></label>
      <div class="style-list" aria-label="${label}"></div>
    </aside>
    <section class="style-inspector"></section>
  </div>`;
  const list = root.querySelector(".style-list");
  const search = root.querySelector("input");
  const detail = root.querySelector(".style-inspector");
  let active, revision = 0, busy = false;

  async function inspect(item) {
    const key = ++revision;
    const current = () => !signal.aborted && revision === key;
    active?.setAttribute("aria-pressed","false");
    active = item && list.querySelector(`[data-key="${Number(item.id)}"]`);
    active?.setAttribute("aria-pressed","true");
    if (!item) {
      detail.innerHTML = `<p class="ext-muted">${items.length ? t("没有匹配项","No matches") : t("没有可用的快捷方式","No eligible shortcuts")}</p>`;
      return;
    }
    const target = esc(item.exePath || item.lnkPath || "");
    detail.innerHTML = `<div class="style-object">
      <div class="style-sample">${esc(Array.from(item.name)[0] || "?")}</div>
      <h2>${esc(item.name)}</h2>
      <span title="${target}">${target}</span>
      <p role="status" class="ext-muted"></p>
      <button class="primary compact" type="button" disabled hidden></button>
    </div>`;
    const action = detail.querySelector("button");
    const status = detail.querySelector("p");
    ctx.shortcutIcon(item).then(url => {
      if (!current() || !url) return;
      const icon = new Image();
      icon.alt = "";
      icon.onload = () => { if (current()) detail.querySelector(".style-sample").replaceChildren(icon); };
      icon.src = url;
    }).catch(() => {});
    let pin;
    try {
      if (taskbar) {
        status.textContent = t("正在读取任务栏…","Checking taskbar…");
        pin = await ctx.api("GetTaskbarPinState",Number(item.id));
        if (!current()) return;
        status.textContent = pin.canPin ? "" : pin.reason || t("此项不支持固定","Unavailable for this shortcut");
        if (!pin.canPin) return;
      }
    } catch (error) {
      if (current()) status.textContent = ctx.error(error);
      return;
    }
    const caption = !taskbar ? t("以其他用户身份运行","Run as another user")
      : pin.pinned ? t("从任务栏取消固定","Unpin from taskbar") : t("固定到任务栏","Pin to taskbar");
    action.innerHTML = `<i data-lucide="${taskbar ? "panel-bottom" : "user-round-cog"}"></i>${caption}`;
    action.hidden = action.disabled = false;
    ctx.icons();
    action.addEventListener("click",async () => {
      if (!current() || busy) return;
      busy = true;
      root.inert = action.disabled = true;
      try {
        if (taskbar) {
          const after = await ctx.api("SetTaskbarPinned",Number(item.id),!pin.pinned);
          ctx.toast(after.pinned ? t("已固定到任务栏","Pinned to taskbar") : t("已取消固定","Unpinned"));
          if (current()) await inspect(item);
        } else await ctx.runAs(item);
      } catch (error) {
        if (current()) ctx.toast(ctx.error(error),"error");
      } finally {
        busy = root.inert = action.disabled = false;
      }
    });
  }
  function filter() {
    const terms = search.value.trim().toLowerCase().split(/\s+/);
    const shown = items.filter(item => {
      const haystack = [item.name,item.category,item.aliases,item.exePath,item.lnkPath].join(" ").toLowerCase();
      return terms.every(term => haystack.includes(term));
    });
    list.innerHTML = shown.map(item => `<button type="button" data-key="${Number(item.id)}" aria-pressed="false" title="${esc(item.name)}"><span>${esc(item.name)}</span></button>`).join("");
    list.scrollTop = 0;
    inspect(shown[0]);
  }
  list.addEventListener("click",event => {
    const key = event.target.closest("[data-key]")?.dataset.key;
    if (key) inspect(items.find(item=>String(item.id) === key));
  });
  search.addEventListener("input",filter);
  filter();
}
