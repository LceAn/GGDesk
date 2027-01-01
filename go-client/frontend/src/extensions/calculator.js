import {UNITS, convertUnits, evaluateExpression, withThousands} from "../calc.js";

const kinds = {
  length:["长度","Length"], mass:["质量","Mass"], temperature:["温度","Temperature"],
  data:["数据","Data"], time:["时间","Time"], speed:["速度","Speed"],
  area:["面积","Area"], volume:["体积","Volume"], energy:["能量","Energy"],
};
const keys = ["(",")","%","clear","7","8","9","÷","4","5","6","×","1","2","3","−","0",".","delete","+"];

export function mount(root,ctx) {
  const t = (zh,en) => ctx.lang === "en-US" ? en : zh;
  const copy = t("复制结果","Copy result");
  const swap = t("交换单位","Swap units");
  const iconButton = (id,glyph,label) => `<button type="button" class="plugin-icon" data-calc="${id}" title="${label}" aria-label="${label}"><i data-lucide="${glyph}"></i></button>`;
  root.innerHTML = `<section class="calc-page" translate="no">
    <section>
      <h2>${t("计算器","Calculator")}</h2>
      <input type="text" autocomplete="off" spellcheck="false" id="calcExpression" placeholder="0" maxlength="80" aria-label="${t("算式","Expression")}">
      <div class="calc-line"><output for="calcExpression"></output>${iconButton("copy","copy",copy)}</div>
      <div class="calc-pad">${keys.map(key => key === "delete" ? iconButton(key,"delete",t("退格","Backspace")) :
        `<button type="button" data-calc="${key}" class="${/^[0-9.]$/.test(key) ? "digit" : "operator"}">${key==="clear" ? "AC" : key}</button>`).join("")}
      </div>
      <button type="button" class="primary" data-calc="equals" aria-label="${t("计算","Evaluate")}">=</button>
    </section>
    <section>
      <h2>${t("单位换算","Unit conversion")}</h2>
      <select id="unitKind" aria-label="${t("单位类型","Unit type")}">
        ${Object.entries(kinds).map(([key,names])=>`<option value="${key}">${t(...names)}</option>`).join("")}
      </select>
      <div class="unit-pair">
        <select id="unitFrom" aria-label="${t("原单位","From")}"></select>
        ${iconButton("swap","arrow-left-right",swap)}
        <select id="unitTo" aria-label="${t("目标单位","To")}"></select>
      </div>
      <input type="text" inputmode="decimal" maxlength="32" autocomplete="off" id="unitNumber" value="1" aria-label="${t("数值","Amount")}">
      <div class="calc-line"><output for="unitNumber"></output>${iconButton("copy-unit","copy",copy)}</div>
    </section>
  </section>`;
  const find = selector => root.querySelector(selector);
  const expr = find("#calcExpression"), number = find("#unitNumber");
  const from = find("#unitFrom"), to = find("#unitTo"), kind = find("#unitKind");
  let answer, amount;

  function populate() {
    const options = UNITS.filter(u=>u.kind === kind.value).map(u=>`<option value="${ctx.esc(u.aliases.split(" ")[0])}">${ctx.esc(u.label)}</option>`).join("");
    from.innerHTML = to.innerHTML = options;
    to.selectedIndex = 1;
    if (kind.value === "length") { from.value = "km"; to.value = "mi"; }
    if (kind.value === "temperature") { from.value = "c"; to.value = "f"; }
  }
  function paint() {
    const input = expr.value.trim();
    answer = evaluateExpression(input) ?? (/^\d+(\.\d+)?$/.test(input) ? input : null);
    find('output[for="calcExpression"]').value = answer !== null ? withThousands(answer) : input ? "…" : "0";
    find('[data-calc="copy"]').disabled = find('[data-calc="equals"]').disabled = answer === null;
    const value = number.value.trim();
    const result = convertUnits(`${value} ${from.value} to ${to.value}`);
    amount = result?.copy || null;
    find('output[for="unitNumber"]').value = result ? `${withThousands(result.value)} ${result.unit}` : "…";
    find('[data-calc="copy-unit"]').disabled = !amount;
  }
  function replace(key) {
    const start = expr.selectionStart, end = expr.selectionEnd;
    if (key === "clear") expr.value = "";
    else if (key === "equals") expr.value = answer ?? expr.value;
    else if (key === "delete") expr.setRangeText("",start === end ? Math.max(0,start-1) : start,end,"end");
    else if (expr.value.length - (end-start) < expr.maxLength) expr.setRangeText(key,start,end,"end");
    expr.focus({preventScroll:true});
    paint();
  }
  root.addEventListener("input", ({target}) => {
    if (target === kind) populate();
    if (from.value === to.value) {
      const other = target === from ? to : from;
      other.selectedIndex = other.selectedIndex === 0 ? 1 : 0;
    }
    paint();
  },{signal:ctx.signal});
  expr.addEventListener("keydown",event => {
    if (event.key === "Enter" && !event.isComposing && answer !== null) replace("equals");
  });
  root.addEventListener("click", async event => {
    const key = event.target.closest("[data-calc]")?.dataset.calc;
    if (!key) return;
    if (key === "swap") {
      [from.value,to.value] = [to.value,from.value];
      return paint();
    }
    if (key === "copy" || key === "copy-unit") {
      try {
        const ok = await ctx.copy(key === "copy" ? answer : amount);
        if (ok === false) throw new Error(t("复制失败","Copy failed"));
        ctx.toast(t("已复制结果","Result copied"));
      } catch (error) { ctx.toast(ctx.error(error),"error"); }
      return;
    }
    replace(key);
  },{signal:ctx.signal});
  populate();
  paint();
  expr.focus({preventScroll:true});
}
