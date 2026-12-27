// What a box of the library shows and what waits inside it.
import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { BOX_ROWS, boxKey, groupKey } from "./boxKeys.ts";
import type { GroupBy } from "./filters.ts";
import { starredRows } from "./starred.ts";
import type { LibraryView } from "./view.ts";

/** What waits inside a box or behind a folded line. */
export interface Waits {
  total: number;
  unread: number;
  needsYou: number;
}

/** What a box shows now, and what its buttons offer. */
export interface BoxPart<T> {
  shown: T[];
  /** Rows the next tap adds, 0 when there are none. */
  more: number;
  /** True when it can close to five again. */
  fewer: boolean;
}

/** Which part of the list is open: `opened` rows, five when nobody chose. */
export function boxPart<T>(all: T[], opened = BOX_ROWS, total = all.length): BoxPart<T> {
  const shown = all.slice(0, opened);
  const left = Math.max(all.length, total) - shown.length;
  return { shown, more: Math.min(BOX_ROWS, left), fewer: shown.length > BOX_ROWS };
}

/** The rows of one box: those shown and those behind the New button. */
interface BoxRows {
  items: LibraryItem[];
  waiting: LibraryItem[];
}

const NO_ROWS: BoxRows = { items: [], waiting: [] };
const found = new WeakMap<LibraryView, Partial<Record<GroupBy, Map<string, BoxRows>>>>();

/** The rows of a box, starred ones too. A view never changes, so its rows are sorted into boxes once, not once per box. */
export function rowsIn(v: LibraryView, key: string, by: GroupBy): BoxRows {
  const had = found.get(v) ?? {};
  let boxes = had[by];
  if (!boxes) {
    boxes = new Map();
    for (const list of ["items", "waiting"] as const) {
      for (const it of v[list]) {
        const box = boxKey(it, by);
        const rows = boxes.get(box) ?? { items: [], waiting: [] };
        rows[list].push(it);
        boxes.set(box, rows);
      }
    }
    found.set(v, { ...had, [by]: boxes });
  }
  return boxes.get(key) ?? NO_ROWS;
}

/** Counts rows as a heading does. */
export function countRows(rows: readonly LibraryItem[]): Waits {
  return {
    total: rows.length,
    unread: rows.filter((i) => i.unread).length,
    needsYou: rows.filter((i) => i.needs_you).length,
  };
}

export function addWaits(list: readonly Waits[]): Waits {
  const out = { total: 0, unread: 0, needsYou: 0 };
  for (const w of list) {
    out.total += w.total;
    out.unread += w.unread;
    out.needsYou += w.needsYou;
  }
  return out;
}

/** The server's count of a group, by its key. */
function groupCount(counts: LibraryCounts | undefined, key: string, by: GroupBy) {
  return (by === "author" ? counts?.authors : counts?.clients)?.find((g) => g.key === key);
}

/**
 * What waits in a box: the server's numbers when it sent them, else those of the rows loaded. Rows that wait behind the
 * New button count too; starred ones don't, they show under Starred.
 */
export function boxWaits(v: LibraryView, key: string, by: GroupBy): Waits {
  const { items, waiting } = rowsIn(v, key, by);
  const loaded = countRows([...items, ...waiting].filter((i) => !i.starred));
  if (key.startsWith("s:")) {
    const c = v.sessions?.[key.slice(2)];
    return c ? { total: c.total, unread: c.unread, needsYou: c.needs_you } : loaded;
  }
  // The rows of a CLI outside any session have no count of their own.
  if (key.startsWith("m:")) return loaded;
  return groupWaits(v, key, by);
}

/**
 * What waits in a whole group, a CLI with all its sessions too. The server doesn't count what is unread in it: that is
 * said once all of it is known, by its rows or by its sessions' own counts (`counted`), and is 0 until then.
 */
export function groupWaits(v: LibraryView, key: string, by: GroupBy, counted?: Waits): Waits {
  const mine = (i: LibraryItem) => groupKey(i, by) === key;
  const loaded = countRows([...v.items, ...v.waiting].filter((i) => !i.starred && mine(i)));
  const c = groupCount(v.counts, key, by);
  if (!c || !v.next) return counted ? { ...loaded, unread: counted.unread } : loaded;
  const stars = countRows(starredRows(v.items, v.starred).filter(mine));
  const total = Math.max(loaded.total, c.total - stars.total);
  const known = counted ?? loaded;
  return {
    total,
    unread: known.total >= total ? known.unread : 0,
    needsYou: Math.max(loaded.needsYou, c.needs_you - stars.needsYou),
  };
}

/** How many rows a box has in all, loaded or not (offline: only where a fetch failed, so it can be tried again); those behind the New button are not among them. */
export function boxTotal(v: LibraryView, key: string, by: GroupBy): number {
  const { items, waiting } = rowsIn(v, key, by);
  const plain = (i: LibraryItem) => !i.starred;
  const loaded = items.filter(plain).length;
  if (!v.next || v.whole.includes(key)) return Math.max(loaded, v.missed[key] ?? 0);
  return Math.max(loaded, boxWaits(v, key, by).total - waiting.filter(plain).length);
}

/** The words of a heading or a folded line: "12 artifacts · 3 unread" and, for the accent colour, "2 need you". */
export function waitingWords(w: Waits, withTotal = true): { text: string; need: string } {
  const text = [withTotal && w.total ? `${w.total} artifact${w.total === 1 ? "" : "s"}` : "", w.unread ? `${w.unread} unread` : ""];
  return { text: text.filter(Boolean).join(" · "), need: w.needsYou ? `${w.needsYou} need${w.needsYou === 1 ? "s" : ""} you` : "" };
}
