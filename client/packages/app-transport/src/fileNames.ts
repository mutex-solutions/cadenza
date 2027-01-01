// The name of a file cut to what the server takes. Apart from letters.ts, for the web app's first load cuts no such name.
import { bytes, clip, clipTitle, seenLetters } from "./letters.ts";

/** The most bytes the server takes for a file's name (internal/media). */
const NAME_BYTES = 255;

/** What a file's name ends with, as ".pdf"; "" when no short word follows the last dot. */
function endingOf(name: string): string {
  const end = name.slice(name.lastIndexOf("."));
  return end !== name && /^\.\S{1,16}$/.test(end) ? end : "";
}

/** A file's name in as many bytes as the server takes: cut before its ending, after a whole character. */
export const clipFileName = (name: string, end = endingOf(name)): string =>
  bytes(name) <= NAME_BYTES ? name : clip(name.slice(0, name.length - end.length), NAME_BYTES - bytes(end), bytes) + end;

/** A file's name as a title in up to limit characters: cut as clipFileName does. */
export function clipNameTitle(name: string, limit: number): string {
  const end = endingOf(name);
  return clipTitle(name, limit) === name ? name : clipTitle(name.slice(0, name.length - end.length), limit - seenLetters(end).length) + end;
}
