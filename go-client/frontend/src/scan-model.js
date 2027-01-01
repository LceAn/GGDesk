// Filtering never changes the indices used by the row controls. Bulk actions
// span the filtered result, not just the current page or the entire library.
export const SCAN_PAGE_SIZE = 60;

export function scanScope(items, {scanFilter = "", scanSource = "", scanStatus = "all", scanPage = 1} = {}) {
  const words = scanFilter.toLowerCase().trim().split(/\s+/).filter(Boolean);
  const stats = {all:0, fresh:0, existing:0, selected:0};
  const rows = [], selected = [];
  let newCount = 0, checked = 0;
  items.forEach((item, index) => {
    if (scanSource && item.sourceType !== scanSource) return;
    if (words.length) {
      const text = [item.name, item.category, item.exePath, item.lnkPath, item.args, item.rootPath].join("\n").toLowerCase();
      if (!words.every(word => text.includes(word))) return;
    }
    const fresh = item.status === "新增";
    stats.all++;
    stats[fresh ? "fresh" : "existing"]++;
    if (item.selected) stats.selected++;
    if (scanStatus === "selected" && !item.selected || scanStatus === "fresh" && !fresh || scanStatus === "existing" && fresh) return;
    rows.push({item, index});
    if (item.selected) selected.push(item);
    if (fresh) {
      newCount++;
      if (item.selected) checked++;
    }
  });
  const pages = Math.max(1, Math.ceil(rows.length / SCAN_PAGE_SIZE));
  const page = Math.min(pages, Math.max(1, scanPage));
  const start = (page - 1) * SCAN_PAGE_SIZE;
  return {stats, rows, selected, newCount, checked, pages, page, slice:rows.slice(start, start + SCAN_PAGE_SIZE)};
}

export function scanIdentity(item) {
  const value = (item.exePath || item.lnkPath || "").trim();
  if (/^https?:\/\//i.test(value)) return value;
  const path = value.replaceAll("/", "\\").toLowerCase();
  return path + "\0" + (item.sourceType === "uwp" ? "" : (item.args || "").trim());
}

// Keep edits on a rescan of the same target. Do not reselect a previously
// added item just because its source path appeared a second time.
export function reconcileScan(previous, results) {
  const edits = new Map(previous.map(item => [scanIdentity(item), item]));
  return results.map(item => {
    const old = edits.get(scanIdentity(item));
    if (!old) return item;
    if (old.beforeMigration && item.status === "已存在") item.beforeMigration = old.beforeMigration;
    if (old.status === item.status && old.selectionEdited) {
      item.selected = old.selected;
      item.selectionEdited = true;
    }
    if (old.candidateEdited && item.allExes?.length) item.candidateEdited = true;
    if (old.categoryEdited && item.status === "新增") {
      item.category = old.category;
      item.categoryEdited = true;
    }
    return item;
  });
}

export function markAdded(items, submitted) {
  const added = new Set(submitted.map(scanIdentity));
  for (const item of items) {
    if (!added.has(scanIdentity(item))) continue;
    item.status = "已存在";
    item.selected = false;
    item.selectionEdited = false;
    item.categoryEdited = false;
  }
}

// Do not send thousands of unselected records or alternative executables
// back through Wails when only a few launch targets are being added.
export function scanPayload(items) {
  return items.map(({name, exePath, lnkPath, args, category, sourceType}) =>
    ({name, exePath, lnkPath, args, category, sourceType, selected:true}));
}
