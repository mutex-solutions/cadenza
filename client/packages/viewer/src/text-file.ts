// A plain text file's first lines (.txt, .md, .log) above its card, so an upload of notes reads without a
// download. The text is set as text, never parsed as HTML.
import type { FileRef } from "@cadenza/app-transport/api";
import { h, whenVisible } from "./dom.ts";
import { keepLine } from "./keep-line.ts";
import type { Ctx } from "./types.ts";

/** Files larger than this only get their card. */
const MAX_BYTES = 2 * 1024 * 1024;
const MAX_CHARS = 100_000;

/** @internal Exported for its tests. */
export function isTextName(name: string): boolean {
  return /\.(txt|text|md|markdown|log)$/i.test(name);
}

/** The file's card with its first lines above it, read once it is near the screen. */
export function textFile(ctx: Ctx, f: FileRef, card: HTMLElement): HTMLElement {
  if (!isTextName(f.name) || f.size > MAX_BYTES) return card;
  const box = h(ctx.doc, "div", { class: "cz-text-preview" });
  box.append(card);
  const fetchText =
    ctx.opts.fetchText ?? ((u: string) => fetch(u).then((r) => (r.ok ? r.text() : Promise.reject(new Error(String(r.status))))));
  whenVisible(ctx, box, () => {
    ctx.opts
      .resolveFile(f.sha256, f.name)
      .then(fetchText)
      .then((text) => {
        if (!text.trim()) return;
        const more = text.length > MAX_CHARS;
        const pre = h(ctx.doc, "pre", { text: more ? text.slice(0, MAX_CHARS) : text });
        box.prepend(
          h(
            ctx.doc,
            "div",
            { class: /\.log$/i.test(f.name) ? "cz-text-file cz-log" : "cz-text-file" },
            pre,
            more ? h(ctx.doc, "p", { class: "cz-note", text: "The start of the file. Download it for the rest." }) : null,
          ),
        );
        ctx.cleanups.push(keepLine(pre));
      })
      .catch(() => undefined);
  });
  return box;
}
