/** The fallback for a slot no block can draw: its data, shown as JSON text. */
import { h } from "../dom.ts";
import type { Ctx, ViewSlot } from "../types.ts";

/** Shows a slot's raw value as pretty-printed JSON. */
export function source(ctx: Ctx, slot: ViewSlot): HTMLElement {
  return h(ctx.doc, "pre", { class: "cz-source", text: JSON.stringify(slot.value, null, 2) ?? "" });
}
