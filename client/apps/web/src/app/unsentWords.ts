// Forgetting the words this browser keeps that were not sent or saved yet. They go when the person signs out of their
// source, or when someone else signs in; a sign-in that only ran out keeps them, for the same person. This part is in the
// first load; unsentStore.ts keeps and reads them.
import { read, write } from "./kept.ts";

/** This server, where the others are named by their id. */
export const HOME = "home";

export const PREFIX = "cadenza.unsent/";
const MARK = "cadenza.unsent-mark/";
/** Half-written answers of a tab opened before 0.3.5. */
export const OLD_ANSWERS = "cadenza.answer.";

export const placeOf = (source: string) => `${PREFIX}${encodeURIComponent(source)}/`;

function names(storage: () => Storage, prefix: string): string[] {
  try {
    return Object.keys(storage()).filter((k) => k.startsWith(prefix));
  } catch {
    return []; // storage blocked: nothing is kept
  }
}
export const kept = (prefix: string) => names(() => localStorage, prefix);

/** Counted here too, for a browser that blocks storage: per source, and under "" for all of them. */
const forgotten = new Map<string, number>();
const times = (source: string) => forgotten.get(source) ?? 0;

/** A mark that changes when a source's words are forgotten: words that belong to an earlier one are not kept any more. */
export const markOf = (source: string) => [read(MARK), read(MARK + encodeURIComponent(source)), times(""), times(source)].join("/");

export const oldAnswers = () => names(() => sessionStorage, OLD_ANSWERS);

export function dropOldAnswers(): void {
  for (const k of oldAnswers()) sessionStorage.removeItem(k);
}

/** Forgets what was written for one source, or for all of them. */
export function forgetWords(source = ""): void {
  // First: another tab that hears of the words going must already see that they were forgotten.
  write(MARK + encodeURIComponent(source), Math.random().toString(36));
  forgotten.set(source, times(source) + 1);
  for (const k of kept(source ? placeOf(source) : PREFIX)) write(k, null);
  if (!source || source === HOME) dropOldAnswers();
}

const listeners = new Set<() => void>();

/** Calls f when canvas text could not be saved as its editor closed. Returns the unsubscribe. */
export function onUnsaved(f: () => void): () => void {
  listeners.add(f);
  return () => void listeners.delete(f);
}

export const unsavedKept = () => listeners.forEach((f) => f());

const waits = (kind: string) => kept(PREFIX).some((k) => k.split("/")[2] === kind);

/** Whether canvas text waits to be saved, in any source. */
export const hasUnsaved = () => waits("draft");

/** Whether text of a canvas that saves itself waits to be sent, in any source. */
export const hasUnsentNotes = () => waits("note");
