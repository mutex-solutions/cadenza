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
 * The text of a version as the person wrote it. titled is whether somebody wrote its title. A server before 0.3.16
 * doesn't say, and the words have to tell: base is the text the editor had before. When that one has no title, neither
 * has a version named after its own first line, nor one of somebody else that kept the name from base. A version of the
 * owner is named anew each time: any other title on it is one they wrote.
 */
export function withoutBorrowedTitle(text: DraftText, base: DraftText, byOwner: boolean, titled?: boolean): DraftText {
  if (titled !== undefined) return titled ? text : { ...text, title: "" };
  const title = text.title.normalize();
  if (base.title || (title !== borrowedTitle(text) && (byOwner || title !== borrowedTitle(base)))) return text;
  return { ...text, title: "" };
}
