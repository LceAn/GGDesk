import "./library.css";

export async function mount(root,ctx) {
  const { esc, signal, controls } = ctx;
  const en = ctx.lang === "en-US";
  const t = (zh,english) => en ? english : zh;
  const nf = new Intl.NumberFormat(ctx.lang);
  let report;
  let tab = "applications";
  const sortLabel = t("启动页排序","Launcher order");
  const sorts = [
    ["name",t("名称","Name")],["count",t("热度","Frequency")],["recent",t("最近使用","Recent")],["smart",t("智能排序","Smart")],
    ["added",t("添加时间","Date added")],["custom",t("手动排序","Manual")],
  ];
  const refresh = t("刷新统计","Refresh usage");
  controls.innerHTML = `<button class="plugin-icon" title="${refresh}" aria-label="${refresh}"><i data-lucide="refresh-cw"></i></button>`;
  root.innerHTML = `<section class="usage-view">
    <div class="usage-totals"></div>
    <div class="usage-selector">
      <div role="group" aria-label="${t("排行","Ranking")}">
        <button data-rank="applications">${t("应用","Apps")}</button>
        <button data-rank="categories">${t("分类","Categories")}</button>
      </div>
      <label>${sortLabel}<select id="usageOrder">
        ${sorts.map(([key,label]) => `<option value="${key}">${label}</option>`).join("")}
      </select></label>
    </div>
    <ol class="usage-list"></ol>
  </section>`;
  const select = root.querySelector("select");
  const list = root.querySelector("ol");
  const refreshBtn = controls.querySelector("button");
  select.value = ctx.getSetting("launcher_sort_by") || "name";
  select.addEventListener("change",async () => {
    select.disabled = true;
    try {
      await ctx.saveSetting("launcher_sort_by", select.value);
      ctx.toast(t("启动页排序已更新","Launcher order saved"));
    } catch (err) {
      select.value = ctx.getSetting("launcher_sort_by") || "name";
      ctx.toast(ctx.error(err),"error");
    } finally { select.disabled = false; }
  }, {signal});
  function paint() {
    if (!report) return;
    for (const button of root.querySelectorAll("button[data-rank]")) {
      button.setAttribute("aria-pressed",button.dataset.rank === tab);
    }
    const rows = report[tab] || [];
    list.innerHTML = rows.length ? rows.map((item,i) => {
      const width = Math.max(1,100 * item.count / rows[0].count);
      return `<li>
        <span class="usage-number">${i+1}</span>
        <div>
          <div class="usage-caption"><strong title="${esc(item.name)}" translate="no">${esc(item.name)}</strong>
            ${item.category ? `<small translate="no">${esc(item.category)}</small>` : ""}
            ${item.last ? `<time title="${esc(item.last)}">${esc(item.last.slice(0,10))}</time>` : ""}
          </div>
          <div class="usage-meter"><i style="width:${width}%"></i></div>
        </div>
        <b>${nf.format(item.count)}</b>
      </li>`;
    }).join("") : `<li class="ext-muted">${t("暂无启动记录","No launches yet")}</li>`;
  }
  async function load() {
    refreshBtn.disabled = true;
    try {
      report = await ctx.api("UsageSummary");
      if (signal.aborted) return;
      const stats = [[t("累计启动","Total launches"),report.launches],[t("用过的应用","Apps used"),report.used],[t("近 7 天使用","Used in 7 days"),report.week],[t("全部快捷方式","All shortcuts"),report.total]];
      root.querySelector(".usage-totals").innerHTML = stats.map(([label,n]) => `<div><span>${label}</span><strong>${nf.format(n)}</strong></div>`).join("");
      paint();
    } finally { refreshBtn.disabled = false; }
  }
  root.addEventListener("click",event => {
    const button = event.target.closest("[data-rank]");
    if (button) {
      tab = button.dataset.rank;
      paint();
    }
  },{signal});
  refreshBtn.addEventListener("click",() => load().catch(error=>ctx.toast(ctx.error(error),"error")),{signal});
  await load();
}
