// Where a row stands by date: under what needs you, Starred, a day or a month. Each artifact stands once.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONTH_NAMES } from "../format.ts";
import { boxKey } from "./boxKeys.ts";
import type { GroupBy } from "./filters.ts";
import { versionOf } from "./rowkind.ts";
import { starredRows } from "./starred.ts";

/** The key of the heading Needs you. */
export const NEED = "d:need";

/** Under Needs you, in place of a time. */
export const NEEDS_YOU = Infinity;

/** Where each row was placed: when it had last changed then. A quiet answer changes no place; only a new order does. */
export type Spots = Readonly<Record<string, number>>;

/** What of the list says where its rows stand. */
export interface Placed {
  items: LibraryItem[];
  starred: LibraryItem[];
  stars: readonly string[];
  needing: readonly LibraryItem[];
  spots: Spots;
}

export function spotsFor(had: Spots, rows: readonly LibraryItem[]): Spots {
  const more = rows.filter((i) => had[i.id] === undefined);
  if (!more.length) return had;
  return { ...had, ...Object.fromEntries(more.map((i) => [i.id, i.needs_you ? NEEDS_YOU : i.updated_at])) };
}

/** The key of the heading a time stands under, on this device's clock: "d:today", "d:2026-11". */
export function dayKey(ms: number, now: number): string {
  const at = new Date(now);
  // The calendar's own days: one of them has 23 hours, another 25.
  const start = (back: number) => new Date(at.getFullYear(), at.getMonth(), at.getDate() - back).getTime();
  if (ms >= start(0)) return "d:today";
  if (ms >= start(1)) return "d:yesterday";
  if (ms >= start(7)) return "d:week";
  const d = new Date(ms);
  return `d:${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

const NAMES: Record<string, string> = {
  [NEED]: "Needs you",
  starred: "Starred",
  "d:today": "Today",
  "d:yesterday": "Yesterday",
  "d:week": "Last 7 days",
};
const ORDER = Object.keys(NAMES);

/** What stands over the rows of a key: "Today", "November 2026". */
export function dayTitle(key: string): string {
  const [year, month] = key.slice(2).split("-");
  return NAMES[key] ?? `${MONTH_NAMES[Number(month) - 1]} ${year}`;
}

/** The order of the headings. */
export function byDay(a: string, b: string): number {
  const [x, y] = [ORDER.indexOf(a), ORDER.indexOf(b)];
  if (x < 0 && y < 0) return a < b ? 1 : -1;
  return x < 0 ? 1 : y < 0 ? -1 : x - y;
}

/** The heading a row stands under. */
function spotKey(it: LibraryItem, spots: Spots, now: number): string {
  const spot = spots[it.id] ?? (it.needs_you ? NEEDS_YOU : it.updated_at);
  if (spot === NEEDS_YOU) return NEED;
  return it.starred ? "starred" : dayKey(spot, now);
}

/** Every row of the view under its heading, those further down than the pages too. */
export function dayBoxes(v: Placed, now: number, always: readonly LibraryItem[] = []): Map<string, LibraryItem[]> {
  const stars = starredRows(v.items, v.starred).sort((a, b) => v.stars.indexOf(a.id) - v.stars.indexOf(b.id));
  const out = new Map<string, LibraryItem[]>();
  for (const it of new Set([...v.items.filter((i) => !i.starred), ...stars, ...always, ...v.needing])) {
    const key = spotKey(it, v.spots, now);
    const box = out.get(key);
    if (!box) out.set(key, [it]);
    else if (!box.some((i) => i.id === it.id)) box.push(it);
  }
  // Starred and other rows that need you come from three lists.
  const at = (i: LibraryItem) => (v.items.findIndex((x) => x.id === i.id) + v.items.length + 1) % (v.items.length + 1);
  out.get(NEED)?.sort((a, b) => at(a) - at(b));
  return out;
}

/** The rows of one box that are here. Starred ones stand under Starred, which shows all of them. */
export function rowsOfBox(v: Placed, key: string, by: GroupBy, now: number): LibraryItem[] {
  if (by === "date") return key === "starred" ? [] : (dayBoxes(v, now).get(key) ?? []);
  return v.items.filter((i) => !i.starred && boxKey(i, by) === key);
}

type Waits = Placed & { waiting: LibraryItem[] };

/**
 * What the New button stands for, newest first: the rows that wait, and by date those that changed where they stand,
 * whose heading is no longer true. What you did yourself is not among them.
 */
export function toShow(v: Waits, by: GroupBy): LibraryItem[] {
  if (by !== "date") return v.waiting;
  const changed = v.items.filter((i) => i.unread && i.updated_at > (v.spots[i.id] ?? NEEDS_YOU));
  return changed.length ? [...v.waiting, ...changed].sort((a, b) => b.updated_at - a.updated_at) : v.waiting;
}

/** How many of them are new artifacts, and how many changed. */
export interface News {
  fresh: number;
  changed: number;
}

/** One that waits in a later version is no new artifact: it comes from further down than the list goes. */
export function newsOf(v: Waits, by: GroupBy): News {
  const all = toShow(v, by);
  const fresh = all.filter((i) => versionOf(i) < 2 && v.waiting.includes(i)).length;
  return { fresh, changed: all.length - fresh };
}
