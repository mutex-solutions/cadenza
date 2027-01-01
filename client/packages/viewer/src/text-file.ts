// A plain text file's first lines (.txt, .md, .log) under its card, so an upload of notes reads without a
// download. The text is set as text, never parsed as HTML.
import { clipChars } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { h, viewerNote, whenVisible } from "./dom.ts";
import { keepLine } from "./keep-line.ts";
import { readText } from "./read-text.ts";
import { keepTrying } from "./try-again.ts";
import type { Ctx } from "./types.ts";

/** Files larger than this only get their card. */
const MAX_BYTES = 2 * 1024 * 1024;
const MAX_CHARS = 100_000;

/** @internal Exported for its tests. */
export function isTextName(name: string): boolean {
  return /\.(txt|text|md|markdown|log)$/i.test(name);
}

/** The file's card with its first lines under it, read once it is near the screen. */
export function textFile(ctx: Ctx, f: FileRef, card: HTMLElement): HTMLElement {
  if (!isTextName(f.name) || f.size > MAX_BYTES) return card;
  const box = h(ctx.doc, "div", { class: "cz-text-preview" });
  box.append(card);
  whenVisible(ctx, box, () => {
    keepTrying(
      ctx,
      (again) => readText(ctx, f, again),
      (text) => {
        if (!text.trim()) return;
        const shown = clipChars(text, MAX_CHARS);
        const more = shown.length < text.length;
        const pre = h(ctx.doc, "pre", { text: shown });
        box.append(
          h(
            ctx.doc,
            "div",
            { class: /\.log$/i.test(f.name) ? "cz-text-file cz-log" : "cz-text-file" },
            pre,
            more ? viewerNote(ctx.doc, "The start of the file. Download it for the rest.") : null,
          ),
        );
        ctx.cleanups.push(keepLine(pre));
      },
    );
  });
  return box;
}
