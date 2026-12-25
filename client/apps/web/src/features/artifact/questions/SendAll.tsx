import { questionWords } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import type { Questions } from "./useQuestions.ts";

/** Sends what waits, once the server has said that it takes several answers together. */
export function SendAll({ questions: { sending, canQueue } }: { questions: Questions }) {
  return (
    <button type="button" className="cz-btn primary" disabled={sending.busy || !canQueue} onClick={() => void sending.run()}>
      {sending.busy ? "Sending…" : questionWords.sendAll}
    </button>
  );
}

/** Why what waits didn't go or can't. Nothing once nothing waits: a send whose answer got lost had arrived. */
export function SendProblem({ questions: { bar, sending, canQueue } }: { questions: Questions }) {
  if (bar.waiting === 0) return null;
  return (
    <>
      {canQueue === false && (
        <p className="cz-hint" role="status">
          {questionWords.notTogether}
        </p>
      )}
      <ErrorText error={sending.error} />
    </>
  );
}
