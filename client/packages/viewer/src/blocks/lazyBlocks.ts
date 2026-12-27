/** Charts and diagrams: their heavy renderers load when the block scrolls into view. */
import { h, whenVisible } from "../dom.ts";
import { loadChart, loadDiagram } from "../lazy.ts";
import { watchTableScroll } from "../table-scroll.ts";
import type { Ctx } from "../types.ts";
import { themedConfig } from "./chartLook.ts";
import { namedColor, withReadableWords } from "./diagramColors.ts";
import { fitDiagram, rulesFor } from "./diagramRules.ts";
import { withoutAddresses, withPlainWords } from "./diagramSource.ts";
import { drawInLook } from "./redraw.ts";
import { stripExternal } from "./svgsafe.ts";

let diagramIds = 0;

/** Shows the source until the heavy code loads; keeps it, with a note, if loading fails. */
function lazyBlock(ctx: Ctx, cls: string, source: string, what: string, draw: (canvas: HTMLElement) => Promise<void>): HTMLElement {
  const d = ctx.doc;
  const pre = h(d, "pre", { class: "cz-source", text: source });
  const canvas = h(d, "div", { class: `${cls}-canvas` });
  const note = h(d, "p", { class: "cz-note", text: `Drawing ${what}…`, attrs: { lang: "en", role: "status" } });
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
    await drawInLook(ctx, canvas, () => m.renderChart(canvas, spec, () => themedConfig(canvas)));
  });
}

export function diagram(ctx: Ctx, source: string): HTMLElement {
  const block = lazyBlock(ctx, "cz-diagram", source, "diagram", async (canvas) => {
    const m = await loadDiagram();
    const words = withoutAddresses(withReadableWords(source, namedColor(canvas)));
    const rules = rulesFor(canvas, source);
    // The phone draws again with these, so what a drawing needs each time is in them.
    const finish = (drawn: ParentNode) => {
      stripExternal(drawn);
      fitDiagram(drawn, canvas, source);
    };
    await drawInLook(ctx, canvas, async () => {
      await m.renderDiagram(canvas, words, `cz-mermaid-${++diagramIds}`, rules, finish);
      withPlainWords(canvas);
    });
    ctx.cleanups.push(watchTableScroll(canvas, "Diagram"));
  });
  if (ctx.opts.editDiagram) block.append(ctx.opts.editDiagram(withoutAddresses(source)));
  return block;
}
