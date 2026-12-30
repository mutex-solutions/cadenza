import { filterTags, NO_FILTERS, removeTag, resultCount } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { useDraftsFound } from "../../app/drafts.ts";
import { useServices } from "../../app/services.tsx";
import { useStill } from "../../app/still.ts";
import type { AllCounts } from "./allCounts.ts";
import { useMachineName } from "./useLibrary.ts";

/** What the result line says: the count, each filter with its ×, and Clear. */
export function ResultWords({ state, counts }: { state: LibraryState; counts: AllCounts }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const f = state.filters;
  // Draft matches can arrive separately from the counts held by ResultLine.
  const drafts = useStill(useDraftsFound(f.q.trim()));
  // Keep the count during a refresh, but never read it out beside a different filter.
  const count = state.answered === f ? resultCount({ matching: counts.matching + drafts, total: counts.total }, f.q) : "";
  return (
    <>
      <span className="cnt">{count}</span>
      {filterTags(f, machineName).map((t, i) => (
        <span key={t.key} className="tag">
          {(count || i > 0) && " · "}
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
