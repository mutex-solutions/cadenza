/** The table block. */
import { h, plain } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { arr, type Obj } from "./values.ts";

export function table(ctx: Ctx, o: Obj): HTMLElement {
  const d = ctx.doc;
  const cols = arr(o.columns);
  const rows = arr(o.rows);
  const cell = (tag: "td" | "th", v: unknown) => h(d, tag, { text: plain(v), class: typeof v === "number" ? "cz-num" : "" });
  return h(
    d,
    "div",
    { class: "cz-table-wrap" },
    h(
      d,
      "table",
      { class: "cz-table" },
      h(d, "thead", {}, h(d, "tr", {}, ...cols.map((c) => h(d, "th", { text: plain(c), attrs: { scope: "col" } })))),
      h(d, "tbody", {}, ...rows.map((r) => h(d, "tr", {}, ...arr(r).map((c) => cell("td", c))))),
    ),
  );
}
