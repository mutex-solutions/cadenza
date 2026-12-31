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

/**
 * The servers that said their id at a source's address, "first now". A server set up anew there has another id, and what
 * was written for the one before is not for it: each has a place of its own, and nothing moves. The first keeps the place
 * words had before servers had ids.
 */
export const SERVERS = "cadenza.server/";
/** As this page found them: it goes on in the place it opened with, wherever another tab signs in since. @internal */
export const servers = new Map([[HOME, read(SERVERS + HOME) ?? ""]]);
const known = (source: string) => {
  if (!servers.has(source)) servers.set(source, read(SERVERS + source) ?? "");
  return servers.get(source) ?? "";
};
/** The same as every tab knows them now. */
const knownNow = (source: string) => read(SERVERS + source) ?? known(source);

/** Whether another server than the last one answers at the source's address. One that says no id is taken for the same. */
const differs = (pair: string, id?: string) => !!id && !!pair && pair.split(" ")[1] !== id.slice(0, 16);
export const isAnother = (source: string, id?: string) => differs(knownNow(source), id);
/** Another tab may already know the new server while this page still has the old one's words. */
export const behind = (source: string, id?: string) => differs(known(source), id);

/** This page goes on at the server with this id. */
export function noteServer(source: string, id?: string): void {
  if (!id) return;
  const now = id.slice(0, 16);
  servers.set(source, `${knownNow(source).split(" ")[0] || now} ${now}`);
  write(SERVERS + source, known(source));
}

/** A source's name also stands for the place of its server now; "<source>|<id>" names another's, "<source>|" the first one's. */
function at(name: string): string {
  if (name.includes("|")) return name.replace(/\|$/, "");
  const [first, now] = known(name).split(" ");
  return !now || now === first ? name : `${name}|${now}`;
}
export const bare = (name: string) => name.split("|")[0] ?? "";

export const placeOf = (name: string) => `${PREFIX}${encodeURIComponent(at(name))}/`;

/** The name of the place a kept key is in: just the source's when it is the one in use. */
export function nameOfPlace(key: string): string {
  const name = decodeURIComponent(key.slice(PREFIX.length).split("/")[0] ?? "");
  return at(bare(name)) === name ? bare(name) : name.includes("|") ? name : `${name}|`;
}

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
    return [MARK, MARK + encodeURIComponent(bare(source))].map((k) => localStorage.getItem(k)).join("/");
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

/**
 * A mark that changes when a source's words are forgotten, or another server is there: words that belong to an earlier one
 * are not kept any more.
 */
export const markOf = (source: string) =>
  [signInOf(source) + at(source).slice(bare(source).length), times(""), times(bare(source))].join(" ");

/** The sign-in a mark was taken under, and after a "|" the server when it is not the first. */
export const signInAt = (mark: string) => mark.split(" ")[0] ?? "";

export const oldAnswers = () => names(() => sessionStorage, OLD_ANSWERS);

export function dropOldAnswers(): void {
  for (const k of oldAnswers()) sessionStorage.removeItem(k);
}

/** Forgets what was written for one source, or for all of them, at every server that was there. */
export function forgetWords(source = ""): void {
  // First: another tab that hears of the words going must already see that they were forgotten.
  const id = Math.random().toString(36);
  write(MARK + encodeURIComponent(source), id);
  forgotten.set(source, times(source) + 1);
  const its = (k: string) => !source || bare(nameOfPlace(k)) === source;
  for (const k of kept(PREFIX)) if (its(k)) write(k, null);
  // A full browser takes it only now.
  if (read(MARK + encodeURIComponent(source)) !== id) write(MARK + encodeURIComponent(source), id);
  for (const k of names(() => sessionStorage, HAD + PREFIX)) if (its(k.slice(HAD.length))) sessionStorage.removeItem(k);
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
  const all = `${placeOf(source)}drawing/`;
  const name = all + artifact;
  if (kept(name).some((k) => (k === name || k[name.length] === "/") && readOwn(source, k) !== null)) return true;
  // Without tab locks a new drawing's later strokes wait where it was kept, also once it is stored.
  if (navigator.locks) return false;
  return [`${all}new`, ...kept(`${all}copy/`)].some((k) => readOwn(source, k)?.includes(`"id":"${artifact}"`));
}

const waits = (kind: string) =>
  kept(PREFIX).some((k) => {
    const source = nameOfPlace(k);
    return !source.includes("|") && k.startsWith(`${placeOf(source)}${kind}/`) && readOwn(source, k) !== null;
  });

/** Whether canvas text waits to be saved, in any source. */
export const hasUnsaved = () => waits("draft");

/** Whether text of a canvas that saves itself waits to be sent, in any source. */
export const hasUnsentNotes = () => waits("note");
