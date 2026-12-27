// What somebody filled in and has not saved, by source and sign-in like every unsent word (app/unsentStore.ts).
import { words } from "../../app/unsentStore.ts";
import { markOf, signInAt } from "../../app/unsentWords.ts";
import { lock } from "../artifact/drawing/unsavedDrawings.ts";
import { fitting, type Field, type Values } from "./fields.ts";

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

const blank = (v: unknown): boolean =>
  v === undefined || v === null || v === "" || v === false || (typeof v === "object" && Object.values(v).every(blank));

export type KeptForm = ReturnType<typeof keptForm>;
/** @internal Exported for its tests: a form takes its place with claimForm. */
export function keptForm(source: string, key: string, free = () => {}) {
  const mark = markOf(source);
  const current = () => markOf(source) === mark;
  // What this form found or kept last. A tab without locks can have put its own words there since.
  let own = words.read(source, "form", key);
  let last: Kept = { values: {} };
  let over = false;
  let left = false;
  // Files on their way up, and what waits for the last of them.
  let files = 0;
  let waiting: (() => void)[] = [];
  const clear = () => {
    if (current() && words.read(source, "form", key) === own) words.drop(source, "form", key);
  };
  /** A new form with nothing in it is not kept; one that corrects something is, also when it was emptied. */
  const keep = (form: Kept) => {
    if (over) return;
    last = form;
    if (form.was === undefined && blank([form.values, form.title])) clear();
    else if (current()) {
      const text = JSON.stringify(form);
      if (words.keep(source, "form", key, text, signInAt(mark))) own = text;
    }
  };
  return {
    clear,
    keep,
    /** Whether it still keeps what is typed: not after end(), nor for another sign-in. */
    keeps: () => !over && current(),
    read(fields: Field[]): Kept | undefined {
      const text = (own = words.read(source, "form", key));
      if (!text) return undefined;
      const form = JSON.parse(text) as Kept;
      return (last = { ...form, values: fitting(fields, form.values) });
    },
    /** A file that was up only after its form was left. */
    late: (name: string, value: unknown) => keep({ ...last, values: { ...last.values, [name]: value }, retry: newId() }),
    busy(delta: number) {
      files += delta;
      if (files) return;
      for (const go of waiting) go();
      waiting = [];
      if (left) free();
    },
    /** The form is gone from the screen. Its place stays taken until its files are up. */
    leave() {
      left = true;
      if (!files) free();
    },
    /** It is open again. Resolves once the files of the time before are up; undefined when none is on its way. */
    back(): Promise<void> | undefined {
      left = false;
      return files ? new Promise((done) => waiting.push(done)) : undefined;
    },
    /** Saved or thrown away: nothing that comes late brings it back. */
    end() {
      clear();
      over = true;
    },
  };
}

/** The place a tab had for a form, for when it is loaded again. */
const HAD = "cadenza.form/";
const tab = <T>(ask: (s: Storage) => T): T | undefined => {
  try {
    return ask(sessionStorage);
  } catch {
    return undefined; // storage blocked: a tab that is loaded again takes any place
  }
};
const MOST = 20;
/** The forms of this tab that hold their place. */
const open = new Map<string, KeptForm>();

/**
 * A place of this tab's own for a form that can be open in several: one where words were left and no tab is open, or a
 * new one. Without locks (plain HTTP) all tabs share one. leave() gives it back.
 */
export async function claimForm(source: string, key: string): Promise<KeptForm> {
  const name = words.nameOf(source, "form", key);
  const still = open.get(name);
  if (still?.keeps()) return still;
  const had = tab((s) => s.getItem(HAD + name));
  const hold = (place: string, free: () => void) => {
    const form = keptForm(source, place, () => {
      if (open.get(name) === form) open.delete(name);
      free();
    });
    open.set(name, form);
    return form;
  };
  const places = [key, ...Array.from({ length: MOST }, (_, i) => `${key}~${i + 2}`)];
  const left = places.filter((p) => words.read(source, "form", p) !== null);
  const order = [...places.filter((p) => p === had && left.includes(p)), ...left, ...places];
  for (const place of navigator.locks ? new Set(order) : []) {
    const free = await new Promise<(() => void) | undefined>((got) => {
      const done = lock(words.nameOf(source, "form", place), false, (held) => got(held ? () => done() : undefined));
    });
    if (!free) continue;
    tab((s) => s.setItem(HAD + name, place));
    return hold(place, free);
  }
  return hold(key, () => {});
}
