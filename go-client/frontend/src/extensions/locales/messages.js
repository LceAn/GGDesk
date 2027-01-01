import { launcher } from "./launcher.js";
import { settings } from "./settings.js";
import { scan } from "./scan.js";
import { system } from "./system.js";

const notes = {
  "便签与待办":"Notes & tasks", "便签":"Notes", "待办":"Tasks", "记录类型":"Entry type", "搜索内容或日期":"Find text or date",
  "刷新列表":"Refresh", "正在编辑":"Editing ", "内容":"Content", "截止日期":"Due date", "清除截止日期":"Remove due date",
  "这条记录已有变动，草稿已保留。":"This entry changed. Your draft is still here.", "载入最新":"Reload", "另存为新记录":"Save as new",
  "未完成":"Open", "已完成":"Completed", "已置顶":"Pinned", "今天到期":"Due today", "已逾期":"Overdue", "筛选":"Filter",
  "清除筛选":"Clear filter", "显示更多":"Show more", "恢复待办":"Reopen task", "完成待办":"Complete task",
  "记下想法…":"Write a note…", "添加待办…":"Add a task…", "暂无便签":"No notes yet", "暂无待办":"No tasks yet",
  "没有匹配的记录":"No matching entries", "未找到这条便签":"Note not found", "已添加待办":"Task added", "已添加便签":"Note added",
  "读取失败":"Could not load items", "已删除":"Deleted", "编辑标签…":"Edit tags…", "返回插件":"Back to plugins",
};
const assistant = {
  "正在读取分类预设…":"Loading presets…", "未能读取分类预设":"Could not load presets", "重新读取":"Retry",
  "分类提示词":"Classification prompt", "分类预设":"Preset", "还原当前预设":"Restore default prompt",
  "保存所有预设":"Save all presets", "保存预设":"Save presets", "本地分类缓存":"Local classification cache",
  "清空分类缓存":"Clear cache", "有未保存的更改":"Unsaved changes", "清空分类缓存？":"Clear classification cache?",
  "现有分类和提示词会保留。下次分类将重新请求模型，可能产生费用。":"Categories and prompts are kept. The next classification will contact your model and may incur charges.",
  "已清空分类缓存":"Cache cleared", "已保存分类预设":"Presets saved", "未能清空缓存，请在分类结束后重试":"Could not clear the cache. Retry after classification ends.",
  "未能保存预设，草稿已保留":"Could not save presets. Your draft was kept.", "没有可检查的条目":"Nothing to review",
  "通用整理":"General", "保守分类":"Conservative", "办公协作":"Office", "开发工具":"Development",
  "关闭 AI 建议":"Close AI review", "AI 检查已选项":"Review selected items with AI", "AI 清洗建议":"AI review",
  "用 AI 检查可疑项？":"Check selected items with AI?", "发送并检查":"Send and review",
  "检查未完成，请确认 AI 插件已启用且模型连接可用":"Review interrupted. Check the AI plugin and your model connection.",
  "取消扫描列表中对应项的勾选":"Deselect the corresponding scan results", "取消扫描勾选":"Deselect in scan",
  "只影响本次扫描的选择，不会删除文件或快捷方式。":"Only changes this selection. No files or shortcuts will be removed.",
  "取消勾选":"Deselect", "扫描结果已变化，请重新检查":"Scan results changed. Run the review again.",
  "未能更新扫描勾选，请重试":"Could not update selection. Try again.", "系统监视":"System monitor",
  "列出已启用的插件页面":"Open enabled plugin pages", "查找浏览器书签":"Find bookmarks", "按标签查找快捷方式":"Find tagged shortcuts",
  "从侧栏取消固定":"Unpin from sidebar", "固定到侧栏":"Pin to sidebar", "图块尺寸":"Tile size",
  "自定义颜色…":"Custom color…", "调整颜色…":"Change color…", "自定义":"Custom",
  "管理菜单：管理员运行、固定、别名、热键……":"Manage shortcuts, aliases and hotkeys",
  "添加快捷方式、网页搜索":"Add a shortcut or web search", "添加快捷方式、系统命令":"Add a shortcut or system action",
};
const english = new Map(Object.entries({ ...launcher, ...settings, ...scan, ...system, ...notes, ...assistant }));
const supplements = new Set();

// A layer can be removed independently even if two plugins override the same key.
export function addEnglish(entries) {
  const layer = new Map(Object.entries(entries).filter(([key, value]) =>
    key && typeof value === "string" && value.trim()));
  supplements.add(layer);
  return () => supplements.delete(layer);
}

export function label(key) {
  let value = english.get(key) ?? key;
  for (const layer of supplements) value = layer.get(key) ?? value;
  return value;
}

const count = (n, noun) => n + " " + noun + (n === "1" ? "" : "s");
const suffix = (value, text) => value ? " · " + text + value : "";

// Only called on UI strings. Match the whole template; captured names, paths,
// queries, server responses and error details are never sent through the dictionary.
const patterns = [
  [/^当前：(通用整理|保守分类|办公协作|开发工具)$/, (_, preset) => "Current: " + label(preset)],
  [/^“(.+)”提示词为空或超长$/, (_, preset) => label(preset) + ": prompt empty or too long"],
  [/^(\d+) 条$/, "$1 cached"],
  [/^将向当前已保存的模型发送 (\d+) 项的编号、名称和程序文件名，不含路径。可能产生费用。仅预览建议，不会改动文件或快捷方式。$/, "Send the item numbers, names and executable filenames for $1 items to the saved model. Paths are excluded. Charges may apply. This previews suggestions only."],
  [/^AI 检查中 · (\d+) \/ (\d+)$/, "Reviewing · $1 / $2"],
  [/^检查中断 · 已检查 (\d+) \/ (\d+) 项$/, "Review interrupted · $1 / $2 checked"],
  [/^已检查 (\d+) 项 · 无可疑项$/, "Checked $1 · No issues found"],
  [/^已检查 (\d+) 项$/, "Checked $1"],
  [/^已选 (\d+) \/ (\d+) 项$/, "$1 / $2 selected"],
  [/^取消勾选 (\d+) 个扫描项？$/, "Deselect $1 scan results?"],
  [/^已取消勾选 (\d+) 项$/, "Deselected $1"],
  [/^共 (\d+) 条便签$/, (_, n) => count(n, "note")],
  [/^(\d+) 条未完成 · (\d+) 条已完成$/, "$1 open · $2 completed"],
  [/^未完成 (\d+)，共 (\d+) 条$/, "$1 open of $2"],
  [/^找到 (\d+) 条$/, "$1 found"],
  [/^截止日期：([\d-]+)$/, "Due: $1"],
  [/^已逾期 ([\d-]+)$/, "Overdue $1"],
  [/^更新于 (.+)$/, "Updated $1"],
  [/^共 (\d+) 个快捷方式$/, (_, n) => count(n, "shortcut")],
  [/^共 (\d+) 个$/, "$1 total"],
  [/^已选 (\d+) 项$/, "$1 selected"],
  [/^已选 (\d+) \/ (\d+)$/, "$1 / $2 selected"],
  [/^第 (\d+) \/ (\d+) 页$/, "Page $1 / $2"],
  [/^添加（(\d+)）$/, "Add ($1)"],
  [/^(\d+) 次$/, (_, n) => n + (n === "1" ? " launch" : " launches")],
  [/^(\d+) 毫秒$/, "$1 ms"],
  [/^已启用 (\d+) 个边角$/, "$1 active"],
  [/^在角上停留 (\d+) 毫秒才算触发$/, "Hover for $1 ms to trigger"],
  [/^鼠标停到屏幕(左上角|左下角|右上角|右下角)上时做什么$/, (_, corner) => label(corner) + " corner action"],
  [/^(左上角|左下角|右上角|右下角)：(.+)$/, (_, corner, action) => label(corner) + ": " + label(action)],
  [/^文件（共 (\d+) 个，显示最贴近的 (\d+) 个）$/, "Files (best $2 of $1)"],
  [/^文件搜索不可用：(.+)$/s, "File search unavailable: $1"],
  [/^读取窗口列表失败：(.+)$/s, "Could not list windows: $1"],
  [/^没有找到名称包含“(.*)”的文件$/s, "No filenames contain “$1”"],
  [/^没有标题或程序名包含“(.*)”的窗口$/s, "No windows or apps match “$1”"],
  [/^启动“(.*)”里的全部应用$/s, "Launch all in “$1”"],
  [/^屏蔽文件 “(.*)”$/s, "Block file “$1”"],
  [/^忽略目录 “(.*)”$/s, "Ignore folder “$1”"],
  [/^删除分类“(.*)”？$/s, "Delete category “$1”?"],
  [/^该分类有 (\d+) 个快捷方式，删除后(?:它们会)?回到默认分类(?:，不会丢失)?。$/, (_, n) =>
    "Move " + count(n, "shortcut") + " back to the default category."],
  [/^移除 (\d+) 项？$/, (_, n) => "Remove " + count(n, "item") + "?"],
  [/^“(.*)”将从 GGDesk 中移除，原程序和文件不会被删除。$/s, "Remove “$1” from GGDesk? Your apps and files will not be deleted."],
  [/^搜索时除了名称，还会按这些词找“(.*)”。用空格、逗号或分号隔开；支持拼音和首字母。留空保存即清除。(这条网址带着 \{q\}：.*)?$/s, (_, name, hint) =>
    "Find “" + name + "” by these aliases. Separate with spaces, commas or semicolons. Pinyin and initials work too. Save blank to clear." +
    (hint ? " This URL contains {q}. Type an alias followed by your query to search the site." : "")],
  [/^在任何程序里按下这个组合键就直接启动“(.*)”。直接按下组合键录制（要带 Ctrl \/ Alt \/ Shift \/ Win），留空保存即取消热键。$/s,
    "Press a combination with Ctrl, Alt, Shift or Win to launch “$1” from anywhere. Save blank to clear."],
  [/^“(.*)”的应用入口已不存在，应用可能已被卸载或移走。\n可右键该图标选择「从快捷页移除」，\n或到「数据管理 → 检测失效条目」统一清理。$/s,
    "“$1” may have been moved or uninstalled.\nRight-click the icon and choose Remove from Home, or check for broken shortcuts in Data."],
  [/^“(.*)”这条系统命令这一版已经不再提供（比如是从更新的版本导入的）。\n可右键该图标选择「从快捷页移除」，\n再在空白处右键「添加系统命令」重新挑选。$/s,
    "This version does not support “$1”.\nRemove it from Home, then right-click empty space to add a supported command."],
  [/^“(.*)”指向的文件不存在（(.*)）。\n可右键该图标选择「编辑目标路径」修正，\n或「从快捷页移除」。$/s,
    "The file for “$1” is missing ($2).\nRight-click and choose Edit target path or Remove from Home."],

  // Scan, migration, classification and duplicates
  [/^(\d+) 个候选$/, (_, n) => count(n, "candidate")],
  [/^(.*) · 共 (\d+) 个候选，评分高的排在前面。$/s, "$1 · $2 candidates, highest score first."],
  [/^加入启动页 \((\d+)\)$/, "Add to Home ($1)"],
  [/^正在扫描(开始菜单|桌面|桌面快捷方式|系统图标|桌面文件|应用商店|自定义目录|目录) · 已发现 (\d+) 项( · .+)?$/s, (_, phase, n, current) =>
    "Scanning " + (phase === "目录" ? "folder" : label(phase)) + " · " + n + " found" + (current || "")],
  [/^(已停止|扫描完成)，共发现 (\d+) 项$/, (_, status, n) => label(status) + " · " + n + " found"],
  [/^(已停止|扫描完成) · 发现 (\d+) 项(?: · 合并 (\d+) 项)?(?: · 跳过 (\d+) 项)?( · .+)?$/s, (_, status, n, merged, skipped, warning) =>
    label(status) + " · Found " + n + suffix(merged, "Merged ") + suffix(skipped, "Skipped ") + (warning || "")],
  [/^已生成 (\d+) 个文件(?: · 新增 (\d+) 项)?(?: · 失败 (\d+) 项)?$/, (_, n, added, errors) =>
    "Created " + count(n, "file") + suffix(added, "Added ") + suffix(errors, "Failed ")],
  [/^已加入 (\d+) 项(?:(?: · |，)跳过重复 (\d+) 项)?$/, (_, n, dup) => "Added " + n + suffix(dup, "Duplicates skipped: ")],
  [/^正在刷新 (\d+) 个桌面图标$/, "Refreshing desktop icons: $1"],
  [/^(迁移桌面|桌面快照|桌面迁移未完成) · (\d+) 项$/, (_, prefix, n) =>
    (prefix === "桌面迁移未完成" ? "Migration incomplete" : label(prefix)) + " · " + count(n, "item")],
  [/^([\d/ :.-]+) · 新增 (\d+) 项$/, "$1 · $2 added"],
  [/^恢复迁移前的显示状态，撤销本次新增的 (\d+) 个入口$/, "Restore previous visibility and remove newly added shortcuts ($1)"],
  [/^自动分类 (\d+) 项，保留 (\d+) 项原分类。隐藏会同时影响今后新增的桌面图标。$/,
    "Auto-sort $1, keep existing categories for $2. Hiding icons also affects future desktop items."],
  [/^已收录 (\d+) 项 · 快照已保存$/, "$1 added · Snapshot saved"],
  [/^已恢复桌面 · 撤销 (\d+) 个入口(?: · (\d+) 项已变更)?$/, (_, n, kept) => "Desktop restored · Removed " + n + suffix(kept, "Changed: ")],
  [/^保留分 (-?[\d.]+)$/, "Score $1"],
  [/^(\d+) 项 · 建议清理 (\d+) 项$/, "$1 total · Remove $2"],
  [/^(.+) · (\d+) 次$/, (_, source, n) => label(source) + " · " + n + " runs"],
  [/^清理 (\d+) 项重复快捷方式？$/, (_, n) => "Remove " + count(n, "duplicate") + "?"],
  [/^清理 (\d+) 项失效条目？$/, (_, n) => "Remove " + count(n, "broken shortcut") + "?"],
  [/^已保存 (.*)。密钥仅保存在本机 config\/config.ini，不随数据导出。$/s, "Saved: $1. The key stays in your local config/config.ini and is never exported."],
  [/^当前：(.+)$/s, "Current: $1"],
  [/^连接成功，模型回复：(.+)$/s, "Connected. Reply: $1"],
  [/^连接失败：(.+)$/s, "Connection failed: $1"],
  [/^没有保存：(.+)$/s, "Not saved: $1"],
  [/^已保存：(.+)$/s, "Saved: $1"],
  [/^会把 (\d+) 个快捷方式的名称、程序文件名和现有分类发给已配置的模型，并改写它们现在的分类（判断不了的保持不变）。$/,
    "Send names, executable filenames and current categories for $1 shortcuts to the configured model? This replaces categories except for unrecognized shortcuts."],
  [/^AI 已归类 (\d+) 项，其中 (\d+) 项换了分类$/, "AI sorted $1 items · $2 changed"],
  [/^已完成 (\d+)\/(\d+) 批(?:，正在写第 (\d+) 批（已输出 (\d+) 字）)?$/, (_, a, b, next, chars) =>
    "Batches: " + a + "/" + b + (next ? " · Writing " + next + " (" + chars + " chars)" : "")],

  // Data, updates and desktop
  [/^(\d+) (?:项|个快捷方式) · (\d+) 个分类$/, (_, n, groups) =>
    count(n, "shortcut") + " · " + groups + (groups === "1" ? " category" : " categories")],
  [/^([\d.]+ [KMGT]?B) · 图标缓存 (\d+) 条$/, "$1 · Cached icons: $2"],
  [/^检测完成：(\d+) 项失效(?:（其中(.+)）)?。$/, (_, n, detail) =>
    "Broken shortcuts: " + n + (detail ? " (" + detail.replace(/(\d+) 项的应用入口已不存在/, "$1 missing apps")
      .replace(/(\d+) 项连目标路径都没有/, "$1 missing paths").replace("，", ", ") + ")" : "")],
  [/^清理 (\d+) 项$/, "Remove ($1)"],
  [/^共 (\d+) 份备份，自动清理只保留最近 10 份。$/, "Backups: $1. Cleanup keeps the latest 10."],
  [/^导入完成：新增 (\d+) 项，跳过 (\d+) 项(?: · 涉及 (\d+) 个分类)?$/, (_, n, skipped, groups) =>
    "Imported " + n + " · Skipped " + skipped + suffix(groups, "Categories: ")],
  [/^整理完成（(.+)）(?:，释放 (.+))?$/, (_, status, size) =>
    "Optimized (" + (status === "完整性 ok" ? "integrity OK" : status === "未检查" ? "not checked" : status) + ")" + suffix(size, "Freed ")],
  [/^发现 (\d+) 项失效条目$/, "Broken shortcuts: $1"],
  [/^已清理 (\d+) 份旧备份$/, "Old backups removed: $1"],
  [/^当前所有快捷方式和分类将被备份文件覆盖（(.+)），此操作无法撤销。建议先点一次「备份数据库」。$/s,
    "Replace all shortcuts and categories with the contents of $1? This cannot be undone. Back up the database first."],
  [/^已经是最新版本（(v.+)）。$/, "Up to date ($1)."],
  [/^有新版本 (v\S+?)(?: · 约 (.+))?。$/, (_, v, size) => "Update available: " + v + suffix(size, "about ")],
  [/^新版本( v.+)?已经下载好、校验通过，可以安装。$/, (_, v) => "Update" + (v || "") + " verified and ready to install."],
  [/^刚从 (v\S+) 更新到 (v\S+)。$/, "Updated from $1 to $2."],
  [/^(v.+) 更新了什么$/, "What's new in $1"],
  [/^发现新版本 (v.+)$/, "Update available: $1"],
  [/^已更新到 (v.+)$/, "Updated to $1"],
  [/^正在下载：(.+)$/, "Downloading: $1"],
  [/^更新到 (v.+)？$/, "Update to $1?"],
  [/^会从 GitHub 下载新版本(?:（约 (.+)）)?，校验通过后换掉现在的程序，然后自动重启 GGDesk。$/, (_, size) =>
    "Download the update from GitHub" + (size ? " (about " + size + ")" : "") + ", verify it, replace the current app and restart GGDesk."],
  [/^已显示 (\d+) 项$/, "$1 visible"],
  [/^(\d+) 项$/, (_, n) => count(n, "item")],
  [/^(预计 )?(\d+) 列$/, (_, est, n) => (est ? "Est. " : "") + count(n, "column")],
  [/^归位 (\d+) 个新图标$/, "Group new icons ($1)"],
  [/^归位 (\d+) 个图标？$/, "Group stray icons ($1)?"],
  [/^正在把图标放回原位：(\d+ \/ \d+)$/, "Restoring icons: $1"],
  [/^正在整理桌面图标：(\d+ \/ \d+)$/, "Organizing icons: $1"],
  [/^会把桌面上的 (\d+) 个图标按类型归进格子：(.+)。整理前的位置会先记下来，随时可以恢复。$/, (_, n, kinds) =>
    "Group " + count(n, "desktop icon") + " by type: " + kinds.replace(/(文件夹|文件|快捷方式|系统) (\d+) 个/g,
      (match, type, total) => label(type) + ": " + total).replaceAll("，", ", ") + ". Original positions will be saved for later restore."],
  [/^有 (\d+) 个图标不在它该在的格子里。会把它们归进各自的格子，已经在格子里的图标不动。$/,
    "Move ungrouped icons ($1) into their groups. Icons already in place will not move."],
  [/^已把 (\d+) 个图标归进 (\d+) 个格子$/, "Organized $1 icons into $2 groups"],
  [/^已归位，挪动了 (\d+) 个图标$/, "Icons moved: $1"],
  [/^已把 (\d+) 个图标放回整理前的位置$/, "Icons restored: $1"],
  [/^已连接 (\d+) 台$/, "$1 connected"],
  [/^天气更新失败，显示上次数据（(.+)）$/, "Update failed. Last data: $1"],
  [/^找不到叫「(.*)」的城市，换个写法试试（英文名往往更容易找到）。$/s, "No city found for “$1”. Try another spelling."],
  [/^天气城市已换成 (.+)$/s, "Weather location: $1"],
  [/^桌面小组件：(.+)$/, (_, list) => "Desktop widgets: " + list.split("、").map(label).join(", ")],
  [/^体感 (.+)　湿度 (.+)　风 (.+)$/, "Feels $1 · RH $2 · Wind $3"],

  // Feedback
  [/^已启动“(.*)”$/s, "Launched “$1”"],
  [/^已执行“(.*)”$/s, "Ran “$1”"],
  [/^已请求管理员启动“(.*)”$/s, "Requested admin launch of “$1”"],
  [/^已移动到“(.*)”$/s, "Moved to “$1”"],
  [/^已上移“(.*)”$/s, "Moved “$1” up"],
  [/^已下移“(.*)”$/s, "Moved “$1” down"],
  [/^已移除“(.*)”$/s, "Removed “$1”"],
  [/^已设为 (.+)$/, "Set to $1"],
  [/^热键已设为 (.+)$/, "Hotkey set to $1"],
  [/^已复制 (.+)$/s, "Copied $1"],
  [/^正在用(.+)搜索$/s, "Searching with $1"],
  [/^联网搜索将使用(.+)$/, (_, engine) => "Web search: " + label(engine)],
  [/^已添加“(.*)”：输入「(.+) 内容」就在这个网站里搜索$/s, "Added “$1”. Search with “$2 query”"],
  [/^已添加“(.*)”到「(.*)」$/s, "Added “$1” to “$2”"],
  [/^已添加 (\d+) 个系统命令到「系统工具」$/, "Added $1 commands to “系统工具”"],
  [/^已把 (\d+) 项移动到「(.*)」$/s, "Moved $1 items to “$2”"],
  [/^所选条目已经在「(.*)」$/s, "Selected items are already in “$1”"],
  [/^已备份 (.+)$/s, "Backed up $1"],
  [/^已导出 (\d+) 个快捷方式$/, "Shortcuts exported: $1"],
  [/^预览 (\d+) 项$/, "Preview: $1"],
  [/^发现 (\d+) 组$/, "Groups found: $1"],
  [/^已清理 (\d+) 项$/, "Removed: $1"],
  [/^已移除 (\d+) 项$/, "Removed: $1"],
  [/^已更新 (\d+) 项$/, "Updated: $1"],
];

export function message(text) {
  const exact = label(text);
  if (exact !== text) return exact;
  for (const [pattern, replacement] of patterns) {
    if (pattern.test(text)) return text.replace(pattern, replacement);
  }
  return text;
}
