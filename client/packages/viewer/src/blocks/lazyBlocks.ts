/** Charts and diagrams: their heavy renderers load when the block scrolls into view. */
import { writeJson } from "@cadenza/app-transport";
import { h, whenVisible } from "../dom.ts";
import { loadChart, loadDiagram } from "../lazy.ts";
import { watchTableScroll } from "../table-scroll.ts";
import type { Ctx, DiagramModule, DiagramReader } from "../types.ts";
import { themedConfig } from "./chartLook.ts";
import { drawable } from "./chartNumbers.ts";
import { chartWords } from "./chartWords.ts";
import { namedColor, withReadableWords } from "./diagramColors.ts";
import { fitDiagram, rulesFor } from "./diagramRules.ts";
import { withoutAddresses, withPlainWords } from "./diagramSource.ts";
import { diagramWords } from "./diagramWords.ts";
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

/**
 * Shows the source until the heavy code loads; keeps it, with a note, if loading fails. Who hears the page isn't read
 * the source where `said` says it all.
 */
function lazyBlock<M>(
  ctx: Ctx,
  source: string,
  what: "chart" | "diagram",
  load: () => Promise<M>,
  draw: (canvas: HTMLElement, code: M, closed: AbortSignal) => Promise<void>,
  said = false,
): HTMLElement {
  const cls = `cz-${what}`;
  const d = ctx.doc;
  const pre = h(d, "pre", { class: "cz-source", text: source });
  if (said) pre.setAttribute("aria-hidden", "true");
  const canvas = h(d, "div", { class: `${cls}-canvas` });
  const note = h(d, "p", { class: "cz-note", text: `Drawing ${what}…`, attrs: { lang: "en", role: "status" } });
  const el = h(d, "div", { class: cls }, canvas, note, pre);
  const closed = whenClosed(ctx);
  const failed = () => {
    canvas.replaceChildren();
    pre.removeAttribute("aria-hidden");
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

export function chart(ctx: Ctx, spec: unknown, label: string): HTMLElement {
  const { words, whole } = chartWords(ctx, spec, label);
  const drawn = drawable(spec);
  const block = lazyBlock(
    ctx,
    writeJson(spec, 2) ?? "",
    "chart",
    loadChart,
    async (canvas, m, closed) => {
      if (whole) canvas.dataset.said = "";
      await drawInLook(ctx, canvas, () => m.renderChart(canvas, drawn, () => themedConfig(canvas, spec), closed), closed);
    },
    whole,
  );
  block.prepend(words);
  return block;
}

export function diagram(ctx: Ctx, source: string, label: string): HTMLElement {
  const { words: said, tell } = diagramWords(ctx, label);
  const show = async (canvas: HTMLElement, m: DiagramModule, closed: AbortSignal) => {
    const words = withoutAddresses(withReadableWords(source, namedColor(canvas)));
    const rules = rulesFor(canvas, source);
    // The phone draws again with these, so what a drawing needs each time is in them.
    const finish = async (drawn: ParentNode, reader?: DiagramReader) => {
      stripExternal(drawn);
      fitDiagram(drawn, canvas, source);
      // An older diagram file doesn't wait for this: without a reader everything is done at once.
      const read = reader && (await reader.getDiagramFromText(words).catch(() => undefined));
      tell(drawn, read?.db);
    };
    const draw = async () => {
      await m.renderDiagram(canvas, words, `cz-mermaid-${++diagramIds}`, rules, finish);
      withPlainWords(canvas);
    };
    await drawInLook(ctx, canvas, draw, closed);
    ctx.cleanups.push(watchTableScroll(canvas, "Diagram"));
  };
  const block = lazyBlock(ctx, source, "diagram", loadDiagram, show, true);
  block.prepend(said);
  if (ctx.opts.editDiagram) block.append(ctx.opts.editDiagram(withoutAddresses(source)));
  return block;
}
