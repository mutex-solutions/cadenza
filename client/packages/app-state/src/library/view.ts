// What one library shows and in which order. A quiet answer changes rows where they stand; only a sort makes the order new.
import type { LibraryCounts, LibraryItem, LibraryPage, LibrarySessionCount } from "@cadenza/app-transport/api";
import { BOX_ROWS, boxKey, olderKey } from "./boxKeys.ts";
import { dayBoxes, NEEDS_YOU, rowsOfBox, spotsFor, type Spots } from "./spots.ts";
import type { GroupBy } from "./filters.ts";
import { starredRows } from "./starred.ts";

/** A session without news for this long folds, unless something in it needs you. */
const OLD_AFTER_MS = 3 * 24 * 3600_000;

/** What the server answered: its pages in its order, and what further requests brought. */
export interface Fresh {
  pages: LibraryItem[];
  next?: string;
  counts?: LibraryCounts;
  /** The server still reads older artifacts: this search may miss text in them. */
  stillReading?: boolean;
  /** By session id; undefined from a server that doesn't count sessions. */
  sessions?: Record<string, LibrarySessionCount>;
  /** Starred rows further down than the pages go. */
  starred: LibraryItem[];
  /** Rows that need you, further down than the pages go. */
  needing: LibraryItem[];
  /** By box: rows further down than the pages go, fetched for that box alone. */
  rest: Record<string, LibraryItem[]>;
  /** The boxes whose every row is here. */
  whole: string[];
  /** The boxes whose rows arrived while these pages were on their way: older than what the pages say, maybe. */
  unsure: string[];
}

export interface LibraryView extends Fresh {
  /** The rows shown, in the order they keep. */
  items: LibraryItem[];
  /** New rows, behind the New button. */
  waiting: LibraryItem[];
  /** Rows under Needs you that no longer do: they keep their place, as Done. */
  done: readonly string[];
  /** Rows that needed you since the order was made: they show beyond the five of their box, answered or not. */
  asked: readonly string[];
  /** Where each row stands by date. */
  spots: Spots;
  /** The sessions in the order they keep, and those that were old when they were placed. */
  places: readonly string[];
  old: readonly string[];
  /** The order Starred keeps. */
  stars: readonly string[];
  /** By box: how many rows are open (sessions, for an "Older sessions" line); 0 is folded. */
  opened: Readonly<Record<string, number>>;
  /** By box: goes up each time its further rows arrive. */
  brought: Readonly<Record<string, number>>;
  /** By box: how many rows it had when the last try to fetch more of them failed. */
  missed: Readonly<Record<string, number>>;
  /** The artifact you have open, when its row isn't among those loaded. */
  open?: LibraryItem;
  /** Goes up with each sort. */
  turn: number;
}

export const EMPTY_VIEW: LibraryView = {
  pages: [],
  starred: [],
  needing: [],
  rest: {},
  whole: [],
  unsure: [],
  items: [],
  waiting: [],
  done: [],
  asked: [],
  spots: {},
  places: [],
  old: [],
  stars: [],
  opened: {},
  brought: {},
  missed: {},
  turn: 0,
};

/** No rows of a server that doesn't know the filter; what it counts of its library stays. */
export const olderView = (had: LibraryView): LibraryView => ({
  ...EMPTY_VIEW,
  turn: had.turn,
  counts: had.counts && { ...had.counts, matching: 0 },
});

/** Whether a comes after b in the server's order: an older change, then the lower id. */
export function olderThan(a: LibraryItem, b: LibraryItem): boolean {
  return a.updated_at < b.updated_at || (a.updated_at === b.updated_at && a.id < b.id);
}

/** Whether the pages end among recent work: what follows can be another computer's, not only old sessions. */
export function endsRecent(v: LibraryView, now: number): boolean {
  const end = v.next ? v.pages.at(-1) : undefined;
  return !!end && now - end.updated_at < OLD_AFTER_MS;
}

function withoutFound(items: LibraryItem[]): LibraryItem[] {
  if (!items.some((it) => it.found)) return items;
  return items.map((it) => {
    if (!it.found) return it;
    const { found: _, ...row } = it;
    return row;
  });
}

/** The rows without where a search found its words: what they say until the answer to another search is here. */
export function forgetFound(v: LibraryView): LibraryView {
  return {
    ...v,
    pages: withoutFound(v.pages),
    items: withoutFound(v.items),
    waiting: withoutFound(v.waiting),
    starred: withoutFound(v.starred),
    needing: withoutFound(v.needing),
    rest: Object.fromEntries(Object.entries(v.rest).map(([key, rows]) => [key, withoutFound(rows)])),
  };
}

/** The order of Starred with stars it doesn't have yet at its end. */
function withStars(v: LibraryView, starred = v.starred): readonly string[] {
  const more = starredRows(v.items, starred).filter((i) => !v.stars.includes(i.id));
  return more.length ? [...v.stars, ...more.map((i) => i.id)] : v.stars;
}

/** The search a view answers may miss text: a source shown says that it still reads older artifacts. */
export function stillReading(q: string, views: readonly (LibraryView | undefined)[]): boolean {
  return !!q.trim() && views.some((v) => v?.stillReading);
}

/** The view with the starred rows that lie further down than the pages. */
export function addStarred(v: LibraryView, starred: LibraryItem[]): LibraryView {
  return { ...v, starred, stars: withStars(v, starred) };
}

/** Whether something in a session waits for you. */
function sessionNeeds(v: LibraryView, id: string): boolean {
  const c = v.sessions?.[id];
  return c ? c.needs_you > 0 : [...v.items, ...v.waiting, ...v.starred].some((r) => r.session_id === id && r.needs_you);
}

/**
 * Gives sessions seen for the first time their place, and says which of them are old. An old one that starts to need
 * you is old no more; it keeps its place.
 */
function placed(v: LibraryView, now: number): LibraryView {
  const places = [...v.places];
  const asks = v.old.filter((id) => sessionNeeds(v, id));
  const old = v.old.filter((id) => !asks.includes(id));
  const opened = { ...v.opened };
  for (const id of asks) if (!opened[`s:${id}`]) delete opened[`s:${id}`];
  const have = new Set(places);
  const all = [...v.items, ...v.starred];
  for (const it of v.items) {
    const id = it.session_id;
    if (!id || it.starred || have.has(id)) continue;
    have.add(id);
    places.push(id);
    const rows = all.filter((r) => r.session_id === id);
    if (!sessionNeeds(v, id) && rows.every((r) => now - r.updated_at >= OLD_AFTER_MS)) old.push(id);
  }
  const asked = [...new Set([...v.asked, ...v.items.filter((i) => i.needs_you).map((i) => i.id)])];
  const spots = spotsFor(v.spots, [...all, ...v.needing]);
  return { ...v, asked, spots, places, old, opened, stars: withStars(v) };
}

/** Everything loaded, in the server's order, with every box back to five rows. */
export function sortView(v: LibraryView, now: number): LibraryView {
  const have = new Set(v.pages.map((i) => i.id));
  const items = [...v.pages, ...Object.values(v.rest).flatMap((rows) => rows.filter((i) => !have.has(i.id)))];
  const stars = starredRows(items, v.starred).map((i) => i.id);
  return placed(
    { ...v, items, stars, waiting: [], done: [], asked: [], spots: {}, places: [], old: [], opened: {}, missed: {}, turn: v.turn + 1 },
    now,
  );
}

export interface HoldOptions {
  now: number;
  /** Under Needs you, a row that no longer does stays as Done. */
  need: boolean;
  /** What you archived or deleted yourself, and what the server no longer has: gone at once. */
  gone?: ReadonlySet<string>;
  /** What you wrote or brought back yourself: shown at once. */
  back?: ReadonlySet<string>;
  /** The groups on screen, "none" for one flat list: where such a row belongs. Default by client. */
  by?: GroupBy;
}

/** A row nothing waits on any more. */
function finished(it: LibraryItem): LibraryItem {
  return {
    ...it,
    needs_you: false,
    open_questions: 0,
    review_mentions: undefined,
    wants_ok: undefined,
    wants_read: undefined,
    wants_publish: undefined,
    status: it.status === "ready" ? "active" : it.status,
  };
}

/** Puts a row that came back before the row that follows it in its box (in a flat list, of all rows), or last. */
function putBack(items: LibraryItem[], it: LibraryItem, by: GroupBy): void {
  const at = items.findIndex((i) => (by === "none" || boxKey(i, by) === boxKey(it, by)) && olderThan(i, it));
  items.splice(at < 0 ? items.length : at, 0, it);
}

/** The view after a quiet answer: rows, sessions and boxes keep their place, new rows wait. */
export function holdView(v: LibraryView, fresh: Fresh, o: HoldOptions): LibraryView {
  const have = new Map([...Object.values(fresh.rest).flat(), ...fresh.pages].map((i) => [i.id, i]));
  for (const id of o.gone ?? []) have.delete(id);
  const items: LibraryItem[] = [];
  const done: string[] = [];
  for (const it of v.items) {
    const now = have.get(it.id);
    if (now) {
      items.push(now);
      if (o.by === "date" && v.spots[it.id] === NEEDS_YOU && !now.needs_you) done.push(it.id);
    } else if (o.need && !o.gone?.has(it.id)) {
      items.push(finished(it));
      done.push(it.id);
    }
  }
  const known = new Set([...v.items, ...v.waiting, ...v.starred, ...v.needing].map((i) => i.id));
  const shown = new Set(v.items.map((i) => i.id));
  const waits = new Set(v.waiting.map((i) => i.id));
  const end = v.next ? v.pages.at(-1) : undefined;
  const waiting: LibraryItem[] = [];
  for (const it of have.values()) {
    if (shown.has(it.id)) continue;
    if (o.back?.has(it.id)) putBack(items, it, o.by ?? "client");
    else if (waits.has(it.id)) waiting.push(it);
    // Known from Starred or Needs you, or further down than the pages went.
    else if (known.has(it.id) || (end && olderThan(it, end))) items.push(it);
    else waiting.push(it);
  }
  waiting.sort((a, b) => (olderThan(a, b) ? 1 : -1));
  const pages = fresh.pages.filter((i) => !o.gone?.has(i.id));
  const open = v.open && !o.gone?.has(v.open.id) ? (have.get(v.open.id) ?? v.open) : undefined;
  const next = { ...v, ...fresh, pages, items, waiting, done, open, missed: {} };
  return items.length ? placed(next, o.now) : sortView(next, o.now);
}

/** The view with the next page under what it shows. */
export function addPage(v: LibraryView, page: LibraryPage, now: number): LibraryView {
  const have = new Set(v.pages.map((i) => i.id));
  const pages = [...v.pages, ...page.items.filter((i) => !have.has(i.id))];
  const shown = new Set([...v.items, ...v.waiting].map((i) => i.id));
  const items = [...v.items, ...page.items.filter((i) => !shown.has(i.id))];
  return placed({ ...v, pages, items, next: page.next || undefined, sessions: withSessions(v.sessions, page) }, now);
}

/** The view with the rows of one box that lie further down than the pages. */
export function addRest(v: LibraryView, key: string, rows: LibraryItem[], whole: boolean, now: number): LibraryView {
  const have = new Set([...v.items, ...v.waiting].map((i) => i.id));
  const more = rows.filter((i) => !have.has(i.id));
  // Above the end of the pages and not among them: it came after they did, so it waits like any new row.
  const end = v.next ? v.pages.at(-1) : undefined;
  const isNew = (i: LibraryItem) => !!end && olderThan(end, i) && !v.starred.some((s) => s.id === i.id);
  return placed(
    {
      ...v,
      items: [...v.items, ...more.filter((i) => !isNew(i))],
      waiting: [...v.waiting, ...more.filter(isNew)].sort((a, b) => (olderThan(a, b) ? 1 : -1)),
      rest: { ...v.rest, [key]: rows },
      brought: { ...v.brought, [key]: (v.brought[key] ?? 0) + 1 },
      missed: Object.fromEntries(Object.entries(v.missed).filter(([k]) => k !== key)),
      whole: whole ? [...v.whole, key] : v.whole,
    },
    now,
  );
}

/** Keeps the boxes whose rows arrived while this answer was on its way (asked for with `had` on screen). */
export function keepBrought(fresh: Fresh, had: LibraryView | undefined, now: LibraryView): void {
  for (const [key, rows] of Object.entries(now.rest)) {
    if (now.brought[key] === had?.brought[key]) continue;
    fresh.rest[key] = rows;
    fresh.unsure.push(key);
    if (now.whole.includes(key)) fresh.whole.push(key);
  }
}

/** The rows an answer lacks though they are on screen: answered ones under Needs you, and the open one. */
export function unanswered(v: LibraryView, fresh: Fresh, need: boolean): string[] {
  const have = new Set([...fresh.pages, ...Object.values(fresh.rest).flat()].map((i) => i.id));
  const ids = [...(need ? v.items : []), ...(v.open ? [v.open] : [])].map((i) => i.id);
  return [...new Set(ids)].filter((id) => !have.has(id));
}

/** The sessions' counts with those of one more page. */
export function withSessions(had: Fresh["sessions"], page: LibraryPage): Fresh["sessions"] {
  if (!page.sessions) return had;
  return { ...had, ...Object.fromEntries(page.sessions.map((s) => [s.id, s])) };
}

/** Changes one row wherever it is loaded, and its session's counts with it. */
export function patchRow(v: LibraryView, id: string, patch: Partial<LibraryItem>): LibraryView {
  const was = [...v.pages, ...v.items, ...v.waiting, ...v.starred, ...v.needing, ...(v.open ? [v.open] : [])].find((i) => i.id === id);
  if (!was) return v;
  const row = (list: LibraryItem[]) => list.map((i) => (i.id === id ? { ...i, ...patch } : i));
  const is = { ...was, ...patch };
  let { sessions, stars } = v;
  const c = was.session_id ? sessions?.[was.session_id] : undefined;
  if (c) {
    const add = (f: (i: LibraryItem) => boolean | undefined) => Number(!is.starred && !!f(is)) - Number(!was.starred && !!f(was));
    const next = {
      ...c,
      total: c.total + add(() => true),
      unread: c.unread + add((i) => i.unread),
      needs_you: c.needs_you + add((i) => i.needs_you),
    };
    sessions = { ...sessions, [c.id]: next };
  }
  // What you star now goes on top of Starred.
  if (is.starred && !was.starred) stars = [id, ...stars.filter((s) => s !== id)];
  const rest = Object.fromEntries(Object.entries(v.rest).map(([key, rows]) => [key, row(rows)]));
  const open = v.open?.id === id ? { ...v.open, ...patch } : v.open;
  const lists = {
    pages: row(v.pages),
    items: row(v.items),
    waiting: row(v.waiting),
    starred: row(v.starred),
    needing: row(v.needing),
    rest,
  };
  return { ...v, ...lists, sessions, stars, open };
}

/** The view with a row read, unless it changed after `until`. */
export function readRow(v: LibraryView, id: string, until = Infinity): LibraryView {
  const { pages, items, waiting, starred, needing, open } = v;
  const copies = [...pages, ...items, ...waiting, ...starred, ...needing, ...(open ? [open] : [])].filter((i) => i.id === id);
  return copies.some((i) => i.unread) && copies.every((i) => i.updated_at <= until) ? patchRow(v, id, { unread: false }) : v;
}

/** The view without a row you archived or deleted. */
export function dropRow(v: LibraryView, id: string): LibraryView {
  const keep = (list: LibraryItem[]) => list.filter((i) => i.id !== id);
  const rest = Object.fromEntries(Object.entries(v.rest).map(([key, rows]) => [key, keep(rows)]));
  const lists = {
    pages: keep(v.pages),
    items: keep(v.items),
    waiting: keep(v.waiting),
    starred: keep(v.starred),
    needing: keep(v.needing),
    rest,
  };
  return { ...v, ...lists, done: v.done.filter((d) => d !== id), open: v.open?.id === id ? undefined : v.open };
}

/** Puts back a row that was dropped, where it was in the view from before. */
export function undropRow(v: LibraryView, was: LibraryView, id: string): LibraryView {
  const back = (list: LibraryItem[], before: LibraryItem[]) => {
    const at = before.findIndex((i) => i.id === id);
    const row = before[at];
    return !row || list.some((i) => i.id === id) ? list : [...list.slice(0, at), row, ...list.slice(at)];
  };
  return { ...v, pages: back(v.pages, was.pages), items: back(v.items, was.items), starred: back(v.starred, was.starred) };
}

/** Opens a box to n rows; 0 folds it. */
export function openBox(v: LibraryView, key: string, n: number): LibraryView {
  return { ...v, opened: { ...v.opened, [key]: n } };
}

/** Folds or opens an old session, or a CLI's "Older sessions" line. */
export function toggleBox(v: LibraryView, key: string): LibraryView {
  return openBox(v, key, v.opened[key] ? 0 : BOX_ROWS);
}

/** The number of rows, in fives, that shows the one at this index. */
const reach = (at: number) => Math.ceil((at + 1) / BOX_ROWS) * BOX_ROWS;

/** How many rows a box must show for this artifact to be among them; 0 when it isn't in the box. */
export function rowsFor(v: LibraryView, key: string, id: string | undefined, by: GroupBy, now: number): number {
  return reach(rowsOfBox(v, key, by, now).findIndex((i) => i.id === id));
}

/** Opens the box of an artifact, and its old session, far enough to show it. */
export function revealRow(v: LibraryView, id: string, by: GroupBy, now: number): LibraryView {
  if (by === "date") {
    const [key] = [...dayBoxes(v, now)].find(([, rows]) => rows.some((i) => i.id === id)) ?? [];
    const n = key ? rowsFor(v, key, id, by, now) : 0;
    return key && n > (v.opened[key] ?? BOX_ROWS) ? openBox(v, key, n) : v;
  }
  const it = v.items.find((i) => i.id === id);
  if (!it || it.starred || by === "none") return v;
  const key = boxKey(it, by);
  const session = by === "client" ? (it.session_id ?? "") : "";
  const old = v.old.includes(session);
  const least = (out: LibraryView, box: string, n: number, shut: number) => ((out.opened[box] ?? shut) >= n ? out : openBox(out, box, n));
  let out = least(v, key, rowsFor(v, key, id, by, now), old ? 0 : BOX_ROWS);
  if (old) {
    const group = it.groups.client;
    const here = new Set(v.items.filter((i) => !i.starred && i.groups.client === group).map((i) => i.session_id));
    out = least(out, olderKey(group), reach(v.places.filter((s) => v.old.includes(s) && here.has(s)).indexOf(session)), 0);
  }
  return out;
}
