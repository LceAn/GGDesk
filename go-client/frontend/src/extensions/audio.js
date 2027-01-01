import "./audio.css";

const labels = {
  "zh-CN": {
    device: "默认播放设备", volume: "音量", refresh: "刷新音量",
    mute: "静音", unmute: "解除静音", down: "音量降低 5%", up: "音量提高 5%",
    unavailable: "音量状态不可用",
  },
  "en-US": {
    device: "Default output", volume: "Volume", refresh: "Refresh volume",
    mute: "Mute", unmute: "Unmute", down: "Decrease volume by 5%", up: "Increase volume by 5%",
    unavailable: "Volume unavailable",
  },
};

const read = "GetAudioState";
const set = "SetAudioVolume";
const adjust = "AdjustAudioVolume";
const toggle = "ToggleAudioMute";

function preview(state, pending) {
  let { volume, muted } = state;
  for (const { name, args } of pending) {
    if (name === set) volume = args[0];
    if (name === adjust) volume = Math.max(0, Math.min(100, volume + args[0]));
    if (name === toggle) muted = !muted;
  }
  return { volume, muted };
}

export async function mount(root, ctx) {
  const { signal } = ctx;
  if (signal.aborted) return;
  const t = labels[ctx.lang] ?? labels["zh-CN"];
  const doc = root.ownerDocument;
  const button = (key, icon, text = "") => `
    <button type="button" class="ghost compact" data-audio="${key}" title="${t[key]}" aria-label="${t[key]}">
      <i data-lucide="${icon}"></i>${text ? `<span>${text}</span>` : ""}
    </button>`;
  root.innerHTML = `
    <section class="ext-audio" aria-label="${t.volume}">
      <div class="ext-audio-heading">
        <strong>${t.device}</strong>
        ${button("refresh", "refresh-cw")}
      </div>
      <div class="ext-audio-controls">
        ${button("mute", "speaker", t.mute)}
        <div class="ext-audio-level">
          ${button("down", "minus")}
          <input type="range" min="0" max="100" step="1" value="0" aria-label="${t.volume}">
          ${button("up", "plus")}
        </div>
        <output aria-live="off">--</output>
      </div>
      <p role="status" hidden></p>
    </section>`;
  ctx.icons();

  const find = selector => root.querySelector(selector);
  const slider = find("input");
  const output = find("output");
  const status = find('[role="status"]');
  const mute = find('[data-audio="mute"]');
  const muteText = mute.querySelector("span");
  const down = find('[data-audio="down"]');
  const up = find('[data-audio="up"]');
  const refresh = find('[data-audio="refresh"]');
  const pending = [];
  let confirmed = null;

  function paint() {
    const next = confirmed && preview(confirmed, pending);
    refresh.disabled = pending.length > 0;
    slider.disabled = mute.disabled = !next;
    down.disabled = !next || next.volume === 0;
    up.disabled = !next || next.volume === 100;
    const percent = next ? `${next.volume}%` : "--";
    output.textContent = percent;
    slider.value = String(next?.volume ?? 0);
    slider.setAttribute("aria-valuetext", next ? percent : t.unavailable);
    slider.style.setProperty("--progress", next ? percent : "0%");
    const action = next?.muted ? t.unmute : t.mute;
    mute.title = muteText.textContent = action;
    mute.setAttribute("aria-label", action);
    mute.classList.toggle("is-muted", Boolean(next?.muted));
  }

  // 队首是唯一在途请求；只合并其后的相邻绝对音量，不能跨过加减或静音操作。
  async function enqueue(name, ...args) {
    if (signal.aborted || (name === read && pending.length)) return;
    if (name !== read && !confirmed) return;
    if (name === set && pending.length > 1 && pending.at(-1).name === set) {
      pending.pop();
    }
    pending.push({ name, args });
    paint();
    if (pending.length > 1) return;
    while (pending.length) {
      const item = pending[0];
      try {
        const state = await ctx.api(item.name, ...item.args);
        if (signal.aborted) return;
        if (!Number.isInteger(state?.volume) || state.volume < 0 || state.volume > 100 || typeof state.muted !== "boolean") {
          throw new Error(t.unavailable);
        }
        confirmed = state;
        pending.shift();
        status.hidden = true;
      } catch (error) {
        if (signal.aborted) return;
        // 输出设备可能已断开；不要向自动切换后的另一台设备重放旧动作。
        confirmed = null;
        pending.length = 0;
        status.textContent = String(error?.message || error || t.unavailable);
        status.hidden = false;
      }
      paint();
    }
  }

  const sync = () => { if (!doc.hidden) return enqueue(read); };
  slider.addEventListener("input", () => enqueue(set, Number(slider.value)), { signal });
  down.addEventListener("click", () => enqueue(adjust, -5), { signal });
  up.addEventListener("click", () => enqueue(adjust, 5), { signal });
  mute.addEventListener("click", () => enqueue(toggle), { signal });
  refresh.addEventListener("click", sync, { signal });
  doc.addEventListener("visibilitychange", sync, { signal });
  doc.defaultView.addEventListener("focus", sync, { signal });
  const timer = doc.defaultView.setInterval(sync, 1500);
  signal.addEventListener("abort", () => {
    doc.defaultView.clearInterval(timer);
    pending.length = 0;
  }, { once: true });
  paint();
  await sync();
}
