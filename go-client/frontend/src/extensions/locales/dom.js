import { extendSearch } from "./search.js";
import { present, skip, surfaces } from "./ui.js";

const attributes = ["title", "data-tip", "placeholder", "aria-label", "aria-description", "aria-valuetext", "alt"];
const hasChinese = /[\u3400-\u9fff]/;

export function observeEnglish(app) {
  const doc = app.ownerDocument;
  // Detached templates can be collected without waiting for plugin shutdown.
  const originals = new WeakMap();
  const controller = new AbortController();
  let search;

  function translate(node, attr, raw) {
    if (!raw) return;
    let slots = originals.get(node);
    if (slots?.[attr]?.shown === raw) return;

    // armGlassTip moves the displayed title to data-tip and back on hover.
    const pair = attr === "title" ? "data-tip" : attr === "data-tip" ? "title" : null;
    if (pair && slots?.[pair]?.shown === raw) {
      slots[attr] = slots[pair];
      return;
    }
    if (!hasChinese.test(raw)) return;
    const el = attr ? node : node.parentElement;
    const text = raw.trim();
    const result = present(el, text, attr);
    if (result === text) return;
    const shown = raw.replace(text, () => result);
    if (!slots) originals.set(node, slots = Object.create(null));
    slots[attr] = { raw, shown };
    if (attr) node.setAttribute(attr, shown);
    else node.data = shown;
  }

  function visit(node, inside) {
    if (node.nodeType === 3) {
      if (inside || node.parentElement.hasAttribute("data-gg-i18n")) translate(node, "", node.data);
      return;
    }
    if (node.nodeType !== 1 || node.matches(skip)) return;
    const active = inside || node.matches(surfaces);
    if (active || node.hasAttribute("data-gg-i18n")) {
      if (node.id === "settingsSearch") search = node;
      for (const attr of attributes) {
        if (node.hasAttribute(attr)) translate(node, attr, node.getAttribute(attr));
      }
    }
    if (node.matches("textarea, input")) return;
    for (let child = node.firstChild; child; child = child.nextSibling) visit(child, active);
  }

  function apply(nodes, changed) {
    for (const node of nodes) {
      if (!app.contains(node)) continue;
      let parent = node.parentElement;
      while (parent && parent !== app && !nodes.has(parent)) parent = parent.parentElement;
      if (parent && nodes.has(parent)) continue;
      const owner = node === app ? null : node.parentElement;
      if (!owner?.closest(skip)) visit(node, Boolean(owner?.closest(surfaces)));
    }
    // Hovering a container changes only its tooltip, not every descendant.
    for (const [node, names] of changed) {
      if (nodes.has(node) || !app.contains(node) || node.closest(skip)) continue;
      if (!node.hasAttribute("data-gg-i18n") && !node.closest(surfaces)) continue;
      for (const attr of names) translate(node, attr, node.getAttribute(attr));
    }
    if (search?.isConnected) extendSearch(search);
    search = null;
  }

  const observer = new MutationObserver(records => {
    const nodes = new Set();
    const changed = new Map();
    for (const change of records) {
      if (change.type === "childList") {
        for (const node of change.addedNodes) {
          if ((node.nodeType === 1 && !node.matches("svg, img")) ||
              (node.nodeType === 3 && hasChinese.test(node.data))) nodes.add(node);
        }
      } else if (change.type === "attributes") {
        if (!changed.has(change.target)) changed.set(change.target, new Set());
        changed.get(change.target).add(change.attributeName);
      } else {
        nodes.add(change.target);
      }
    }
    if (nodes.size || changed.size) apply(nodes, changed);
    // Translation writes only text and presentation attributes synchronously.
    observer.takeRecords();
  });

  function restore() {
    const tip = doc.querySelector(".glass-tip.is-visible");
    const walker = doc.createTreeWalker(app, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    for (let node = walker.currentNode; node; node = walker.nextNode()) {
      const slots = originals.get(node);
      if (!slots) continue;
      // A synchronous shutdown can precede the hover mutation callback.
      if (slots.title && node.getAttribute("data-tip") === slots.title.shown) slots["data-tip"] = slots.title;
      if (slots["data-tip"] && node.getAttribute("title") === slots["data-tip"].shown) slots.title = slots["data-tip"];
      for (const [attr, { raw, shown }] of Object.entries(slots)) {
        // The host may have written a newer status since our last pass.
        if (!attr) {
          if (node.data === shown) node.data = raw;
        } else if (node.getAttribute(attr) === shown) {
          if (attr === "data-tip" && tip?.textContent === shown) tip.textContent = raw;
          node.setAttribute(attr, raw);
        }
      }
    }
  }

  doc.addEventListener("input", event => {
    if (event.target.id === "settingsSearch" && app.contains(event.target)) extendSearch(event.target);
  }, { signal: controller.signal });
  visit(app, false);
  if (search) extendSearch(search);
  search = null;
  observer.observe(app, { childList: true, characterData: true, attributes: true, attributeFilter: attributes, subtree: true });
  return () => {
    observer.disconnect();
    controller.abort();
    restore();
  };
}
