import { stillReading } from "@cadenza/app-state";
import type { LibraryState } from "@cadenza/app-state/web";
import { useDraftCount } from "../../app/drafts.ts";
import { useSources } from "../sources/useSources.ts";
import type { SourcesState } from "../sources/sourceModel.ts";

/** How many artifacts the library shows and how many match, over every source shown. */
export interface AllCounts {
  total: number;
  matching: number;
  /** What needs you and what is starred there, for the filter chips. */
  needs_you: number;
  starred: number;
}

const pick = (c: AllCounts): AllCounts => ({ total: c.total, matching: c.matching, needs_you: c.needs_you, starred: c.starred });

/**
 * This server's counts plus each shown source's, so the title and the result line count the whole library.
 * Undefined until this server answers.
 * @internal Exported for its tests.
 */
export function combineCounts(home: AllCounts | undefined, st: SourcesState): AllCounts | undefined {
  if (!home) return undefined;
  if (!st.enabled || st.sources.length === 0) return pick(home);
  const out = st.only === null || st.only === "home" ? pick(home) : { total: 0, matching: 0, needs_you: 0, starred: 0 };
  for (const v of st.sources) {
    if (st.only !== null && st.only !== v.source.id) continue;
    // A server that is too old for the filter shows nothing to count from.
    if (!v.older) out.total += v.total;
    out.matching += v.matching;
    out.needs_you += v.needs;
    out.starred += v.starred;
  }
  return out;
}

/** What needs you on this server and on every other source, shown or not: the number in the tab title. */
export function needsEverywhere(home: number, st: SourcesState): number {
  return st.enabled ? st.sources.reduce((n, v) => n + v.needs, home) : home;
}

/** The library's counts over every source shown. Its size has your new notes too, with and without a search. */
export function useAllCounts(state: LibraryState): AllCounts | undefined {
  const drafts = useDraftCount();
  const counts = combineCounts(state.counts, useSources());
  return counts && { ...counts, total: counts.total + drafts };
}

/**
 * Whether the search shown may miss text, on this server or another source shown.
 * @internal Exported for its tests.
 */
export function anyReading(home: boolean, st: SourcesState): boolean {
  if (!st.enabled) return home;
  if (home && (st.only === null || st.only === "home")) return true;
  return st.sources.some((v) => v.reading && (st.only === null || st.only === v.source.id));
}

/** Whether a source shown still reads older artifacts, so this search may miss text in them. */
export function useStillReading({ filters, view }: LibraryState): boolean {
  return anyReading(stillReading(filters.q, [view]), useSources());
}
