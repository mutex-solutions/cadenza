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
const SEARCH_DEBOUNCE_MS = 250;

/** How often the rows' "5 min" is brought up to date. */
const CLOCK_MS = 60_000;

/** Totals across every source, for the title, the chips and the result line. */
export interface LibraryTotals {
  total: number;
  shown: number;
  needsYou: number;
  starred: number;
}

/** totals adds up each source's counts (the server's counts cover the whole library, not just loaded pages). */
function totals(state: SourcesLibraryState): LibraryTotals {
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
function filterNames(state: SourcesLibraryState): FilterNames {
  return {
    source: (id) => state.libs.find((l) => l.source.id === id)?.source.name ?? id,
    machine: (src, m) => state.libs.find((l) => l.source.id === src)?.machines.find((x) => x.id === m)?.name ?? m,
  };
}

/** The time, moving once a minute: a new one on every render would rebuild every row. */
function useMinuteClock(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), CLOCK_MS);
    return () => clearInterval(t);
  }, []);
  return now;
}

/** The rows to show, the totals, and a search box that filters as you type. */
export function useLibraryView(state: SourcesLibraryState, groupBy: GroupBy, setFilter: (f: LibraryFilter) => void) {
  const [query, setQuery] = useState(state.filter.q);
  const latest = useRef(state.filter);
  latest.current = state.filter;
  // The last search this box sent: the filter echoing it back must not undo what was typed since.
  const sent = useRef(state.filter.q);
  useEffect(() => {
    if (query === latest.current.q) return;
    const t = setTimeout(() => {
      sent.current = query;
      setFilter({ ...latest.current, q: query });
    }, SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(t);
  }, [query, setFilter]);
  // Clear (or a removed tag) can empty the search from outside the box.
  useEffect(() => {
    if (state.filter.q === sent.current) return;
    sent.current = state.filter.q;
    setQuery(state.filter.q);
  }, [state.filter.q]);

  const now = useMinuteClock();
  const rows: LibraryRow[] = useMemo(() => libraryRows(state.libs, groupBy, { now }), [state.libs, groupBy, now]);
  return { rows, query, setQuery, totals: totals(state), names: filterNames(state), now };
}
