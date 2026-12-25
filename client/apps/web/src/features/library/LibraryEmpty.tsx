import { emptyText, isFiltered } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useMachineName } from "./useLibrary.ts";

/** A first prompt that shows the whole loop: the agent asks, you answer here, it reads your answer. */
const TRY_PROMPT =
  "Ask me in Cadenza whether to use the dark theme for tomorrow's demo. We need to choose before taking screenshots. " +
  "If yes, use Dark; if no, keep Light. Wait and tell me my answer.";

/** A library with no rows: how to get the first ones, or why the filter shows none. */
export function LibraryEmpty({ state, paired }: { state: LibraryState; paired: boolean }) {
  const { library } = useServices();
  const machineName = useMachineName(state);
  const f = state.filters;
  if (!isFiltered(f))
    return paired ? (
      <div className="lib-empty">
        <b>Your CLI is paired.</b>
        <span>
          Run <span className="mono">cadenza setup</span> on that computer if you haven't, start a new agent session and try:
        </span>
        <span className="mono lib-try">{TRY_PROMPT}</span>
      </div>
    ) : (
      <div className="lib-empty">
        <b>Nothing here yet.</b>
        <span>
          Add a canvas or upload files with +. Or <Link to="/settings/clients?pair">pair a CLI</Link>: its agents add artifacts with{" "}
          <span className="mono">cadenza post</span>.
        </span>
      </div>
    );
  const hint = f.q.trim()
    ? S.library.searchLooksAt
    : f.need
      ? "Questions, approvals and access requests show up here."
      : f.who === "yours"
        ? "Add a canvas or upload files with +."
        : S.library.emptyHint;
  return (
    <div className="lib-empty">
      <b>{emptyText(f, machineName)}.</b>
      <span>{hint}</span>
      {f.q.trim() && (
        <button type="button" className="linkbtn" onClick={() => library.setFilters((x) => ({ ...x, q: "" }))}>
          {S.library.clearSearch}
        </button>
      )}
    </div>
  );
}
