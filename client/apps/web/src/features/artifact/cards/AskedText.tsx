import { askedText } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { Html } from "../post/Html.tsx";

/** What was asked, on a card that is done or waits: the question, and the proposal you decided about. */
export function AskedText({ q, id, instead = "", whole }: { q: QuestionView; id?: string; instead?: string; whole?: boolean }) {
  return (
    <>
      <Html className={whole ? "cz-asked cz-whole" : "cz-asked"} id={id} html={askedText(q) || instead} />
      {q.proposal_html && <Html className="cz-proposal" html={q.proposal_html} />}
    </>
  );
}
