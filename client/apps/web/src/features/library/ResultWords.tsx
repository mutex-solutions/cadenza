import { useRef } from "react";
import { filterTags, NO_FILTERS, removeTag, resultCount } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { useDraftsFound } from "../../app/drafts.ts";
import { useServices } from "../../app/services.tsx";
import type { AllCounts } from "./allCounts.ts";
import { useMachineName } from "./useLibrary.ts";

/** What the result line says: the count, each filter with its ×, and Clear. */
export function ResultWords({ state, counts }: { state: LibraryState; counts: AllCounts }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const f = state.filters;
  const drafts = useDraftsFound(f.q.trim());
  // Until this search is answered, also when it failed, the last count stays, or a wrong one would be read out.
  const said = useRef("");
  if (!state.loading && !state.error) said.current = resultCount({ matching: counts.matching + drafts, total: counts.total }, f.q);
  return (
    <>
      <span className="cnt">{said.current}</span>
      {filterTags(f, machineName).map((t) => (
        <span key={t.key} className="tag">
          {" · "}
          {t.label}
          <button
            type="button"
            className="tag-x"
            aria-label={S.libraryLater.remove(t.label)}
            onClick={() => library.setFilters((x) => removeTag(x, t.key))}
          >
            ×
          </button>
        </span>
      ))}
      <button
        type="button"
        className="linkbtn"
        onClick={(e) => {
          library.setFilters(NO_FILTERS);
          // Clear puts you in search, in the page or the sidebar it sits in.
          e.currentTarget.closest("main, aside")?.querySelector<HTMLInputElement>('input[type="search"]')?.focus();
        }}
      >
        {S.libraryLater.clear}
      </button>
    </>
  );
}
