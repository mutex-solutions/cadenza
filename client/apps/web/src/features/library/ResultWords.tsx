import { filterTags, NO_FILTERS, removeTag, resultCount, type LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import type { AllCounts } from "./allCounts.ts";
import { useMachineName } from "./useLibrary.ts";

/** What the result line says: the count, each filter with its ×, and Clear. */
export function ResultWords({ state, counts }: { state: LibraryState; counts: AllCounts }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const f = state.filters;
  return (
    <>
      <span className="cnt">{resultCount(counts, f.q)}</span>
      {filterTags(f, machineName).map((t) => (
        <span key={t.key} className="tag">
          {" · "}
          {t.label}
          <button
            type="button"
            className="tag-x"
            aria-label={S.library.remove(t.label)}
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
        {S.library.clear}
      </button>
    </>
  );
}
