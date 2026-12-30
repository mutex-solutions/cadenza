import { isFiltered } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { useAllCounts, useStillReading } from "./allCounts.ts";
import { ResultWords } from "./lazy.tsx";

/**
 * While filtering or searching, one line says what is shown: `2 of 12 · Needs you · vm0  Clear`.
 * It is a status, so screen readers hear the new count.
 */
export function ResultLine({ state }: { state: LibraryState }) {
  const counts = useAllCounts(state);
  const reading = useStillReading(state);
  return (
    <p className="lt-sub" role="status">
      {isFiltered(state.filters) && counts && <ResultWords state={state} counts={counts} />}
      {reading && <span className="reading">{S.library.stillReading}</span>}
    </p>
  );
}
