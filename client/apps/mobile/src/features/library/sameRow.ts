// Whether a row looks as it did. A reload gives every row anew, with each picture's link signed anew.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { pictureOf } from "../../lib/kept/thumbs";

/** Pictures that could not be drawn: their row is drawn again with the next link, which may work. */
export const failedPictures = new Set<string>();

function same(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== "object" || typeof b !== "object" || !a || !b) return false;
  const x = a as Record<string, unknown>;
  const y = b as Record<string, unknown>;
  const keys = Object.keys(x);
  return keys.length === Object.keys(y).length && keys.every((k) => k in y && same(x[k], y[k]));
}

/** Compares everything a row says; of its picture's link, only which picture it is, unless it failed. */
export function sameRow(a: LibraryItem, b: LibraryItem): boolean {
  if (a === b) return true;
  const { thumb_url: was = "", ...x } = a;
  const { thumb_url: is = "", ...y } = b;
  if (was !== is && failedPictures.has(pictureOf(was))) return false;
  return pictureOf(was) === pictureOf(is) && same(x, y);
}
