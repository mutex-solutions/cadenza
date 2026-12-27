/** The blocks that show one stored file: image, video, file card and webpage. */
import { partName } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { fileCard, image, isFileRef, video, webpage } from "../media.ts";
import type { Ctx, ViewSlot } from "../types.ts";
import { source } from "./source.ts";
import { obj, str } from "./values.ts";

type DrawFile = (ctx: Ctx, file: FileRef, slot: ViewSlot) => HTMLElement;

const DRAW: Record<string, DrawFile> = {
  image: (ctx, f, slot) => image(ctx, f, str(obj(slot.value).alt).trim() || partName(slot)),
  video: (ctx, f) => video(ctx, f),
  file: (ctx, f) => fileCard(ctx, f),
  webpage: (ctx, f, slot) => webpage(ctx, f, partName(slot)),
};

/** Draws a single-file block; a value without a file reference shows as source. */
export function fileBlock(ctx: Ctx, slot: ViewSlot): HTMLElement {
  const f = obj(slot.value).file;
  const draw = DRAW[slot.block];
  return draw && isFileRef(f) ? draw(ctx, f, slot) : source(ctx, slot);
}
