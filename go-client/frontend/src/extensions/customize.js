import "./library.css";

export async function mount(root,ctx) {
  const {esc,signal} = ctx;
  const t = (zh,english) => ctx.lang === "en-US" ? english : zh;
  const items = await ctx.api("ListShortcuts",{category:"",query:"",sortBy:"name"}) || [];
  if (signal.aborted) return;
  let selected = items.find(i => i.id === Number(ctx.itemID)) || items[0];
  let revision = 0;
  const label = t("查找快捷方式","Find shortcuts");
  const title = t("显示来源标记","Show source badges");
  root.innerHTML = `<section class="shortcut-style">
    <label class="style-badge-option">
      <span class="ext-switch"><input type="checkbox" role="switch" id="sourceBadges" ${ctx.getSetting("launcher_source_badge") === "true" ? "checked" : ""}><span></span></span>
      <span>${title}</span>
    </label>
    <div class="styler">
      <aside>
        <label class="ext-find"><i data-lucide="search"></i><input type="search" autocomplete="off" placeholder="${label}" aria-label="${label}"></label>
        <div class="style-list" aria-label="${label}"></div>
      </aside>
      <section class="style-inspector"></section>
    </div>
  </section>`;
  const list = root.querySelector(".style-list");
  const search = root.querySelector('[type="search"]');
  const panel = root.querySelector(".style-inspector");
  const badge = root.querySelector("#sourceBadges");
  let busy = false;

  function paintList() {
    const filter = search.value.trim().toLowerCase().split(/\s+/);
    const shown = items.filter(i => {
      const haystack = [i.name,i.aliases,i.category,i.exePath,i.lnkPath].join(" ").toLowerCase();
      return filter.every(word => haystack.includes(word));
    });
    list.innerHTML = shown.map(item => {
      const style = ctx.shortcutStyle(item.id);
      return `<button type="button" data-key="${item.id}" title="${esc(item.name)}" aria-pressed="${item === selected}">
        <span translate="no">${esc(item.name)}</span>${style?.hasIcon || style?.directory ? '<i data-lucide="pencil"></i>' : ""}
      </button>`;
    }).join("") || `<p class="ext-muted">${t("没有匹配项","No matches")}</p>`;
    ctx.icons();
  }

  async function inspect(item) {
    const request = ++revision;
    if (!item) {
      panel.innerHTML = `<p class="ext-muted">${t("暂无快捷方式","No shortcuts yet")}</p>`;
      return;
    }
    selected = item;
    const style = ctx.shortcutStyle(item.id);
    const target = item.exePath || item.lnkPath || "";
    const program = !["uwp","system","url","folder"].includes(item.sourceType) && /\.(lnk|exe)$/i.test(target);
    const choose = t("选择图标","Choose icon");
    const reset = t("恢复原图标","Reset icon");
    const directory = t("选择工作目录","Choose working folder");
    const clear = t("恢复默认目录","Use default folder");
    panel.innerHTML = `<div class="style-object" translate="no">
        <div class="style-sample">${esc(Array.from(item.name)[0] || "?")}</div>
        <h2>${esc(item.name)}</h2>
        <span title="${esc(target)}">${esc(target)}</span>
      </div>
      <div class="style-actions">
        <button class="primary compact" data-style-action="icon"><i data-lucide="image-plus"></i>${choose}</button>
        <button class="ghost compact" data-style-action="reset" ${style?.hasIcon ? "" : "disabled"}><i data-lucide="rotate-ccw"></i>${reset}</button>
      </div>
      ${program || style?.directory ? `<div class="style-folder">
        <strong>${t("工作目录","Working folder")}</strong>
        <div><span translate="no" title="${esc(style?.directory || "")}">${esc(style?.directory || t("跟随程序默认设置","Application default"))}</span>
        <button class="plugin-icon" data-style-action="folder" title="${directory}" aria-label="${directory}"><i data-lucide="folder-open"></i></button>
        <button class="plugin-icon" data-style-action="clear" title="${clear}" aria-label="${clear}" ${style?.directory ? "" : "disabled"}><i data-lucide="rotate-ccw"></i></button></div>
      </div>` : ""}`;
    ctx.icons();
    const data = await ctx.shortcutIcon(item);
    if (data && request === revision && !signal.aborted) {
      const image = document.createElement("img");
      image.alt = "";
      image.src = data;
      panel.querySelector(".style-sample").replaceChildren(image);
    }
  }
  async function run(action) {
    if (!selected || busy) return;
    busy = true;
    panel.inert = true;
    const {id} = selected;
    try {
      if (action === "icon") {
        if (!await ctx.native(() => ctx.api("ChooseShortcutIcon",id))) return;
      } else if (action === "reset") {
        await ctx.api("ResetShortcutIcon",id);
      } else if (action === "folder") {
        const dir = await ctx.pickDirectory();
        if (!dir || signal.aborted) return;
        await ctx.api("SetShortcutDirectory",id,dir);
      } else if (action === "clear") {
        await ctx.api("SetShortcutDirectory",id,"");
      } else return;
      await ctx.updateStyle();
      if (signal.aborted) return;
      paintList();
      await inspect(selected);
      ctx.toast(t("快捷方式已更新","Shortcut updated"));
    } finally {
      panel.inert = false;
      busy = false;
    }
  }
  const failure = err => ctx.toast(ctx.error(err),"error");
  badge.addEventListener("change",async () => {
    badge.disabled = true;
    try { await ctx.saveSetting("launcher_source_badge", String(badge.checked)); }
    catch (err) { badge.checked = !badge.checked; failure(err); }
    finally { badge.disabled = false; }
  },{signal});
  search.addEventListener("input",paintList,{signal});
  list.addEventListener("click",event => {
    const button = event.target.closest("[data-key]");
    if (!button || busy) return;
    for (const node of list.children) node.setAttribute("aria-pressed",node === button);
    inspect(items.find(item=>item.id === Number(button.dataset.key))).catch(failure);
  },{signal});
  panel.addEventListener("click",event => {
    const action = event.target.closest("button")?.dataset.styleAction;
    if (action) run(action).catch(failure);
  },{signal});
  paintList();
  list.querySelector('[aria-pressed="true"]')?.scrollIntoView({block:"nearest"});
  await inspect(selected);
}
