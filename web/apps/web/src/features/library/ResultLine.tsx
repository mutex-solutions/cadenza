import { filterTags, isFiltered, NO_FILTERS, removeTag, resultCount, type LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { useMachineName } from "./useLibrary.ts";

/**
 * While filtering or searching, one line says what is shown, each filter
 * with its × and Clear for all (plan 5.1): `2 of 12 · Needs you · vm0  Clear`.
 * It is announced, so screen readers hear the new count.
 */
export function ResultLine({ state }: { state: LibraryState }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const f = state.filters;
  const on = isFiltered(f) && !!state.counts;
  return (
    <p className="lt-sub" aria-live="polite">
      {on && state.counts && (
        <>
          <span className="cnt">{resultCount(state.counts, f.q)}</span>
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
          <button type="button" className="linkbtn" onClick={() => library.setFilters(NO_FILTERS)}>
            {S.library.clear}
          </button>
        </>
      )}
    </p>
  );
}
