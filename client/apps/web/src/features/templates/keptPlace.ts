// The place in this browser where the words of one form stand, and what stands there. Its longest numbers stand there as
// the JSON numbers they are: a tab with an earlier version of the app reads them as it always did.
import { readJson, writeJson } from "@cadenza/app-transport";
import { words } from "../../app/unsentStore.ts";
import { markOf, signInAt } from "../../app/unsentWords.ts";
import type { Values } from "./fields.ts";

export interface Kept {
  values: Values;
  title?: string;
  /** The id a page or a version is asked for under: sent again, it finds what the first try made. */
  retry?: string;
  /** A version was asked for and nobody knows whether it was made: on which one, and where a new block was put. */
  tried?: { base: number; at: number };
  /** The part as it stood when somebody began to correct it. */
  was?: string;
}
export const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");

/** This page, among the tabs of a browser without locks. */
export const PAGE = newId();
/** What stands before the words where tabs have no locks: the page that writes them, when, and whether it is gone. */
interface Writer {
  page?: string;
  left?: 0 | 1;
  at?: number;
}
export const written = (text: string) => readJson(text) as Kept & Writer & { wasExact?: string };
export const wordsOf = (text: string): Kept => {
  const { page: _, left: __, at: ___, wasExact, ...form } = written(text);
  return { ...form, ...(wasExact && { was: wasExact }) };
};
/** The part as it stood, as an earlier version keeps and compares it: with plain numbers. */
export const plainly = (was: string) => JSON.stringify(JSON.parse(writeJson(JSON.parse(was))));
function textOf(form: Kept & Writer): string {
  const was = form.was && plainly(form.was);
  return writeJson(was === form.was ? form : { ...form, was, wasExact: form.was });
}

/** Without locks: another place, for when somebody else writes in this one, and who hears what was kept where. */
export interface Alone {
  place: () => string;
  kept: (place: string, text?: string) => void;
}

export function keptPlace(source: string, key: string, alone?: Alone) {
  const mark = markOf(source);
  const current = () => markOf(source) === mark;
  // What this form found or kept last. A tab without locks can have put its own words there since.
  let own = words.read(source, "form", key);
  const clear = () => {
    if (!current()) return;
    if (words.read(source, "form", key) === own) words.drop(source, "form", key);
    alone?.kept(key);
  };
  const write = (form: Kept): boolean => {
    if (!alone) return put(textOf(form));
    const there = words.read(source, "form", key);
    if (there !== null && written(there).page !== PAGE) key = alone.place();
    // First, so that mark() finds its own "left" and no field's.
    const text = textOf({ page: PAGE, left: 0, at: Date.now(), ...form });
    alone.kept(key, text);
    return put(text);
  };
  const put = (text: string): boolean => {
    const kept = words.keep(source, "form", key, text, signInAt(mark));
    if (kept) own = text;
    return kept;
  };
  return {
    clear,
    write,
    put,
    /** Whether the sign-in it was opened under still holds. */
    current,
    own: () => own,
    read: () => words.read(source, "form", key),
    /** Reads what stands there, as what this form goes on from. */
    find: () => (own = words.read(source, "form", key)),
  };
}
