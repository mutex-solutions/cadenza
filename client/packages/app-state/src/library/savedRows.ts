// The saved library as a filter shows it while its source is away.
import type { LibraryFilter } from "./sourceFilter.ts";
import type { KeptLibrary, Loaded } from "./sourceLibrary.ts";
import { filterSaved } from "./savedFilter.ts";
import { EMPTY_VIEW, sortView } from "./view.ts";

/** The rows kept on the device by an earlier run. */
export function diskRows(kept: KeptLibrary, now: number): Pick<Loaded, "view" | "machines"> {
  const { items: pages, starred = [], counts, machines } = kept;
  return { view: sortView({ ...EMPTY_VIEW, pages, starred, counts }, now), machines };
}

/** What the filter keeps of these rows; `query` is the filter as a query, `plain` when it filters nothing. */
export function savedRows(
  rows: Omit<Loaded, "signedIn" | "reachable" | "query">,
  filter: LibraryFilter,
  o: { query: string; plain: boolean; now: number },
): Loaded {
  const pages = filterSaved(rows.view.pages, filter);
  const starred = filterSaved(rows.view.starred, filter);
  const { counts } = rows.view;
  return {
    view: sortView({ ...EMPTY_VIEW, pages, starred, counts: counts && (o.plain ? counts : { ...counts, matching: pages.length }) }, o.now),
    machines: rows.machines,
    signedIn: true,
    reachable: false,
    ...(rows.lastOk === undefined ? {} : { lastOk: rows.lastOk }),
    fromKept: true,
    query: o.query,
  };
}
