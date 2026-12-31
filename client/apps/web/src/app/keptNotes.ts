// Note text the server has not confirmed, kept in this browser so that closing the tab, a dead connection or a server
// that is away never loses it. One entry per open editor, on the shelf for words that were not sent (unsentStore.ts): it
// goes with them when the person signs out or someone else signs in.
import { useMemo, useSyncExternalStore } from "react";
import { words } from "./unsentStore.ts";
import { markOf, signInAt } from "./unsentWords.ts";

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

const changed = new Set<() => void>();
const tell = () => changed.forEach((f) => f());

/** Calls f when a text is kept or forgotten, in any tab. Returns the unsubscribe. */
function onKeptNotes(f: () => void): () => void {
  const elsewhere = (e: StorageEvent) => (!e.key || e.key.includes("/note/")) && f();
  changed.add(f);
  window.addEventListener("storage", elsewhere);
  return () => {
    changed.delete(f);
    window.removeEventListener("storage", elsewhere);
  };
}

/** Words written in somebody else's note that it doesn't take any more. */
export interface ClosedNote {
  artifactId: string;
  title: string;
  /** Whose note it is. */
  owner: { handle: string; name: string };
  at: number;
}

interface MaybeClosed {
  closed?: boolean;
  text: { title: string };
  state: { artifactId?: string; member?: ClosedNote["owner"] };
}

function closedNotes(scope: string): ClosedNote[] {
  return unsentNotes<MaybeClosed>(scope).flatMap(({ entry: { at, kept } }) => {
    const { artifactId, member: owner } = kept.state;
    return kept.closed && artifactId && owner ? [{ artifactId, title: kept.text.title, owner, at }] : [];
  });
}

/** The ones of a source, the newest first and each note once. */
export function useClosedNotes(scope: string): ClosedNote[] {
  const now = useSyncExternalStore(onKeptNotes, () => JSON.stringify(closedNotes(scope)));
  return useMemo(() => {
    const list = (JSON.parse(now) as ClosedNote[]).reverse();
    return list.filter((n, i) => list.findIndex((m) => m.artifactId === n.artifactId) === i);
  }, [now]);
}

/**
 * Gives what is stored now; undefined when the browser refused: storage blocked or full. mark: the editor's, whose
 * sign-in the text belongs to.
 */
export function keepUnsentNote(editor: string, entry: UnsentNote, mark = markOf(entry.scope)): string | undefined {
  // Reserve the flag while there is room for the words: a refusal must be stored also when the browser is full by then.
  const keptNote = entry.kept as Partial<MaybeClosed>;
  const stored = JSON.stringify(keptNote.state?.member ? { ...entry, kept: { closed: false, ...keptNote } } : entry);
  const kept = words.keep(entry.scope, "note", editor, stored, signInAt(mark));
  tell();
  return kept ? stored : undefined;
}

/** What is stored for one editor now, as it is there. @internal Exported for its tests. */
export const storedNote = (scope: string, editor: string): string | undefined => words.read(scope, "note", editor) ?? undefined;

/**
 * Forgets a kept text while it is still `stored`: one written since is newer than what was sent. Another tab can write
 * between the two steps, so without Web Locks each write has a name of its own (noteSession.ts).
 */
export function dropUnsentNote(scope: string, editor: string, stored: string | undefined): void {
  if (stored === undefined || storedNote(scope, editor) !== stored) return;
  words.drop(scope, "note", editor);
  tell();
}

/** Forgets an editor's kept text. Gives how to keep it again. */
export function takeUnsentNote(scope: string, editor: string, mark: string): () => void {
  const was = unsentNote(scope, editor);
  dropUnsentNote(scope, editor, was?.stored);
  return () => void (was && keepUnsentNote(editor, was.entry, mark));
}

function read<T>(stored: string | undefined): UnsentNote<T> | undefined {
  try {
    const entry = JSON.parse(stored ?? "null") as UnsentNote<T> | null;
    return entry?.kept ? entry : undefined;
  } catch {
    return undefined; // not ours to read
  }
}

/** One editor's kept text now. A list of them is old as soon as something was waited for. */
export function unsentNote<T>(scope: string, editor: string): { stored: string; entry: UnsentNote<T> } | undefined {
  const stored = storedNote(scope, editor);
  const entry = read<T>(stored);
  return stored !== undefined && entry ? { stored, entry } : undefined;
}

/** Every kept text of one source, the oldest first. */
export function unsentNotes<T>(scope: string): { editor: string; entry: UnsentNote<T> }[] {
  const out: { editor: string; entry: UnsentNote<T> }[] = [];
  for (const [editor, raw] of words.all(scope, "note")) {
    const entry = read<T>(raw);
    if (entry) out.push({ editor, entry });
  }
  return out.sort((a, b) => a.entry.at - b.entry.at);
}
