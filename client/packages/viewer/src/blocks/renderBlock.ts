/** Draws one slot by its block type; each block lives in its own module. */
import { partName } from "@cadenza/app-state";
import { markdown } from "../dom.ts";
import type { Ctx, ViewSlot } from "../types.ts";
import { callout } from "./callout.ts";
import { choices } from "./choices.ts";
import { code, diff } from "./code.ts";
import { compare } from "./compare.ts";
import { fileBlock } from "./fileBlocks.ts";
import { gallery } from "./gallery.ts";
import { chart, diagram } from "./lazyBlocks.ts";
import { checklist, links, list } from "./lists.ts";
import { metrics } from "./metrics.ts";
import { source } from "./source.ts";
import { table } from "./table.ts";
import { arr, obj, str } from "./values.ts";

type Draw = (ctx: Ctx, slot: ViewSlot) => HTMLElement;

const BLOCKS: Record<string, Draw> = {
  text: (ctx, s) => markdown(ctx, s.value),
  callout: (ctx, s) => callout(ctx, s.value),
  checklist: (ctx, s) => checklist(ctx, s.value),
  list: (ctx, s) => list(ctx, s.value),
  image: fileBlock,
  video: fileBlock,
  file: fileBlock,
  webpage: fileBlock,
  gallery,
  compare,
  chart: (ctx, s) => chart(ctx, s.value, partName(s)),
  diagram: (ctx, s) => diagram(ctx, str(obj(s.value).mermaid), partName(s)),
  table: (ctx, s) => table(ctx, obj(s.value), partName(s)),
  metrics: (ctx, s) => metrics(ctx, arr(s.value)),
  code: (ctx, s) => code(ctx, obj(s.value)),
  diff: (ctx, s) => diff(ctx, obj(s.value)),
  links: (ctx, s) => links(ctx, s.value),
  choices: (ctx, s) => choices(ctx, s.value),
};

/** Draws one slot's value by its block. Unknown blocks show their data as text. */
export function renderBlock(ctx: Ctx, slot: ViewSlot): HTMLElement {
  const draw = Object.hasOwn(BLOCKS, slot.block) ? BLOCKS[slot.block] : undefined;
  return (draw ?? source)(ctx, slot);
}
