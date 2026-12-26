/** The before/after compare block: two images with a slider. */
import { h } from "../dom.ts";
import { image, isFileRef } from "../media.ts";
import type { Ctx, ViewSlot } from "../types.ts";
import { obj, str } from "./values.ts";

/** A side's name for a screen reader, with what its picture shows. */
function named(side: string, value: unknown): string {
  const alt = str(obj(value).alt).trim();
  return alt ? `${side}: ${alt}` : side;
}

export function compare(ctx: Ctx, slot: ViewSlot): HTMLElement {
  const d = ctx.doc;
  const o = obj(slot.value);
  const before = obj(o.before).file;
  const after = obj(o.after).file;
  const area = h(d, "div", { class: "cz-pick-area cz-compare" });
  const beforeEl = isFileRef(before) ? image(ctx, before, named("Before", o.before)) : h(d, "div");
  const afterEl = isFileRef(after) ? image(ctx, after, named("After", o.after)) : h(d, "div");
  // The images sit inside the compare box, which is the pick area as a whole.
  beforeEl.classList.remove("cz-pick-area");
  afterEl.classList.remove("cz-pick-area");
  beforeEl.classList.add("cz-compare-before");
  afterEl.classList.add("cz-compare-after");
  const range = h(d, "input", {
    class: "cz-compare-range",
    attrs: { lang: "en", type: "range", min: "0", max: "100", value: "50", "aria-label": "Before and after: slide to compare" },
  });
  const set = (n: number) => {
    afterEl.style.clipPath = `inset(0 0 0 ${n}%)`;
    area.style.setProperty("--cz-split", `${n}%`);
  };
  set(50);
  range.addEventListener("input", () => set(Number(range.value)));
  area.append(
    beforeEl,
    afterEl,
    h(d, "span", { class: "cz-tag cz-tag-before", text: "Before", attrs: { lang: "en" } }),
    h(d, "span", { class: "cz-tag cz-tag-after", text: "After", attrs: { lang: "en" } }),
    h(d, "div", { class: "cz-compare-line", attrs: { "aria-hidden": "true" } }),
  );
  const caption = str(o.caption);
  return h(d, "figure", { class: "cz-compare-block" }, area, range, caption ? h(d, "figcaption", { text: caption }) : null);
}
