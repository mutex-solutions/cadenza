import { filterTags, isFiltered, NO_FILTERS, removeTag, resultCount, type LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { useAllCounts } from "./allCounts.ts";
import { useMachineName } from "./useLibrary.ts";

/**
 * While filtering or searching, one line says what is shown, each filter
 * with its × and Clear for all (plan 5.1): `2 of 12 · Needs you · vm0  Clear`.
 * It is a status, so screen readers hear the new count; Clear puts you in search.
 */
export function ResultLine({ state }: { state: LibraryState }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const counts = useAllCounts(state);
  const f = state.filters;
  const on = isFiltered(f) && !!counts;
  return (
    <p className="lt-sub" role="status">
      {on && counts && (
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
              // Clear puts you in search (the mock's clear-f), in the page or the sidebar it sits in.
              e.currentTarget.closest("main, aside")?.querySelector<HTMLInputElement>('input[type="search"]')?.focus();
            }}
          >
            {S.library.clear}
          </button>
        </>
      )}
    </p>
  );
}
