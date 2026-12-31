/** Code and diff blocks, drawn as numbered lines a comment can pin to. */
import { parseDiff } from "../diff.ts";
import { h } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { type Obj, str } from "./values.ts";

/** last is the highest line number: the number columns are as wide as it needs. */
function codeFrame(ctx: Ctx, cls: string, filename: string, extra: string, rows: HTMLElement[], last: number): HTMLElement {
  const d = ctx.doc;
  const lines = h(d, "div", { class: "cz-lines" }, ...rows);
  lines.style.setProperty("--cz-digits", String(String(last).length));
  return h(
    d,
    "div",
    { class: cls },
    filename || extra
      ? h(
          d,
          "div",
          { class: "cz-code-head" },
          h(d, "span", { class: "cz-filename", text: filename }),
          extra ? h(d, "span", { class: "cz-lang", text: extra }) : null,
        )
      : null,
    h(d, "div", { class: "cz-code-body", attrs: { tabindex: "0" } }, lines),
  );
}

export function code(ctx: Ctx, o: Obj): HTMLElement {
  const d = ctx.doc;
  const lines = str(o.code).replace(/\n$/, "").split("\n");
  const rows = lines.map((text, i) =>
    h(
      d,
      "div",
      { class: "cz-line", attrs: { "data-line": String(i + 1), "data-side": "new" } },
      h(d, "span", { class: "cz-ln", text: String(i + 1), attrs: { "aria-hidden": "true" } }),
      h(d, "span", { class: "cz-line-text", text }),
    ),
  );
  return codeFrame(ctx, "cz-code", str(o.filename), str(o.language), rows, lines.length);
}

export function diff(ctx: Ctx, o: Obj): HTMLElement {
  const d = ctx.doc;
  const parsed = parseDiff(str(o.diff));
  const last = parsed.reduce((n, r) => Math.max(n, r.old ?? 0, r.new ?? 0), 0);
  const rows = parsed.map((r) => {
    if (r.kind === "file" || r.kind === "hunk" || r.kind === "meta") {
      return h(d, "div", { class: `cz-diff-sep cz-diff-${r.kind}`, text: r.text });
    }
    const side = r.kind === "del" ? "old" : "new";
    const line = r.kind === "del" ? r.old : r.new;
    const sign = r.kind === "add" ? "+" : r.kind === "del" ? "-" : " ";
    return h(
      d,
      "div",
      {
        class: `cz-line cz-diff-${r.kind}`,
        attrs: { "data-line": String(line), "data-side": side, ...(r.file ? { "data-file": r.file } : {}) },
      },
      h(d, "span", { class: "cz-ln", text: r.old === undefined ? "" : String(r.old), attrs: { "aria-hidden": "true" } }),
      h(d, "span", { class: "cz-ln", text: r.new === undefined ? "" : String(r.new), attrs: { "aria-hidden": "true" } }),
      h(d, "span", {
        class: "cz-sign",
        text: sign,
        attrs: r.kind === "ctx" ? { "aria-hidden": "true" } : { "aria-label": r.kind === "add" ? "added" : "removed" },
      }),
      h(d, "span", { class: "cz-line-text", text: r.text }),
    );
  });
  return codeFrame(ctx, "cz-code cz-diff", str(o.filename), "", rows, last);
}
