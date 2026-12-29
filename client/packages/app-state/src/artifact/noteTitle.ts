// A canvas needs a title, so the server names a version of a note without one: by its first line, or its first file.
// Such a name is not something the person wrote, and an editor that showed it as the title would show the line twice.
import type { ThreadView } from "@cadenza/app-transport/api";
import type { DraftText } from "./draftTexts.ts";

/** The longest title those servers kept. They counted every part of a joined emoji, so this does too. */
const MAX_TITLE = 200;
/** What servers call one with no word to take a title from. They keep the older word, which older apps look for. */
const UNTITLED = "Untitled canvas";

/** The first line of a text with words, as a title; "" when it has none. */
function firstWords(body: string): string {
  for (const line of body.split("\n")) {
    const words = line.trim().replace(/^#+/, "").trim();
    if (words) return [...words.normalize()].slice(0, MAX_TITLE).join("");
  }
  return "";
}

/** The name the server gives a version of this text when it has no title. */
function borrowedTitle({ body, files }: DraftText): string {
  const words = firstWords(body);
  if (words) return words;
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

/**
 * Whether a note's name is only the first line of the text shown, so a page that showed both would say it twice. Where
 * the server doesn't tell who wrote the title, as to people it was shared with, the words tell.
 */
export function namedByItsText(
  { thread, titled }: Pick<ThreadView, "titled"> & { thread: Pick<ThreadView["thread"], "kind" | "title"> },
  shown: { summary?: string } | undefined,
): boolean {
  if (thread.kind !== "canvas" || titled) return false;
  const words = firstWords(shown?.summary ?? "");
  return !!words && words === thread.title.normalize();
}
