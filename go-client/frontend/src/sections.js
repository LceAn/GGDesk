export function validSort(value) {
  return ["name", "smart", "count", "recent", "added", "custom"].includes(value);
}

export function smartHint(item, lang) {
  if (!(item.runCount > 0)) return lang === "en-US" ? "Never launched" : "尚未使用";
  const last = String(item.lastRunAt || "").slice(0, 10);
  if (lang === "en-US") return `Launched ${item.runCount} times` + (/^\d{4}-\d{2}-\d{2}$/.test(last) ? ` · Last ${last}` : "");
  return `已启动 ${item.runCount} 次` + (/^\d{4}-\d{2}-\d{2}$/.test(last) ? ` · 上次 ${last}` : "");
}

// 普通排序把列表排成「最近使用 / 已固定 / 其他」三段。
// 重排的是数组本身，这样 data-index、键盘导航和启动取到的都是同一个元素。
export function launcherSections(items, state, desktopGroup = "") {
  if (!state.query && state.layout !== "minimal" && state.sortBy !== "custom" &&
      desktopGroup && state.selectedCategory === desktopGroup && items.length > 1) {
    const groups = new Map(state.categories.map(category => [category, []]));
    for (const item of items) {
      const category = item.category || "默认";
      if (!groups.has(category)) groups.set(category, []);
      groups.get(category).push(item);
    }
    const used = [...groups].filter(([,members]) => members.length);
    return {
      items: used.flatMap(([,members]) => members),
      sections: used.map(([label,members]) => ({label, count:members.length, category:true})),
    };
  }
  const filtering = Boolean(state.query) || state.selectedCategory !== "全部";
  if (state.sortBy === "recent" || filtering || items.length < 2) {
    return { items, sections: items.length ? [{ label: "全部", count: items.length }] : [] };
  }
  const pinned = items.filter((item) => item.pinned);
  const pinnedIds = new Set(pinned.map((item) => String(item.id)));
  if (state.sortBy === "smart") {
    // 后端已在每个分组中完成排序，勿再抽出八个「最近使用」覆盖常用顺序。
    const other = items.filter(item => !pinnedIds.has(String(item.id)));
    const used = other.filter(item => item.runCount > 0);
    const unused = other.filter(item => !(item.runCount > 0));
    const sections = [
      { label: "已固定", count: pinned.length },
      { label: "常用优先", count: used.length },
      { label: "尚未使用", count: unused.length },
    ].filter(section => section.count);
    return { items: [...pinned, ...used, ...unused], sections };
  }
  const recent = items
    .filter((item) => !pinnedIds.has(String(item.id)) && item.lastRunAt)
    .sort((a, b) => String(b.lastRunAt).localeCompare(String(a.lastRunAt)))
    .slice(0, 8);
  const recentIds = new Set(recent.map((item) => String(item.id)));
  const rest = items.filter((item) => !pinnedIds.has(String(item.id)) && !recentIds.has(String(item.id)));

  const sections = [];
  if (recent.length) sections.push({ label: "最近使用", count: recent.length });
  if (pinned.length) sections.push({ label: "已固定", count: pinned.length });
  if (rest.length) sections.push({ label: "其他", count: rest.length });
  return { items: [...recent, ...pinned, ...rest], sections };
}
