// 搜索框里的计算器：四则运算、括号、乘方、百分号和几个常用函数，够日常算账用。
// 只做纯文本解析，不 eval：搜索框里输入的任何内容都不能当成代码执行。

const FUNCTIONS = {
  sqrt: Math.sqrt,
  abs: Math.abs,
  round: Math.round,
  floor: Math.floor,
  ceil: Math.ceil,
  sin: Math.sin,
  cos: Math.cos,
  tan: Math.tan,
  ln: Math.log,
  log: Math.log10,
  exp: Math.exp,
};

const CONSTANTS = { pi: Math.PI, e: Math.E };

// 每个运算结果都带一个 isPercent：百分号紧跟加减号时相对左边的数（100+10% = 110），
// 别的场合一律当成一个小数（100*10% = 10）。
function value(number, isPercent = false) {
  return { number, isPercent };
}

// 单个字符的运算符 / 括号。全角和中文排版的减号、乘除号也认；x 当乘号（2x3）。
const OPERATORS = {
  "+": "+", "-": "-", "−": "-", "–": "-", "—": "-",
  "*": "*", "×": "*", "x": "*", "X": "*",
  "/": "/", "÷": "/",
  "^": "^", "%": "%", "(": "(", ")": ")",
};

function tokenize(text) {
  const tokens = [];
  let at = 0;
  while (at < text.length) {
    const ch = text[at];
    if (/\s/.test(ch)) {
      at += 1;
      continue;
    }
    const rest = text.slice(at);
    const number = /^(?:\d+(?:\.\d*)?|\.\d+)/.exec(rest);
    if (number) {
      tokens.push({ kind: "number", text: number[0] });
      at += number[0].length;
      continue;
    }
    const word = /^[A-Za-z]+/.exec(rest);
    if (word) {
      const name = word[0].toLowerCase();
      // 单独一个 x 夹在数字之间是乘号，别的时候是未知单词（后面会报错）。
      if (name.length === 1 && name in OPERATORS && tokens.length && tokens[tokens.length - 1].kind === "number") {
        tokens.push({ kind: "op", text: OPERATORS[name], raw: name });
      } else {
        tokens.push({ kind: "word", raw: name });
      }
      at += word[0].length;
      continue;
    }
    if (!(ch in OPERATORS)) return null;
    tokens.push({ kind: "op", text: OPERATORS[ch], raw: ch });
    at += 1;
  }
  return tokens.length ? tokens : null;
}

// recursive descent：expr → term → unary → power → postfix → primary
function parse(tokens) {
  let at = 0;
  const peek = () => tokens[at];
  const take = () => tokens[at++];

  function primary() {
    const token = take();
    if (!token) throw new Error("unexpected end");
    if (token.kind === "number") return value(Number(token.text));
    if (token.kind === "op" && token.text === "(") {
      const inner = expr();
      if (take()?.text !== ")") throw new Error("missing )");
      return inner;
    }
    const name = token.raw;
    if (name in CONSTANTS) return value(CONSTANTS[name]);
    if (name in FUNCTIONS) {
      if (take()?.text !== "(") throw new Error("missing (");
      const inner = expr();
      if (take()?.text !== ")") throw new Error("missing )");
      return value(FUNCTIONS[name](inner.number));
    }
    throw new Error("unknown word");
  }

  function postfix() {
    let result = primary();
    while (peek()?.text === "%") {
      take();
      result = value(result.number / 100, true);
    }
    return result;
  }

  function power() {
    const base = postfix();
    if (peek()?.text === "^") {
      take();
      return value(Math.pow(base.number, unary().number));
    }
    return base;
  }

  function unary() {
    if (peek()?.text === "-") {
      take();
      return value(-unary().number);
    }
    if (peek()?.text === "+") {
      take();
      return unary();
    }
    return power();
  }

  function term() {
    let left = unary();
    while (peek() && (peek().text === "*" || peek().text === "/")) {
      const op = take().text;
      const right = unary();
      if (op === "/" && right.number === 0) throw new Error("divide by zero");
      left = value(op === "*" ? left.number * right.number : left.number / right.number);
    }
    return left;
  }

  function expr() {
    let left = term();
    while (peek() && (peek().text === "+" || peek().text === "-")) {
      const op = take().text;
      const right = term();
      left = value(right.isPercent
        ? left.number * (1 + (op === "+" ? right.number : -right.number))
        : (op === "+" ? left.number + right.number : left.number - right.number));
    }
    return left;
  }

  const result = expr();
  if (at !== tokens.length) throw new Error("trailing input");
  return result;
}

// 这些长得像算式，但没人是在算数：日期 / 版本号 / 电话号码。
const NOT_ARITHMETIC = [
  /^\d{4}[-/.]\d{1,2}([-/.]\d{1,2})?$/, // 2023-01-15、2024/06
  /^\d+\.\d+\.\d+$/, // 版本号 1.2.3
  /^\d{3,}([- ]\d{3,})+$/, // 电话号码 138-0000-0000
];

// 搜索词是不是一个值得给出结果的算式：至少有一个数字和一个运算符 / 括号 / 函数。
export function looksLikeExpression(text) {
  const query = String(text ?? "").trim();
  if (!query || query.length > 80) return false;
  if (!/\d/.test(query)) return false;
  // 运算符 / 括号 / 函数调用，或者数字之间夹了个乘号 x（2x3），才算算式。
  if (!/[+\-*/^%()×÷−–—]/.test(query) && !/[a-z]+\s*\(/i.test(query) && !/\dx\d/i.test(query)) return false;
  if (NOT_ARITHMETIC.some((pattern) => pattern.test(query))) return false;
  return true;
}

export function formatResult(number) {
  if (!Number.isFinite(number)) return "";
  // 12 位有效数字抹掉浮点误差（0.1+0.2 → 0.3），再去掉多余的 0。
  return String(Number(number.toPrecision(12)));
}

// evaluateExpression 计算一个算式，返回不带千分位的数字字串（可以直接粘贴再用）；不是算式或算不了时返回 null。
export function evaluateExpression(text) {
  if (!looksLikeExpression(text)) return null;
  const tokens = tokenize(String(text).trim());
  if (!tokens) return null;
  try {
    return formatResult(parse(tokens).number) || null;
  } catch (_) {
    return null;
  }
}

// withThousands 给显示用的数字加千分位；只在整数部分加，小数原样。
export function withThousands(digits) {
  const text = String(digits ?? "");
  const negative = text.startsWith("-");
  const [whole, fraction] = (negative ? text.slice(1) : text).split(".");
  if (!/^\d+$/.test(whole)) return text;
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${negative ? "-" : ""}${grouped}${fraction !== undefined ? `.${fraction}` : ""}`;
}

// looksLikeWebURL 判断搜索词是不是一个网址：带协议的，或者「域名.后缀」形态的裸域名（example.com/path）。
// 一个点加两位以上的后缀才算域名，a.b、1.2 这类不算；带空格的不算。
const BARE_DOMAIN = /^(?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d{1,5})?(?:[/?#]\S*)?$/i;
const IPV4 = /^(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?(?:[/?#]\S*)?$/;
const LOCALHOST = /^localhost(?::\d{1,5})?(?:[/?#]\S*)?$/i;

export function looksLikeWebURL(text) {
  const query = String(text ?? "").trim();
  if (!query || /\s/.test(query)) return false;
  // 只写了协议、后面什么都没有的不算。
  if (/^https?:\/\/\S/i.test(query)) return true;
  return BARE_DOMAIN.test(query) || IPV4.test(query) || LOCALHOST.test(query);
}

// webAddress 把搜索词补成可以交给浏览器的完整网址。
export function webAddress(text) {
  const query = String(text ?? "").trim();
  return /^https?:\/\//i.test(query) ? query : `https://${query}`;
}

// 搜索引擎：{query} 处换成 URL 编码后的搜索词。
export const SEARCH_ENGINES = [
  { id: "bing", name: "必应", url: "https://www.bing.com/search?q={query}" },
  { id: "baidu", name: "百度", url: "https://www.baidu.com/s?wd={query}" },
  { id: "google", name: "Google", url: "https://www.google.com/search?q={query}" },
  { id: "duckduckgo", name: "DuckDuckGo", url: "https://duckduckgo.com/?q={query}" },
  { id: "sogou", name: "搜狗", url: "https://www.sogou.com/web?query={query}" },
  { id: "github", name: "GitHub", url: "https://github.com/search?q={query}" },
];

export function searchURL(engineId, query) {
  const engine = SEARCH_ENGINES.find((item) => item.id === engineId) || SEARCH_ENGINES[0];
  return engine.url.replace("{query}", encodeURIComponent(String(query ?? "").trim()));
}

export function searchEngineName(engineId) {
  return (SEARCH_ENGINES.find((item) => item.id === engineId) || SEARCH_ENGINES[0]).name;
}

// ---------- 单位换算 ----------
// 写法：数字 + 单位，再接 to / in / 转：10km to mi、100f to c、1.5公斤 转 磅。
// 只在同一类单位之间换算。温度带偏移（°F 和 °C 差 32 度），所以每个单位除了倍数还带一个偏移量；
// 数据单位按 Windows 的习惯用 1024 进位。

// 单位表。base = (数值 + offset) × factor，换算时先换成类内基准单位再换回去。
// aliases 是认得的写法，统一转小写后比较。
export const UNITS = [
  // 长度（基准：米）
  { label: "m", kind: "length", factor: 1, aliases: "m meter meters metre metres 米 公尺" },
  { label: "km", kind: "length", factor: 1e3, aliases: "km kilometer kilometers kilometre kilometres 公里 千米" },
  { label: "cm", kind: "length", factor: 0.01, aliases: "cm centimeter centimeters centimetre centimetres 厘米 公分" },
  { label: "mm", kind: "length", factor: 1e-3, aliases: "mm millimeter millimeters millimetre millimetres 毫米" },
  { label: "µm", kind: "length", factor: 1e-6, aliases: "um µm μm micrometer micrometre 微米" },
  { label: "mi", kind: "length", factor: 1609.344, aliases: "mi mile miles 英里" },
  { label: "yd", kind: "length", factor: 0.9144, aliases: "yd yard yards 码" },
  { label: "ft", kind: "length", factor: 0.3048, aliases: "ft foot feet 英尺" },
  { label: "in", kind: "length", factor: 0.0254, aliases: "in inch inches 英寸" },
  { label: "nmi", kind: "length", factor: 1852, aliases: "nmi 海里" },
  { label: "尺", kind: "length", factor: 1 / 3, aliases: "尺" },
  { label: "寸", kind: "length", factor: 1 / 30, aliases: "寸" },
  // 质量（基准：克）
  { label: "kg", kind: "mass", factor: 1000, aliases: "kg kilogram kilograms kilogramme kilogrammes 千克 公斤" },
  { label: "g", kind: "mass", factor: 1, aliases: "g gram grams gramme grammes 克" },
  { label: "mg", kind: "mass", factor: 0.001, aliases: "mg milligram milligrams 毫克" },
  { label: "t", kind: "mass", factor: 1e6, aliases: "t ton tons tonne tonnes 吨" },
  { label: "lb", kind: "mass", factor: 453.59237, aliases: "lb lbs pound pounds 磅" },
  { label: "oz", kind: "mass", factor: 28.349523125, aliases: "oz ounce ounces 盎司" },
  { label: "st", kind: "mass", factor: 6350.29318, aliases: "st stone stones" },
  { label: "斤", kind: "mass", factor: 500, aliases: "斤" },
  { label: "两", kind: "mass", factor: 50, aliases: "两" },
  // 温度（基准：开尔文）
  { label: "K", kind: "temperature", factor: 1, aliases: "k kelvin 开尔文" },
  { label: "°C", kind: "temperature", factor: 1, offset: 273.15, aliases: "c °c celsius 摄氏度" },
  { label: "°F", kind: "temperature", factor: 5 / 9, offset: 459.67, aliases: "f °f fahrenheit 华氏度" },
  // 数据（基准：字节，1024 进位）
  { label: "B", kind: "data", factor: 1, aliases: "b byte bytes 字节" },
  { label: "KB", kind: "data", factor: 1024, aliases: "kb kib" },
  { label: "MB", kind: "data", factor: 1024 ** 2, aliases: "mb mib" },
  { label: "GB", kind: "data", factor: 1024 ** 3, aliases: "gb gib" },
  { label: "TB", kind: "data", factor: 1024 ** 4, aliases: "tb tib" },
  { label: "PB", kind: "data", factor: 1024 ** 5, aliases: "pb pib" },
  // 时间（基准：秒）
  { label: "s", kind: "time", factor: 1, aliases: "s sec second seconds 秒" },
  { label: "min", kind: "time", factor: 60, aliases: "min minute minutes 分钟 分" },
  { label: "h", kind: "time", factor: 3600, aliases: "h hr hrs hour hours 小时" },
  { label: "d", kind: "time", factor: 86400, aliases: "d day days 天" },
  { label: "w", kind: "time", factor: 7 * 86400, aliases: "w week weeks 周 星期" },
  { label: "y", kind: "time", factor: 365.25 * 86400, aliases: "y year years 年" },
  // 速度（基准：米 / 秒）
  { label: "m/s", kind: "speed", factor: 1, aliases: "m/s 米/秒" },
  { label: "km/h", kind: "speed", factor: 1000 / 3600, aliases: "km/h kmh kph 公里/小时 千米/小时" },
  { label: "mph", kind: "speed", factor: 0.44704, aliases: "mph mi/h" },
  { label: "kn", kind: "speed", factor: 1852 / 3600, aliases: "kn kt knot knots 节" },
  // 面积（基准：平方米）
  { label: "m²", kind: "area", factor: 1, aliases: "m2 m² sqm 平方米 平米" },
  { label: "km²", kind: "area", factor: 1e6, aliases: "km2 km² 平方公里" },
  { label: "cm²", kind: "area", factor: 1e-4, aliases: "cm2 cm² 平方厘米" },
  { label: "ft²", kind: "area", factor: 0.3048 ** 2, aliases: "ft2 ft² sqft 平方英尺" },
  { label: "in²", kind: "area", factor: 0.0254 ** 2, aliases: "in2 in² 平方英寸" },
  { label: "acre", kind: "area", factor: 4046.8564224, aliases: "acre acres 英亩" },
  { label: "ha", kind: "area", factor: 1e4, aliases: "ha hectare hectares 公顷" },
  { label: "亩", kind: "area", factor: 2000 / 3, aliases: "亩" },
  // 体积（基准：升）
  { label: "L", kind: "volume", factor: 1, aliases: "l liter liters litre litres 升" },
  { label: "mL", kind: "volume", factor: 0.001, aliases: "ml 毫升" },
  { label: "m³", kind: "volume", factor: 1000, aliases: "m3 m³ 立方米" },
  { label: "cm³", kind: "volume", factor: 0.001, aliases: "cm3 cm³ cc" },
  { label: "gal", kind: "volume", factor: 3.785411784, aliases: "gal gallon gallons 加仑" },
  { label: "qt", kind: "volume", factor: 0.946352946, aliases: "qt quart quarts 夸脱" },
  { label: "cup", kind: "volume", factor: 0.2365882365, aliases: "cup cups 杯" },
  { label: "fl oz", kind: "volume", factor: 0.0295735295625, aliases: "floz 液量盎司" },
  // 能量（基准：焦耳）
  { label: "J", kind: "energy", factor: 1, aliases: "j joule joules 焦耳" },
  { label: "kJ", kind: "energy", factor: 1000, aliases: "kj" },
  { label: "cal", kind: "energy", factor: 4.184, aliases: "cal 卡路里 卡" },
  { label: "kcal", kind: "energy", factor: 4184, aliases: "kcal 千卡 大卡" },
  { label: "Wh", kind: "energy", factor: 3600, aliases: "wh" },
  { label: "kWh", kind: "energy", factor: 3.6e6, aliases: "kwh" },
  { label: "BTU", kind: "energy", factor: 1055.05585262, aliases: "btu" },
];

const UNIT_BY_ALIAS = new Map();
for (const unit of UNITS) {
  for (const alias of unit.aliases.split(" ")) {
    UNIT_BY_ALIAS.set(alias, unit);
  }
}

// 数字、单位，然后是 to / in（前后留空格）或者 转 / 换成 / 等于（中文不用空格），最后是目标单位。
const CONVERSION = /^\s*([-+]?(?:\d+(?:\.\d*)?|\.\d+))\s*(\S+?)(?:\s+(?:to|in)\s+|\s*(?:转|换成|等于)\s*)(\S+)\s*$/i;

// convertUnits 计算一条单位换算，返回 { label, copy }：label 是磁贴上显示的「10 km = 6.2137119 mi」，
// copy 是回车时复制的内容（结果和单位）。不是换算、单位不认识、或者两个单位不是同一类时返回 null。
export function convertUnits(text) {
  const match = CONVERSION.exec(String(text ?? ""));
  if (!match) return null;
  const value = Number(match[1]);
  const from = UNIT_BY_ALIAS.get(match[2].toLowerCase());
  const to = UNIT_BY_ALIAS.get(match[3].toLowerCase());
  if (!Number.isFinite(value) || !from || !to || from.kind !== to.kind || from === to) return null;
  const base = (value + (from.offset || 0)) * from.factor;
  const offset = to.offset || 0;
  const delta = base / to.factor - offset;
  // Offset conversions can cancel almost equal numbers (32 F to 0 C).
  // Preserve tiny results for pure scale conversions, e.g. metres to km.
  const converted = Math.abs(delta) <= Number.EPSILON * offset * 2 ? 0 : delta;
  if (!Number.isFinite(converted)) return null;
  // 8 位有效数字足够日常用，再多只是把换算系数的小数尾巴带出来。
  const digits = formatResult(Number(converted.toPrecision(8)));
  if (!digits) return null;
  return {
    value: digits,
    unit: to.label,
    copy: `${digits} ${to.label}`,
    label: `${match[1]} ${from.label} = ${withThousands(digits)} ${to.label}`,
  };
}

// fillSearchTemplate 把搜索网址里的占位符换成搜索内容：{q}、{query}、{searchTerms}、%s 都认，不分大小写。
export function fillSearchTemplate(template, query) {
  const encoded = encodeURIComponent(String(query ?? "").trim());
  return String(template ?? "").replace(/\{q\}|\{query\}|\{searchterms\}|%s/gi, "{q}").replaceAll("{q}", encoded);
}

// searchQuery 拆出搜索框里的「关键字搜索」：第一段是一个关键字（别名），后面是要搜的内容时返回
// { keyword, rest }；否则返回 null。
export function searchQuery(text) {
  const match = /^(\S+)\s+(.+)$/.exec(String(text ?? "").trim());
  if (!match) return null;
  return { keyword: match[1].toLowerCase(), rest: match[2].trim() };
}
