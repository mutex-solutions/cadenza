/** The metrics block: values with units and their change. */
import { h, plain } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { num, obj, str } from "./values.ts";

export function metrics(ctx: Ctx, items: unknown[]): HTMLElement {
  const d = ctx.doc;
  return h(
    d,
    "div",
    { class: "cz-metrics" },
    ...items.map((it) => {
      const o = obj(it);
      const unit = str(o.unit);
      const withUnit = (v: unknown) => (unit ? `${plain(v)} ${unit}` : plain(v));
      let change: HTMLElement | null = null;
      if (o.before !== undefined || o.delta !== undefined) {
        let deltaText = o.delta !== undefined ? plain(o.delta) : "";
        let dir = 0;
        const now = num(o.value);
        const was = num(o.before);
        if (o.delta !== undefined) {
          const dn = num(o.delta);
          dir = dn === undefined ? 0 : Math.sign(dn);
        } else if (now !== undefined && was !== undefined && was !== 0) {
          const pct = ((now - was) / Math.abs(was)) * 100;
          dir = Math.sign(pct);
          deltaText = `${pct > 0 ? "+" : pct < 0 ? "−" : ""}${Math.abs(pct) < 10 ? Math.abs(pct).toFixed(1) : Math.round(Math.abs(pct))}%`;
        }
        let tone = "";
        if (dir !== 0 && (o.good === "up" || o.good === "down")) tone = dir > 0 === (o.good === "up") ? "cz-good" : "cz-bad";
        change = h(
          d,
          "span",
          { class: `cz-metric-change ${tone}`.trim() },
          o.before !== undefined ? h(d, "span", { text: `was ${withUnit(o.before)}` }) : null,
          deltaText ? h(d, "span", { class: "cz-delta", text: deltaText }) : null,
        );
      }
      return h(
        d,
        "div",
        { class: "cz-metric" },
        h(d, "span", { class: "cz-metric-label", text: str(o.label) }),
        h(
          d,
          "span",
          { class: "cz-metric-value" },
          h(d, "span", { text: plain(o.value) }),
          unit ? h(d, "span", { class: "cz-unit", text: ` ${unit}` }) : null,
        ),
        change,
      );
    }),
  );
}
