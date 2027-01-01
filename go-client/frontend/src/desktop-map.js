// The preview and the shell share desktop-client coordinates. Commit only on release.
export function bindDesktopMap(app, host) {
  let drag = null;
  let pending = "";
  function cancel() {
    if (drag) {
      drag.node.style.cssText = drag.style;
      drag.node.classList.remove("is-dragging");
    }
    drag = null;
    pending = "";
    app.querySelector(".desktop-map-screen")?.classList.remove("is-placing");
    app.querySelectorAll("[data-place-tile]").forEach(b => b.setAttribute("aria-pressed","false"));
  }
  function commit(key,x,y) {
    cancel();
    host.place(key,Math.round(Math.max(0,x)),Math.round(Math.max(0,y)));
  }
  app.addEventListener("click", e => {
    const button = e.target.closest("[data-place-tile]");
    if (!button) return;
    const old = pending;
    cancel();
    if (old === button.dataset.placeTile || !host.editable()) return;
    const map = app.querySelector(".desktop-map-screen");
    if (!map) return;
    pending = button.dataset.placeTile;
    map.classList.add("is-placing");
    button.setAttribute("aria-pressed","true");
    map.scrollIntoView({block:"nearest"});
  });
  app.addEventListener("pointerdown", e => {
    if (e.button !== 0 || !e.isPrimary || !host.editable()) return;
    const map = e.target.closest(".desktop-map-screen");
    if (!map || !map.classList.contains("is-placing")) pending = "";
    if (!map) { cancel(); return; }
    const {grid, widgets} = host.fence();
    const rect = map.getBoundingClientRect();
    if (!grid?.width || !rect.width || !rect.height) return;
    const scaleX=grid.width/rect.width, scaleY=grid.height/rect.height;
    if (pending) {
      const scale=(host.fence().panels?.tiles?.[pending]?.scale || 100)/100;
      const width=grid.spacingX*(pending === "weather" ? 3 : 4)*scale;
      const height=grid.spacingY*(["clock","bluetooth","ggdesk.monitor:system"].includes(pending) ? 2 : 3)*scale;
      commit(pending,Math.min(grid.width-width,(e.clientX-rect.left)*scaleX-width/2),Math.min(grid.height-height,(e.clientY-rect.top)*scaleY-height/2));
      return;
    }
    const node = e.target.closest("[data-map-tile]");
    const item = node && widgets?.find(w=>w.kind === node.dataset.mapTile);
    if (!item || item.locked) return;
    e.preventDefault();
    node.setPointerCapture(e.pointerId);
    drag = {node,item,grid,scaleX,scaleY,style:node.style.cssText,pointer:e.pointerId,x:e.clientX,y:e.clientY};
  });
  app.addEventListener("pointermove", e => {
    if (!drag || drag.pointer !== e.pointerId) return;
    const {item,grid,node,scaleX,scaleY}=drag;
    const dx=e.clientX-drag.x,dy=e.clientY-drag.y;
    if (drag.toX === undefined && Math.hypot(dx,dy)<3) return;
    drag.toX=Math.max(0,Math.min(grid.width-item.w,item.x+dx*scaleX));
    drag.toY=Math.max(0,Math.min(grid.height-item.h,item.y+dy*scaleY));
    node.classList.add("is-dragging");
    node.style.setProperty("--x",100*drag.toX/grid.width+"%");
    node.style.setProperty("--y",100*drag.toY/grid.height+"%");
  });
  app.addEventListener("pointerup", e => {
    if (!drag || drag.pointer !== e.pointerId) return;
    if (drag.toX===undefined || !host.editable()) cancel();
    else commit(drag.item.kind,drag.toX,drag.toY);
  });
  for(const name of ["pointercancel","lostpointercapture"]) app.addEventListener(name, e=>{ if(drag?.pointer===e.pointerId)cancel(); });
  window.addEventListener("blur",cancel);
  document.addEventListener("keydown", e=>{if(e.key==="Escape")cancel()});
  return cancel;
}
