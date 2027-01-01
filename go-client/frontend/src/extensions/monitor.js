import "./monitor.css";

export async function mount(root,ctx) {
  const {signal} = ctx;
  const en = ctx.lang === "en-US";
  const mem = en ? "Physical memory" : "物理内存";
  const uptime = en ? "Uptime" : "运行时长";
  root.innerHTML = `<section class="metrics-live" translate="no">
    <div><span>CPU</span><strong>...</strong><progress max="100" aria-label="CPU"></progress></div>
    <div><span>${mem}</span><strong>...</strong><progress max="100" aria-label="${mem}"></progress><small></small></div>
    <div><span>${uptime}</span><strong>...</strong></div>
  </section>
  <p class="plugin-error" hidden></p><div data-tool-desktop></div>`;
  const values = root.querySelectorAll("strong");
  const bars = root.querySelectorAll("progress");
  const problem = root.querySelector(".plugin-error");
  let timer,reading = false;
  async function update() {
    clearTimeout(timer);
    if (reading || signal.aborted || document.hidden) return;
    reading = true;
    try {
      const data = await ctx.api("GetSystemMetrics");
      if (signal.aborted) return;
      for (const [i,level] of [data.cpu,data.memory].entries()) {
        values[i].textContent = level < 0 ? "..." : level+"%";
        bars[i].value = Math.max(0,level);
      }
      root.querySelector("small").textContent = !data.totalMB ? "" :
        `${(data.usedMB/1024).toFixed(1)} / ${(data.totalMB/1024).toFixed(1)} GB`;
      const min = data.minutes;
      values[2].textContent = min<0 ? "..." : `${Math.floor(min/60)}h ${String(min%60).padStart(2,"0")}m`;
      problem.hidden = true;
    } catch (error) {
      if (!signal.aborted) { problem.textContent = ctx.error(error); problem.hidden = false; }
    } finally {
      reading = false;
      if (!signal.aborted && !document.hidden) timer = setTimeout(update,2000);
    }
  }
  document.addEventListener("visibilitychange",update,{signal});
  signal.addEventListener("abort",()=>clearTimeout(timer),{once:true});
  await update();
}
