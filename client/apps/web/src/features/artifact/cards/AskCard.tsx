import { agoText, askedLine, askedText, type Recipient } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { Html } from "../post/Html.tsx";
import type { Notify } from "../notify.ts";
import { AnswerForm } from "./AnswerForm.tsx";

/** A question from the agent, or a proposal to approve, change or reject. */
export function AskCard({
  q,
  agent,
  goes,
  notify,
  canQueue,
  explain,
  place = "",
  titled = false,
}: {
  q: QuestionView;
  agent: string;
  goes?: Recipient;
  notify: Notify;
  canQueue?: boolean;
  explain?: boolean;
  /** "2 of 3", when there are more. */
  place?: string;
  /** The title right above is this question: only a screen reader still needs it here. */
  titled?: boolean;
}) {
  return (
    <section
      className="cz-ask"
      aria-label={`${agent} asks: ${askedLine({ ...q, proposal_html: undefined })} ${place}`.trim()}
      id={`ask-${q.id}`}
    >
      <div className="cz-ask-who">
        <span>
          {agent} asks{q.group ? ` · ${q.group}` : ""}
        </span>
        <span className="cz-mono">{agoText(q.created_at)}</span>
      </div>
      <Html className={titled ? "sr-only" : "cz-ask-q"} id={`asked-${q.id}`} html={askedText(q)} />
      {q.proposal_html && <Html className="cz-proposal" html={q.proposal_html} />}
      {q.proposal_html && q.reason && <p className="cz-hint">{q.reason}</p>}
      <AnswerForm q={q} agent={agent} to={goes} notify={notify} labelledBy={`asked-${q.id}`} canQueue={canQueue} explain={explain} />
    </section>
  );
}
