/** The gallery block: numbered images with optional captions. */
import { partName } from "@cadenza/app-state";
import { h } from "../dom.ts";
import { image, isFileRef } from "../media.ts";
import { watchTableScroll } from "../table-scroll.ts";
import type { Ctx, ViewSlot } from "../types.ts";
import { arr, obj, str } from "./values.ts";

/** Draws a gallery; an image without a description or a caption is named after the slot and its number. */
export function gallery(ctx: Ctx, slot: ViewSlot): HTMLElement {
  const d = ctx.doc;
  const el = h(
    d,
    "div",
    { class: "cz-gallery" },
    ...arr(slot.value).map((it, i) => {
      const o = obj(it);
      const caption = str(o.caption);
      return h(
        d,
        "figure",
        { class: "cz-gallery-item", attrs: { "data-item": String(i + 1) } },
        isFileRef(o.file) ? image(ctx, o.file, str(o.alt).trim() || caption || `${partName(slot)} ${i + 1}`) : null,
        caption ? h(d, "figcaption", { text: caption }) : null,
      );
    }),
  );
  ctx.cleanups.push(watchTableScroll(el, partName(slot)));
  return el;
}
