import { h, plain } from "../dom.ts";
import { watchTableScroll } from "../table-scroll.ts";
import type { Ctx } from "../types.ts";
import { arr, type Obj } from "./values.ts";

export function table(ctx: Ctx, o: Obj, label: string): HTMLElement {
  const d = ctx.doc;
  const cols = arr(o.columns);
  const rows = arr(o.rows);
  // Numbers sit right, and so does the heading of a column that holds nothing else.
  const numeric = (i: number) => {
    const cells = rows.map((r) => arr(r)[i]).filter((v) => v !== undefined && v !== null && v !== "");
    return cells.length > 0 && cells.every((v) => typeof v === "number");
  };
  const cell = (v: unknown) => h(d, "td", { text: plain(v), class: typeof v === "number" ? "cz-num" : "" });
  const box = h(
    d,
    "div",
    { class: "cz-table-wrap" },
    h(
      d,
      "table",
      { class: "cz-table" },
      h(
        d,
        "thead",
        {},
        h(d, "tr", {}, ...cols.map((c, i) => h(d, "th", { text: plain(c), class: numeric(i) ? "cz-num" : "", attrs: { scope: "col" } }))),
      ),
      h(d, "tbody", {}, ...rows.map((r) => h(d, "tr", {}, ...arr(r).map((c) => cell(c))))),
    ),
  );
  ctx.cleanups.push(watchTableScroll(box, label));
  return box;
}
