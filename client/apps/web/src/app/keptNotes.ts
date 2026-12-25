// Canvas text the server has not confirmed, kept in this browser so that closing the tab, a dead connection or a server
// that is away never loses it. One entry per open editor, on the shelf for words that were not sent (unsentStore.ts): it
// goes with them when the person signs out or someone else signs in.
import { words } from "./unsentStore.ts";
import { markOf } from "./unsentWords.ts";

/** What is stored: the text as JSON, opaque here: noteSession.ts knows it. */
export interface UnsentNote<T = unknown> {
  /** The source it was typed for. */
  scope: string;
  /** The note: "a:<artifact>" or "d:<draft>". */
  note: string;
  /** The text, and the editor's hold on the server's note to go on from. */
  kept: T;
  at: number;
  /** Who typed it, on another source. */
  owner?: string;
}

/** What an editor remembers when it opens, to know later that the text of its source was forgotten since. */
export const forgottenMark = markOf;

const left = new Set<() => void>();

/** Calls f when an editor closed with text the server has not got. Returns the unsubscribe. */
export function onNoteLeft(f: () => void): () => void {
  left.add(f);
  return () => void left.delete(f);
}

export const noteLeft = () => left.forEach((f) => f());

/** False when the browser refused: storage blocked or full. */
export function keepUnsentNote(editor: string, entry: UnsentNote): boolean {
  return words.keep(entry.scope, "note", editor, JSON.stringify(entry));
}

export function dropUnsentNote(scope: string, editor: string): void {
  words.drop(scope, "note", editor);
}

/** Every kept text of one source, the oldest first. */
export function unsentNotes<T>(scope: string): { editor: string; entry: UnsentNote<T> }[] {
  const out: { editor: string; entry: UnsentNote<T> }[] = [];
  for (const [editor, raw] of words.all(scope, "note")) {
    try {
      const entry = JSON.parse(raw) as UnsentNote<T> | null;
      if (entry?.kept) out.push({ editor, entry });
    } catch {
      /* not ours to read */
    }
  }
  return out.sort((a, b) => a.entry.at - b.entry.at);
}
