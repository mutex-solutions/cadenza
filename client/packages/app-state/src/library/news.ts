// What the New button says of what it stands for.
import { hasBoxes, type GroupBy, type LibraryFilters } from "./filters.ts";
import { versionOf } from "./rowkind.ts";
import { toShow, type Waits } from "./spots.ts";
import type { LibraryView } from "./view.ts";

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

/** What the New button stands for in a library as it stands: a search or a filter shows one list, where nothing stands under a day. */
export const newsIn = (s: { view: LibraryView; filters: LibraryFilters; groupBy: GroupBy }) =>
  newsOf(s.view, hasBoxes(s.filters, s.groupBy) ? s.groupBy : "none");
