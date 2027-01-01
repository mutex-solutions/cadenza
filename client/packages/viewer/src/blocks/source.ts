/** The fallback for a slot no block can draw: its data, shown as JSON text. */
import { writeJson } from "@cadenza/app-transport";
import { h } from "../dom.ts";
import type { Ctx, ViewSlot } from "../types.ts";

export function source(ctx: Ctx, slot: ViewSlot): HTMLElement {
  return h(ctx.doc, "pre", { class: "cz-source", text: writeJson(slot.value, 2) ?? "" });
}
