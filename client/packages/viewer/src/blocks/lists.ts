/** The list-shaped blocks: checklist, plain list and links. */
import { h, link, markdown } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { arr, obj, str } from "./values.ts";

/** Draws a checklist; each item says "Done" or "To do" to screen readers. */
export function checklist(ctx: Ctx, value: unknown): HTMLElement {
  const d = ctx.doc;
  return h(
    d,
    "ul",
    { class: "cz-checklist" },
    ...arr(value).map((it) => {
      const o = obj(it);
      const done = o.done === true;
      return h(
        d,
        "li",
        { attrs: { "data-done": String(done) } },
        h(d, "span", { class: "cz-check", text: done ? "✓" : "", attrs: { "aria-hidden": "true" } }),
        h(d, "span", { class: "cz-visually-hidden", attrs: { lang: "en" }, text: done ? "Done: " : "To do: " }),
        markdown(ctx, o.text),
      );
    }),
  );
}

/** Draws a bulleted list of Markdown items. */
export function list(ctx: Ctx, value: unknown): HTMLElement {
  return h(ctx.doc, "ul", { class: "cz-list" }, ...arr(value).map((it) => h(ctx.doc, "li", {}, markdown(ctx, it))));
}

/** Draws a list of links, titled by their title or else their URL. */
export function links(ctx: Ctx, value: unknown): HTMLElement {
  return h(
    ctx.doc,
    "ul",
    { class: "cz-links" },
    ...arr(value).map((it) => {
      const o = obj(it);
      return h(ctx.doc, "li", {}, link(ctx, o.url, str(o.title) || str(o.url)));
    }),
  );
}
