// A canvas needs a title, so the server names a version of a note without one: by its first line, or its first file.
// Such a name is not something the person wrote, and an editor that showed it as the title would show the line twice.
import type { DraftText } from "./draftTexts.ts";

/** The longest title the server keeps, in characters. */
const MAX_TITLE = 200;
/** What servers call one with no word to take a title from. They keep the older word, which older apps look for. */
const UNTITLED = "Untitled canvas";

/** The name the server gives a version of this text when it has no title. */
function borrowedTitle({ body, files }: DraftText): string {
  for (const line of body.split("\n")) {
    const words = line.trim().replace(/^#+/, "").trim();
    if (words) return [...words.normalize()].slice(0, MAX_TITLE).join("");
  }
  const file = files[0]?.name;
  return file ? [...file.normalize()].slice(0, MAX_TITLE).join("") : UNTITLED;
}

/**
 * The text of a version as the person wrote it. base is the text the editor had before: when that one has no title,
 * neither has a version named after it or after its own first line.
 */
export function withoutBorrowedTitle(text: DraftText, base: DraftText): DraftText {
  if (base.title || (text.title.normalize() !== borrowedTitle(text) && text.title.normalize() !== borrowedTitle(base))) return text;
  return { ...text, title: "" };
}
