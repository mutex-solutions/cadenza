import type { LibraryState } from "@cadenza/app-state";
import { useSources } from "../sources/useSources.ts";
import type { SourcesState } from "../sources/sourceModel.ts";

/** How many artifacts the library shows and how many match, over every source shown. */
export interface AllCounts {
  total: number;
  matching: number;
}

/**
 * This server's counts plus each other source's that is shown (all, or the
 * one picked), so the title and the result line count the whole library,
 * not only this server's part (QA F13). Undefined until this server answers.
 * @internal Exported for its tests.
 */
export function combineCounts(home: AllCounts | undefined, st: SourcesState): AllCounts | undefined {
  if (!home) return undefined;
  if (!st.enabled || st.sources.length === 0) return { total: home.total, matching: home.matching };
  const out = st.only === null || st.only === "home" ? { total: home.total, matching: home.matching } : { total: 0, matching: 0 };
  for (const v of st.sources) {
    if (st.only !== null && st.only !== v.source.id) continue;
    out.total += v.total;
    out.matching += v.matching;
  }
  return out;
}

/** The library's counts over every source shown. */
export function useAllCounts(state: LibraryState): AllCounts | undefined {
  return combineCounts(state.counts, useSources());
}
