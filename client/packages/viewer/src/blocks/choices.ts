/** The choices block: options, each with a title, text and points for and against. */
import { h, isMarkdown, markdown, plain } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { arr, obj, str } from "./values.ts";

/** Draws every option side by side. */
export function choices(ctx: Ctx, value: unknown): HTMLElement {
  return h(ctx.doc, "div", { class: "cz-choices" }, ...arr(value).map((it) => choice(ctx, obj(it))));
}

function choice(ctx: Ctx, o: Record<string, unknown>): HTMLElement {
  return h(
    ctx.doc,
    "div",
    { class: "cz-choice" },
    h(ctx.doc, "h4", { text: str(o.title) }),
    isMarkdown(o.text) ? markdown(ctx, o.text) : null,
    points(ctx, arr(o.pros), "pros", "For"),
    points(ctx, arr(o.cons), "cons", "Against"),
  );
}

function points(ctx: Ctx, items: unknown[], key: "pros" | "cons", label: string): HTMLElement | null {
  if (!items.length) return null;
  const d = ctx.doc;
  return h(
    d,
    "div",
    { class: `cz-${key}` },
    h(d, "span", { class: "cz-points-label", text: label }),
    h(d, "ul", {}, ...items.map((p) => h(d, "li", { text: plain(p) }))),
  );
}
