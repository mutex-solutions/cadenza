/** Charts and diagrams: their heavy renderers load when the block scrolls into view. */
import { h, whenVisible } from "../dom.ts";
import { loadChart, loadDiagram } from "../lazy.ts";
import { watchTableScroll } from "../table-scroll.ts";
import type { Ctx } from "../types.ts";
import { DIAGRAM_RULES, keepReadable } from "./diagramRules.ts";
import { withoutAddresses, withPlainWords } from "./diagramSource.ts";
import { stripExternal } from "./svgsafe.ts";

let diagramIds = 0;

/** Shows the source until the heavy code loads; keeps it, with a note, if loading fails. */
function lazyBlock(ctx: Ctx, cls: string, source: string, what: string, draw: (canvas: HTMLElement) => Promise<void>): HTMLElement {
  const d = ctx.doc;
  const pre = h(d, "pre", { class: "cz-source", text: source });
  const canvas = h(d, "div", { class: `${cls}-canvas` });
  const note = h(d, "p", { class: "cz-note", text: `Drawing ${what}…`, attrs: { role: "status" } });
  const el = h(d, "div", { class: cls }, canvas, note, pre);
  whenVisible(ctx, el, () => {
    draw(canvas).then(
      () => {
        pre.remove();
        note.remove();
      },
      () => {
        canvas.replaceChildren();
        note.textContent = `Couldn't draw the ${what}; showing its source.`;
      },
    );
  });
  return el;
}

export function chart(ctx: Ctx, spec: unknown): HTMLElement {
  return lazyBlock(ctx, "cz-chart", JSON.stringify(spec, null, 2) ?? "", "chart", async (canvas) => {
    const m = await loadChart();
    await m.renderChart(canvas, spec);
  });
}

export function diagram(ctx: Ctx, source: string): HTMLElement {
  return lazyBlock(ctx, "cz-diagram", source, "diagram", async (canvas) => {
    const m = await loadDiagram();
    await m.renderDiagram(canvas, withoutAddresses(source), `cz-mermaid-${++diagramIds}`, DIAGRAM_RULES, stripExternal);
    withPlainWords(canvas);
    keepReadable(canvas);
    ctx.cleanups.push(watchTableScroll(canvas, "Diagram"));
  });
}
