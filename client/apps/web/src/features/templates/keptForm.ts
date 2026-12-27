// What somebody filled in and has not saved, by source and sign-in like every unsent word (app/unsentStore.ts).
import { words } from "../../app/unsentStore.ts";
import { HAD, MARK, markOf, PREFIX, signInAt } from "../../app/unsentWords.ts";
import { lock } from "../artifact/drawing/unsavedDrawings.ts";
import { asLines, fitting, type Field } from "./fields.ts";
import { filesUp } from "./filesUp.ts";
import { keptPlace, newId, PAGE, written, wordsOf, type Alone, type Kept } from "./keptPlace.ts";

/** A page that ended without a word (a crash, a phone that closed it) has its words for others after this long. */
const STALE_MS = 24 * 60 * 60_000;

const blank = (v: unknown): boolean =>
  v === undefined || v === null || v === "" || v === false || (typeof v === "object" && Object.values(v).every(blank));

export type KeptForm = ReturnType<typeof keptForm>;
/** @internal Exported for its tests: a form takes its place with claimForm. */
export function keptForm(source: string, key: string, free = () => {}, alone?: Alone) {
  const place = keptPlace(source, key, alone);
  /** What the form begins with when there was no room for it here. */
  let given: string | undefined;
  let last: Kept = { values: {} };
  let over = false;
  // This browser has no room for what was typed last.
  let unkept = false;
  const clear = () => {
    given = undefined;
    place.clear();
  };
  /** A new form with nothing in it is not kept; one that corrects something is, also when it was emptied. */
  const keep = (form: Kept) => {
    if (over) return;
    last = form;
    unkept = false;
    if (form.was === undefined && blank([form.values, form.title])) clear();
    else if (place.current()) unkept = !place.write(form);
  };
  return {
    clear,
    keep,
    /** Whether what was filled in is only on the screen; tries once more to keep it. */
    loses(): boolean {
      if (unkept) keep(last);
      return unkept && !over && place.current();
    },
    /** What was filled in, to copy. */
    text: (fields: Field[]) => [last.title, asLines(fields, last.values)].filter(Boolean).join("\n"),
    /** Whether it still keeps what is typed: not after end(), nor for another sign-in. */
    keeps: () => !over && place.current(),
    read(fields: Field[]): Kept | undefined {
      const text = place.find() ?? given;
      if (!text) return undefined;
      const form = wordsOf(text);
      return (last = { ...form, values: fitting(fields, form.values) });
    },
    /** Goes on from words that were kept before, here or at a place that is still another's. */
    take(text: string) {
      const there = place.read();
      if (there !== null) place.put(there.replace(/^\{("page":"\w*",)?/, `{"page":"${PAGE}",`));
      last = wordsOf(text);
      given = text;
      unkept = !place.write(last);
    },
    /** The page goes (1), so that others may have the words, or is shown again (0). */
    mark(left: 0 | 1) {
      const own = place.own();
      if (over || !own || !place.current()) return;
      if (place.read() === own) place.put(own.replace(`"left":${1 - left}`, `"left":${left}`));
      else if (!left) keep(last);
    },
    /** A file that was up only after its form was left. */
    late: (name: string, value: unknown) => keep({ ...last, values: { ...last.values, [name]: value }, retry: newId() }),
    ...filesUp(free),
    /** Saved or thrown away: nothing that comes late brings it back. */
    end() {
      clear();
      over = true;
    },
  };
}

const tab = <T>(ask: (s: Storage) => T): T | undefined => {
  try {
    return ask(sessionStorage);
  } catch {
    return undefined; // storage blocked or full: a tab that is loaded again takes any place
  }
};
const MOST = 20;
/** The forms of this tab that hold their place. */
const open = new Map<string, KeptForm>();

/**
 * A place of this tab's own for a form that can be open in several: one where words were left and no tab is open, or a
 * new one. leave() gives it back.
 */
export async function claimForm(source: string, key: string): Promise<KeptForm> {
  const name = words.nameOf(source, "form", key);
  const still = open.get(name);
  if (still?.keeps()) return still;
  if (!navigator.locks) return claimAlone(source, key, name);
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
  for (const place of new Set(order)) {
    const free = await new Promise<(() => void) | undefined>((got) => {
      const done = lock(words.nameOf(source, "form", place), false, (held) => got(held ? () => done() : undefined));
    });
    if (!free) continue;
    tab((s) => s.setItem(HAD + name, place));
    return hold(place, free);
  }
  return hold(key, () => {});
}

/** What this tab remembers of its form where there are no locks. text: the words, for as long as the form is open. */
interface Had {
  by: string;
  place: string;
  page: string;
  text?: string;
}
/** Only for the sign-in it was written under; anybody else's goes. */
function hadOf(at: string, by: string): Had | undefined {
  const had = tab((s) => JSON.parse(s.getItem(at) ?? "null") as Had | null);
  if (had?.by === by) return had;
  tab((s) => s.removeItem(at));
}

window.addEventListener("storage", (e) => {
  if (!e.key?.startsWith(MARK)) return;
  // Signed out in another tab: this one's copy of the words goes too.
  for (const at of tab(Object.keys) ?? [])
    if (at.startsWith(HAD + PREFIX)) hadOf(at, signInAt(markOf(decodeURIComponent(at.slice((HAD + PREFIX).length).split("/")[0] ?? ""))));
});

/**
 * The same without locks (plain HTTP, e.g. a server at home), where nothing says for sure that a tab is still open. So
 * a tab writes only in a place of its own, and takes over only words whose page said that it is gone, that lie there
 * for a day, or that an earlier version of the app kept.
 */
function claimAlone(source: string, key: string, name: string): KeptForm {
  const by = signInAt(markOf(source));
  const at = HAD + name;
  const place = () => `${key}~${newId()}`;
  const there = words
    .all(source, "form")
    .filter(([k]) => k === key || k.startsWith(`${key}~`))
    .map(([k, text]) => ({ place: k, text, ...written(text) }));
  const had = hadOf(at, by);
  const free = there
    .filter(({ page, left, at: when = 0 }) => !page || left || when < Date.now() - STALE_MS)
    .sort((a, b) => (b.at ?? 0) - (a.at ?? 0));
  const back = had && free.find((k) => k.place === had.place && k.page === had.page);
  // Its place is another's by now, or a copy of this tab was made: its own words go on somewhere else.
  const from = back ?? (had?.text ? { place: place(), text: had.text } : free[0]);

  const goes = () => form.mark(1);
  const comes = (e: PageTransitionEvent) => {
    if (e.persisted) form.mark(0);
  };
  const remember = (where: string, text?: string) =>
    tab((s) => s.setItem(at, JSON.stringify({ by, place: where, page: PAGE, text } satisfies Had)));
  const form = keptForm(
    source,
    from?.place ?? place(),
    () => {
      if (open.get(name) === form) open.delete(name);
      window.removeEventListener("pagehide", goes);
      window.removeEventListener("pageshow", comes);
      goes();
      // Not the words: whoever takes them now has them.
      const mine = hadOf(at, by);
      if (mine) remember(mine.place);
    },
    { place, kept: remember },
  );
  if (from) form.take(from.text);
  window.addEventListener("pagehide", goes);
  window.addEventListener("pageshow", comes);
  open.set(name, form);
  return form;
}
