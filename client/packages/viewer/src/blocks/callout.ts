/** The callout block: Markdown text in a box toned info, success, warning or danger. */
import { markdown } from "../dom.ts";
import type { Ctx } from "../types.ts";
import { obj, str } from "./values.ts";

const TONES = ["info", "success", "warning", "danger"];

/** Draws a callout; an unknown tone falls back to info. */
export function callout(ctx: Ctx, value: unknown): HTMLElement {
  const o = obj(value);
  const tone = TONES.includes(str(o.tone)) ? str(o.tone) : "info";
  const el = markdown(ctx, o.text, `cz-md cz-callout cz-tone-${tone}`);
  el.setAttribute("role", "note");
  el.dataset.tone = tone;
  return el;
}
