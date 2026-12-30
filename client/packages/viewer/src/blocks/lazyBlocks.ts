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

/** The charts and diagrams whose code didn't load, each with how to try again. */
const missed = new Set<() => void>();

/** Tries those again, for a host that can tell when: the phone. */
export function drawMissed(): void {
  const all = [...missed];
  missed.clear();
  for (const again of all) again();
}

/** Shows the source until the heavy code loads; keeps it, with a note, if loading fails. */
function lazyBlock<M>(
  ctx: Ctx,
  cls: string,
  source: string,
  what: string,
  load: () => Promise<M>,
  draw: (canvas: HTMLElement, code: M, closed: AbortSignal) => Promise<void>,
): HTMLElement {
  const d = ctx.doc;
  const pre = h(d, "pre", { class: "cz-source", text: source });
  const canvas = h(d, "div", { class: `${cls}-canvas` });
  const note = h(d, "p", { class: "cz-note", text: `Drawing ${what}…`, attrs: { lang: "en", role: "status" } });
  const el = h(d, "div", { class: cls }, canvas, note, pre);
  const closed = whenClosed(ctx);
  const failed = () => {
    canvas.replaceChildren();
    note.textContent = `Couldn't draw the ${what}; showing its source.`;
  };
  const start = () => {
    load().then(
      (code) => {
        if (closed.aborted) return;
        draw(canvas, code, closed).then(() => {
          pre.remove();
          note.remove();
        }, failed);
      },
      () => {
        failed();
        if (!closed.aborted) missed.add(start);
      },
    );
  };
  ctx.cleanups.push(() => missed.delete(start));
  whenVisible(ctx, el, start);
  return el;
}

/** Aborts when the post closes. A drawing can end after that, and then nothing of it may go on listening. */
function whenClosed(ctx: Ctx): AbortSignal {
  const life = new AbortController();
  ctx.cleanups.push(() => life.abort());
  return life.signal;
}

export function chart(ctx: Ctx, spec: unknown): HTMLElement {
  return lazyBlock(ctx, "cz-chart", JSON.stringify(spec, null, 2) ?? "", "chart", loadChart, async (canvas, m, closed) => {
    await drawInLook(ctx, canvas, () => m.renderChart(canvas, spec, () => themedConfig(canvas), closed), closed);
  });
}

export function diagram(ctx: Ctx, source: string): HTMLElement {
  const block = lazyBlock(ctx, "cz-diagram", source, "diagram", loadDiagram, async (canvas, m, closed) => {
    const words = withoutAddresses(withReadableWords(source, namedColor(canvas)));
    const rules = rulesFor(canvas, source);
    // The phone draws again with these, so what a drawing needs each time is in them.
    const finish = (drawn: ParentNode) => {
      stripExternal(drawn);
      fitDiagram(drawn, canvas, source);
    };
    const draw = async () => {
      await m.renderDiagram(canvas, words, `cz-mermaid-${++diagramIds}`, rules, finish);
      withPlainWords(canvas);
    };
    await drawInLook(ctx, canvas, draw, closed);
    ctx.cleanups.push(watchTableScroll(canvas, "Diagram"));
  });
  if (ctx.opts.editDiagram) block.append(ctx.opts.editDiagram(withoutAddresses(source)));
  return block;
}
