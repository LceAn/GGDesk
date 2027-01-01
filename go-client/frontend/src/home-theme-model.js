export const BACKGROUNDS = {
  glass: "原生玻璃", dawn: "晨雾", coast: "潮汐", dusk: "暮雪", solid: "纯色", photo: "我的图片",
};
export const FITS = {cover: "填充", contain: "适应", stretch: "拉伸", center: "居中", tile: "平铺"};
export const CORNERS = {system: "系统", square: "直角", small: "小圆角", round: "圆角"};
export const MATERIALS = {liquid: "液态玻璃", frost: "毛玻璃", flat: "实色"};
export const INKS = {auto: "自动", light: "浅色", dark: "深色"};
export const BASES = {none: "无", glass: "玻璃", solid: "实色"};
export const LIMITS = {
  opacity: [0, 100, "%"], blur: [0, 32, "px"], density: [0, 100, "%"],
  frost: [0, 40, "px"], radius: [0, 28, "px"], iconRadius: [0, 32, "px"],
  spacing: [0, 24, "px"], saturation: [0, 160, "%"], tint: [0, 100, "%"], tileWidth: [5, 100, "%"],
  inset: [0, 32, "px"], gleam: [0, 100, "%"],
};

export const ORIGINAL = Object.freeze({
  background: "glass", photo: "", photoInk: "light", photoAccent: "", color: "#e1eaf6", accent: "#1a73e8",
  fit: "cover", position: 4, tileWidth: 25, opacity: 100, blur: 0, saturation: 100, ink: "auto",
  material: "liquid", density: 14, frost: 12, corners: "round", radius: 20,
  inset: 8, gleam: 84,
  base: "none", iconRadius: 14, spacing: 6, shadow: true, tint: 0,
});

// Recipes are a material adjustment, not a background or a replacement theme.
export const GLASS_RECIPES = {
  clear: {label:"清透玻璃", values:{material:"liquid", density:4, frost:4, gleam:44}},
  rich: {label:"饱满毛玻璃", values:{material:"frost", density:24, frost:32, gleam:90}},
  flow: {label:"流光玻璃", values:{material:"liquid", density:0, frost:40, gleam:100}},
};

export function applyGlass(theme, recipe) {
  if (!Object.hasOwn(GLASS_RECIPES,recipe)) return theme;
  return {...theme, ...GLASS_RECIPES[recipe].values};
}

export function glassRecipe(theme) {
  return Object.keys(GLASS_RECIPES).find(id =>
    Object.entries(GLASS_RECIPES[id].values).every(([key,value]) => theme[key] === value)
  ) || "";
}

// Windows owns the acrylic behind the WebView. The same frost slider controls
// diffusion and edge spread here, and the real image blur for wallpaper.
export function glassOptics(theme) {
  if (theme.material === "flat") return {haze:0, spread:0, shine:0};
  const strength = theme.frost / LIMITS.frost[1];
  const frosted = theme.material === "frost";
  return {
    haze: strength * (frosted ? 44 : 17),
    spread: 5 + strength * (frosted ? 31 : 15),
    shine: theme.gleam / 100,
  };
}

const styles = {
  dawn: { opacity: 83, accent: "#2763cc", material: "frost", density: 58, frost: 20, radius: 16, base: "glass", iconRadius: 16 },
  coast: { opacity: 82, accent: "#77ebd8", material: "liquid", density: 46, frost: 22, radius: 22, base: "glass", iconRadius: 20 },
  dusk: { opacity: 95, accent: "#ffc599", material: "frost", density: 54, frost: 26, radius: 12, iconRadius: 12 },
  solid: { color: "#e2f1ea", accent: "#136a51", material: "flat", radius: 8, base: "solid", iconRadius: 10, shadow: false },
  photo: {opacity: 74, material: "frost", density: 54, frost: 22, base: "glass", iconRadius: 16},
};

export function preset(background, current = ORIGINAL) {
  if (!Object.hasOwn(BACKGROUNDS, background)) background = ORIGINAL.background;
  const {photo, photoInk, photoAccent, corners} = current;
  return { ...ORIGINAL, ...styles[background], background, photo, photoInk, photoAccent, corners };
}

export function readTheme(input) {
  if (typeof input === "string") {
    try { input = JSON.parse(input); } catch { input = {}; }
  }
  const next = { ...ORIGINAL };
  if (!input || typeof input !== "object") return next;
  const enums = {background: BACKGROUNDS, fit: FITS, ink: INKS, material: MATERIALS, corners: CORNERS, base: BASES};
  for (const [key, values] of Object.entries(enums)) {
    if (typeof input[key] === "string" && Object.hasOwn(values, input[key])) next[key] = input[key];
  }
  for (const [key, [min, max]] of Object.entries({...LIMITS, position: [0,8]})) {
    if (Number.isFinite(input[key])) next[key] = Math.round(Math.min(max, Math.max(min, input[key])));
  }
  for (const key of ["accent", "color", "photoAccent"]) {
    if (typeof input[key] === "string" && /^#[0-9a-f]{6}$/i.test(input[key])) next[key] = input[key].toLowerCase();
  }
  if (typeof input.photo === "string" && /^[0-9a-f]{32}$/.test(input.photo)) next.photo = input.photo;
  if (input.photoInk === "dark") next.photoInk = "dark";
  if (typeof input.shadow === "boolean") next.shadow = input.shadow;
  return next;
}

export function inkForRGB(r, g, b) {
  const linear = n => n <= 10 ? n / 3294.6 : ((n / 255 + 0.055) / 1.055) ** 2.4;
  // #091425 and white have equal contrast at this relative luminance.
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b) > 0.19447 ? "dark" : "light";
}

export function inkForColor(color) {
  return inkForRGB(...color.slice(1).match(/../g).map(v => parseInt(v, 16)));
}

// 文字偏重上半屏；配色偏重整张图中有色彩、非高光的区域。
export function sampleWallpaper(pixels) {
  if (!pixels.length) return {ink: "light", accent: ORIGINAL.accent};
  let score = 0, weight = 0;
  const sum = [0, 0, 0];
  for (let i = 0; i < pixels.length; i += 4) {
    const r = pixels[i], g = pixels[i + 1], b = pixels[i + 2];
    score += (inkForRGB(r, g, b) === "light" ? 1 : -1) * (i < pixels.length / 2 ? 3 : 1);
    const intensity = Math.max(r, g, b) - Math.min(r, g, b) + 1;
    weight += intensity;
    sum[0] += r * intensity;
    sum[1] += g * intensity;
    sum[2] += b * intensity;
  }
  const ink = score >= 0 ? "light" : "dark";
  const channels = sum.map(v => {
    const channel = v / weight;
    const contrasted = ink === "light" ? 135 + channel * 0.46 : channel * 0.67;
    return Math.round(contrasted).toString(16).padStart(2, "0");
  });
  return { ink, accent: "#" + channels.join("") };
}

export function resolvedInk(theme, dark) {
  if (theme.ink !== "auto") return theme.ink;
  switch (theme.background) {
    case "glass": return dark ? "light" : "dark";
    case "solid": return inkForColor(theme.color);
    case "photo": return theme.photoInk;
    case "dawn": return "dark";
    default: return "light";
  }
}

export function sameTheme(a, b) {
  return Object.keys(ORIGINAL).every(key => a[key] === b[key]);
}
