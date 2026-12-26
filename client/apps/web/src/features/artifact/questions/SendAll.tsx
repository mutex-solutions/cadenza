import { notSentLine, questionWords } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import type { Questions } from "./useQuestions.ts";

/** Sends what waits, once the server has said that it takes several answers together. wait holds it back for a moment. */
export function SendAll({ questions: { sending, canQueue }, wait = false }: { questions: Questions; wait?: boolean }) {
  return (
    <button type="button" className="cz-btn primary" disabled={sending.busy || !canQueue || wait} onClick={() => void sending.run()}>
      {sending.busy ? "Sending…" : questionWords.sendAll}
    </button>
  );
}

/** Why what waits didn't go or can't. Nothing once nothing waits: a send whose answer got lost had arrived. */
export function SendProblem({ questions: { bar, sending, held } }: { questions: Questions }) {
  if (bar.waiting === 0) return null;
  const why = notSentLine(sending.error);
  const offline = why === questionWords.noConnection;
  const line = offline ? why : held !== questionWords.asking && held;
  return (
    <>
      {line && (
        <p className="cz-hint" role="status">
          {line}
        </p>
      )}
      <ErrorText error={!offline && (why ? { message: why } : sending.error)} />
    </>
  );
}
