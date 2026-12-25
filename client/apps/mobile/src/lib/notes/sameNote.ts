// Whether two texts of a note say the same: the words, the files, or both.
import type { DraftText } from "@cadenza/app-state";

export const sameFiles = (a: DraftText, b: DraftText) =>
  a.files.length === b.files.length && a.files.every((f, i) => f.sha256 === b.files[i]?.sha256 && f.name === b.files[i]?.name);
export const sameWords = (a: DraftText, b: DraftText) => a.title === b.title && a.body === b.body;

export function sameNote(a: DraftText, b: DraftText): boolean {
  return sameWords(a, b) && sameFiles(a, b);
}
