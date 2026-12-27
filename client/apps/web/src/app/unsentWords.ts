// Forgetting the words this browser keeps that were not sent or saved yet. They go when the person signs out of their
// source, or when someone else signs in; a sign-in that only ran out keeps them, for the same person. This part is in the
// first load; unsentStore.ts keeps and reads them.
import { read, write } from "./kept.ts";

/** This server, where the others are named by their id. */
export const HOME = "home";

export const PREFIX = "cadenza.unsent/";
export const MARK = "cadenza.unsent-mark/";
/** The place a tab had for a form (keptForm.ts), for when it is loaded again; without locks also its words. In the tab's own storage. */
export const HAD = "cadenza.form/";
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

/**
 * The sign-in a source's words are written under: random ids, new each time they are forgotten, which all tabs see. What
 * is kept carries it (unsentStore.ts), so a tab that writes as another one forgets leaves nothing for the next person.
 */
function signInOf(source: string): string {
  try {
    return [MARK, MARK + encodeURIComponent(source)].map((k) => localStorage.getItem(k)).join("/");
  } catch {
    return UNKNOWN;
  }
}

/** The marks can't be read: not the same as none, which is a sign-in of its own, and nothing is kept or read for it. */
export const UNKNOWN = "?";

/** The sign-in, first in the JSON of what is kept. In a list, so that a tab of an older version doesn't take it for an answer's words. */
const BY = /^\{"by":\["([^"]*)"\],?/;
export const signed = (text: string, by: string) =>
  text.startsWith("{") ? `{"by":["${by}"]${text === "{}" ? "" : ","}${text.slice(1)}` : text;

/**
 * What is kept under a name for the sign-in there is now; one that names none is from an older version. Another
 * sign-in's is as good as not there, and stays: only forgetting and a send that arrived delete.
 */
export function readOwn(source: string, name: string): string | null {
  const text = read(name);
  const by = text && BY.exec(text);
  if (!by) return text;
  return by[1] !== UNKNOWN && by[1] === signInOf(source) ? text.replace(BY, "{") : null;
}

/** A mark that changes when a source's words are forgotten: words that belong to an earlier one are not kept any more. */
export const markOf = (source: string) => [signInOf(source), times(""), times(source)].join(" ");

/** The sign-in a mark was taken under. */
export const signInAt = (mark: string) => mark.split(" ")[0] ?? "";

export const oldAnswers = () => names(() => sessionStorage, OLD_ANSWERS);

export function dropOldAnswers(): void {
  for (const k of oldAnswers()) sessionStorage.removeItem(k);
}

/** Forgets what was written for one source, or for all of them. */
export function forgetWords(source = ""): void {
  // First: another tab that hears of the words going must already see that they were forgotten.
  const id = Math.random().toString(36);
  write(MARK + encodeURIComponent(source), id);
  forgotten.set(source, times(source) + 1);
  for (const k of kept(source ? placeOf(source) : PREFIX)) write(k, null);
  // A full browser takes it only now.
  if (read(MARK + encodeURIComponent(source)) !== id) write(MARK + encodeURIComponent(source), id);
  for (const k of names(() => sessionStorage, HAD + (source ? placeOf(source) : PREFIX))) sessionStorage.removeItem(k);
  if (!source || source === HOME) dropOldAnswers();
}

const listeners = new Set<() => void>();

/** Calls f when canvas text could not be saved as its editor closed. Returns the unsubscribe. */
export function onUnsaved(f: () => void): () => void {
  listeners.add(f);
  return () => void listeners.delete(f);
}

export const unsavedKept = () => listeners.forEach((f) => f());

/** Whether an artifact's drawing, or one inside a note, has changes that wait here. */
export function drawingWaits(source: string, artifact: string): boolean {
  const name = `${placeOf(source)}drawing/${artifact}`;
  return kept(name).some((k) => (k === name || k[name.length] === "/") && readOwn(source, k) !== null);
}

const waits = (kind: string) =>
  kept(PREFIX).some((k) => {
    const [, source, of] = k.split("/");
    return of === kind && readOwn(decodeURIComponent(source ?? ""), k) !== null;
  });

/** Whether canvas text waits to be saved, in any source. */
export const hasUnsaved = () => waits("draft");

/** Whether text of a canvas that saves itself waits to be sent, in any source. */
export const hasUnsentNotes = () => waits("note");
