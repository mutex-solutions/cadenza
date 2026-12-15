import { useEffect, useMemo, useRef, useState } from "react";
import {
  libraryRows,
  type FilterNames,
  type GroupBy,
  type LibraryFilter,
  type LibraryRow,
  type SourcesLibraryState,
} from "@cadenza/app-state";

/** Wait this long after the last key before searching. */
export const SEARCH_DEBOUNCE_MS = 250;

/** Totals across every source, for the title, the chips and the result line. */
export interface LibraryTotals {
  total: number;
  shown: number;
  needsYou: number;
  starred: number;
}

/** totals adds up each source's counts (the server's counts cover the whole library, not just loaded pages). */
export function totals(state: SourcesLibraryState): LibraryTotals {
  const t = { total: 0, shown: 0, needsYou: 0, starred: 0 };
  for (const lib of state.libs) {
    const c = lib.counts;
    t.total += c?.total ?? lib.items.length;
    t.shown += c?.matching ?? lib.items.length;
    t.needsYou += c?.needs_you ?? 0;
    t.starred += c?.starred ?? 0;
  }
  return t;
}

/** filterNames labels sources and machines from what the library loaded. */
export function filterNames(state: SourcesLibraryState): FilterNames {
  return {
    source: (id) => state.libs.find((l) => l.source.id === id)?.source.name ?? id,
    machine: (src, m) => state.libs.find((l) => l.source.id === src)?.machines.find((x) => x.id === m)?.name ?? m,
  };
}

/** The rows to show, the totals, and a search box that filters as you type. */
export function useLibraryView(state: SourcesLibraryState, groupBy: GroupBy, setFilter: (f: LibraryFilter) => void) {
  const [query, setQuery] = useState(state.filter.q);
  const latest = useRef(state.filter);
  latest.current = state.filter;
  useEffect(() => {
    if (query === latest.current.q) return;
    const t = setTimeout(() => setFilter({ ...latest.current, q: query }), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(t);
  }, [query, setFilter]);
  // Clear (or a removed tag) can empty the search from outside the box.
  useEffect(() => setQuery(state.filter.q), [state.filter.q]);

  const now = Date.now();
  const rows: LibraryRow[] = useMemo(() => libraryRows(state.libs, groupBy, { now }), [state.libs, groupBy, now]);
  return { rows, query, setQuery, totals: totals(state), names: filterNames(state), now };
}
