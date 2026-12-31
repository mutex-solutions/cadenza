// Which drawing of a note stands where in its text. Two files can hold the same drawing, so its bytes alone don't say it.
import type { FileRef } from "@cadenza/app-transport/api";
import { attachedFile } from "./attached.ts";
import { isDrawingFile, visitTargets } from "./noteFiles.ts";

interface DrawingPlace {
  file: FileRef;
  /** What the text says there, and where. */
  at: string;
  offset: number;
}

const BY_HASH = /^(?:cadenza-)?file:/;
const CODE = /^ {0,3}(`{3,}|~{3,})(?![`~])[^\n]*\n[\s\S]*?(?:^ {0,3}\1|$(?![\s\S]))|`[^`\n]+`/gm;

/**
 * The drawings the text shows, in its order. One named by its contents is the first file with them that the text doesn't
 * show elsewhere.
 */
export function drawingPlaces(files: readonly FileRef[], body: string): DrawingPlace[] {
  const places: DrawingPlace[] = [];
  const text = body.replace(CODE, (code) => " ".repeat(code.length));
  visitTargets(text, (at, offset) => {
    const file = attachedFile(files, at);
    if (file && isDrawingFile(file)) places.push({ file, at, offset });
  });
  const shown = new Set(places.flatMap((p) => (BY_HASH.test(p.at) ? [] : [p.file])));
  for (const p of places) {
    if (!BY_HASH.test(p.at)) continue;
    p.file = files.find((f) => f.sha256 === p.file.sha256 && isDrawingFile(f) && !shown.has(f)) ?? p.file;
    shown.add(p.file);
  }
  return places;
}
