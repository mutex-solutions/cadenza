import { useEffect, useMemo, useRef, useState } from "react";
import {
  sourceWords,
  isFiltering,
  libraryRows,
  newsOf,
  type FilterNames,
  type GroupBy,
  type LibraryFilter,
  type LibraryRow,
  type LibraryRowOptions,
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
    // A server that is too old for the filter shows nothing to count from.
    if (!lib.older) t.total += c?.total ?? lib.items.length;
    t.shown += c?.matching ?? lib.items.length;
    t.needsYou += c?.needs_you ?? 0;
    t.starred += c?.starred ?? 0;
  }
  return t;
}

/** filterNames labels sources and machines from what the library loaded. */
function filterNames(state: SourcesLibraryState): FilterNames {
  // Every source, also the ones the filter leaves out of the rows: a namesake among them needs its address.
  const list = state.allLibs.map((l) => l.source);
  return {
    source: (id) => {
      const s = list.find((s) => s.id === id);
      return s ? sourceWords(list, s) : id;
    },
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
export function useLibraryView(
  state: SourcesLibraryState,
  { groupBy, folded, always }: { groupBy: GroupBy; folded: ReadonlySet<string>; always?: LibraryRowOptions["always"] },
  setFilter: (f: LibraryFilter) => void,
) {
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
  // A search or a filter shows every match, whatever is folded.
  const limited = !isFiltering(state.filter);
  const searching = state.filter.q.trim() !== "";
  const rows: LibraryRow[] = useMemo(
    () => libraryRows(state.libs, groupBy, { now, limited, searching, folded: (key) => folded.has(key), always }),
    [state.libs, groupBy, now, limited, searching, folded, always],
  );
  // New artifacts and updates on every source shown, waiting behind one button.
  const news = state.libs.flatMap((l) => (l.view ? newsOf(l.view, limited ? groupBy : "none") : []));
  const count = (of: "fresh" | "changed") => news.reduce((n, w) => n + w[of], 0);
  const waiting = { fresh: count("fresh"), changed: count("changed") };
  return { rows, waiting, query, setQuery, totals: totals(state), names: filterNames(state), now };
}
