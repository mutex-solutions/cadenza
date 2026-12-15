/** Draws one slot by its block type, handing the larger blocks to their own modules. */
import { h, isMarkdown, link, markdown, plain } from "../dom.ts";
import { fileCard, image, isFileRef, video, webpage } from "../media.ts";
import type { Ctx, ViewSlot } from "../types.ts";
import { code, diff } from "./code.ts";
import { compare } from "./compare.ts";
import { chart, diagram } from "./lazyBlocks.ts";
import { metrics } from "./metrics.ts";
import { table } from "./table.ts";
import { arr, obj, str } from "./values.ts";

const TONES = ["info", "success", "warning", "danger"];

/** Draws one slot's value by its block. Unknown blocks show their data as text. */
export function renderBlock(ctx: Ctx, slot: ViewSlot): HTMLElement {
  const d = ctx.doc;
  const v = slot.value;
  switch (slot.block) {
    case "text":
      return markdown(ctx, v);
    case "callout": {
      const o = obj(v);
      const tone = TONES.includes(str(o.tone)) ? str(o.tone) : "info";
      const el = markdown(ctx, o.text, `cz-md cz-callout cz-tone-${tone}`);
      el.setAttribute("role", "note");
      el.dataset.tone = tone;
      return el;
    }
    case "checklist":
      return h(
        d,
        "ul",
        { class: "cz-checklist" },
        ...arr(v).map((it) => {
          const o = obj(it);
          const done = o.done === true;
          const li = h(
            d,
            "li",
            { attrs: { "data-done": String(done) } },
            h(d, "span", { class: "cz-check", text: done ? "✓" : "", attrs: { "aria-hidden": "true" } }),
            h(d, "span", { class: "cz-visually-hidden", text: done ? "Done: " : "To do: " }),
            markdown(ctx, o.text),
          );
          return li;
        }),
      );
    case "list":
      return h(d, "ul", { class: "cz-list" }, ...arr(v).map((it) => h(d, "li", {}, markdown(ctx, it))));
    case "image": {
      const f = obj(v).file;
      return isFileRef(f) ? image(ctx, f, slot.label) : invalid(ctx, slot);
    }
    case "video": {
      const f = obj(v).file;
      return isFileRef(f) ? video(ctx, f) : invalid(ctx, slot);
    }
    case "file": {
      const f = obj(v).file;
      return isFileRef(f) ? fileCard(ctx, f) : invalid(ctx, slot);
    }
    case "webpage": {
      const f = obj(v).file;
      return isFileRef(f) ? webpage(ctx, f, slot.label) : invalid(ctx, slot);
    }
    case "gallery":
      return h(
        d,
        "div",
        { class: "cz-gallery" },
        ...arr(v).map((it, i) => {
          const o = obj(it);
          const caption = str(o.caption);
          const f = o.file;
          return h(
            d,
            "figure",
            { class: "cz-gallery-item", attrs: { "data-item": String(i + 1) } },
            isFileRef(f) ? image(ctx, f, caption || `${slot.label} ${i + 1}`) : null,
            caption ? h(d, "figcaption", { text: caption }) : null,
          );
        }),
      );
    case "compare":
      return compare(ctx, slot);
    case "chart":
      return chart(ctx, v);
    case "diagram":
      return diagram(ctx, str(obj(v).mermaid));
    case "table":
      return table(ctx, obj(v));
    case "metrics":
      return metrics(ctx, arr(v));
    case "code":
      return code(ctx, obj(v));
    case "diff":
      return diff(ctx, obj(v));
    case "links":
      return h(
        d,
        "ul",
        { class: "cz-links" },
        ...arr(v).map((it) => {
          const o = obj(it);
          return h(d, "li", {}, link(ctx, o.url, str(o.title) || str(o.url)));
        }),
      );
    case "choices":
      return h(
        d,
        "div",
        { class: "cz-choices" },
        ...arr(v).map((it) => {
          const o = obj(it);
          const points = (key: "pros" | "cons", label: string) => {
            const items = arr(o[key]);
            if (!items.length) return null;
            return h(
              d,
              "div",
              { class: `cz-${key}` },
              h(d, "span", { class: "cz-points-label", text: label }),
              h(d, "ul", {}, ...items.map((p) => h(d, "li", { text: plain(p) }))),
            );
          };
          return h(
            d,
            "div",
            { class: "cz-choice" },
            h(d, "h4", { text: str(o.title) }),
            isMarkdown(o.text) ? markdown(ctx, o.text) : null,
            points("pros", "For"),
            points("cons", "Against"),
          );
        }),
      );
    default:
      return invalid(ctx, slot);
  }
}

function invalid(ctx: Ctx, slot: ViewSlot): HTMLElement {
  return h(ctx.doc, "pre", { class: "cz-source", text: JSON.stringify(slot.value, null, 2) ?? "" });
}
