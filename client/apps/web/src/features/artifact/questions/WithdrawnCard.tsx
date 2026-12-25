import { agoText, questionWords, withdrawnLine } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { AskedText } from "../cards/AskedText.tsx";

/** A question its agent took back: still readable, nothing to answer. */
export function WithdrawnCard({ q, agent }: { q: QuestionView; agent: string }) {
  return (
    <section className="cz-ask answered" aria-label={questionWords.withdrawn} id={`ask-${q.id}`}>
      <AskedText q={q} whole />
      <span className="cz-answered-text">
        {questionWords.withdrawn}
        <small className="cz-deliv">
          {withdrawnLine(agent)}
          {q.closed_at ? ` · ${agoText(q.closed_at)}` : ""}
        </small>
      </span>
    </section>
  );
}
