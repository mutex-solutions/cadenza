// The library by date: what needs you, Starred, then the days and months, newest first, each with its first rows.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { boxPart } from "./boxes.ts";
import { hasBoxes, type GroupBy, type LibraryFilters } from "./filters.ts";
import { byDay, dayBoxes, dayTitle, NEED, newsOf } from "./spots.ts";
import type { LibraryView } from "./view.ts";

/** What the New button stands for in a library as it stands: a search or a filter shows one list, where nothing stands under a day. */
export const newsIn = (s: { view: LibraryView; filters: LibraryFilters; groupBy: GroupBy }) =>
  newsOf(s.view, hasBoxes(s.filters, s.groupBy) ? s.groupBy : "none");

/** How many need you in all, when that is more than the rows that are here: only the filter lists all of them. */
function needInAll(v: LibraryView): number | undefined {
  const here = [...v.items, ...v.waiting, ...v.starred, ...v.needing].filter((i) => i.needs_you);
  const all = v.counts?.needs_you ?? 0;
  return v.next && all > new Set(here.map((i) => i.id)).size ? all : undefined;
}

/** The headings by date with their first rows; `also` names headings that show without any. */
export function daySections(v: LibraryView, now: number, o: { also?: readonly string[]; always?: readonly LibraryItem[] }) {
  const boxes = dayBoxes(v, now, o.always);
  for (const key of o.also ?? []) if (!boxes.has(key)) boxes.set(key, []);
  return [...boxes.keys()].sort(byDay).map((key) => {
    const items = boxes.get(key) ?? [];
    const part = key === "starred" ? { shown: items, more: 0, fewer: false } : boxPart(items, v.opened[key]);
    const pins = items.slice(part.shown.length).filter((i) => o.always?.some((a) => a.id === i.id));
    const more = Math.min(part.more, items.length - part.shown.length - pins.length);
    const all = key === NEED && !more ? needInAll(v) : undefined;
    const block = { key, items: part.shown, pins, more, fewer: part.fewer, ...(all && { all }) };
    return { key, kind: key, title: dayTitle(key), note: "", blocks: items.length ? [block] : [] };
  });
}
