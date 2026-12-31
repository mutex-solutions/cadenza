// How many files still go into a note or a canvas: the first go in, the others are named in one sentence.
import type { FileRef } from "@cadenza/app-transport/api";
import { attachWords } from "./attachWords.ts";
import { fileSaid, MAX_FILES } from "./keptFiles.ts";
import { drawingPicture } from "./noteFiles.ts";
import type { Full } from "./noteHoldState.ts";

/**
 * Those of the picked files there is room for beside the ones already there, and what to say of the others; "" when all
 * go in. takes: how many files one of them becomes.
 */
export function roomFor<T extends { name: string }>(
  there: number,
  picked: readonly T[],
  takes: (file: T) => number = () => 1,
): { fit: T[]; over: string } {
  let left = MAX_FILES - there;
  const fit: T[] = [];
  const over: string[] = [];
  for (const file of picked) {
    const needs = takes(file);
    if (needs > left) over.push(file.name);
    else {
      left -= needs;
      fit.push(file);
    }
  }
  return { fit, over: over.length ? attachWords.tooMany(over) : "" };
}

/**
 * A note's text with no more files than the server takes: it refuses the whole text otherwise, however often it is sent.
 * The files the server has already stay, then the first of the others; a drawing goes with its picture. The words stay
 * as they are, and the strip names what was left out.
 */
export function fitted(full: Full, onServer: readonly FileRef[]): Full {
  const { files } = full.text;
  if (files.length <= MAX_FILES) return full;
  const known = new Set(onServer.map(fileSaid));
  const isKnown = (f: FileRef) => known.has(fileSaid(f));
  const pictures = new Set(files.map((f) => drawingPicture(files, f)));
  const kept = new Set<FileRef>();
  const over: string[] = [];
  for (const f of [...files.filter(isKnown), ...files.filter((f) => !isKnown(f))]) {
    if (pictures.has(f)) continue;
    const picture = drawingPicture(files, f);
    const both = picture && !kept.has(picture) ? [f, picture] : [f];
    if (kept.size + both.length > MAX_FILES) over.push(f.name);
    else both.forEach((one) => kept.add(one));
  }
  const warning = attachWords.tooMany(over);
  const strip = full.strip ? { ...full.strip, text: `${full.strip.text} ${warning}` } : { text: warning };
  return { ...full, text: { ...full.text, files: files.filter((f) => kept.has(f)) }, strip };
}
