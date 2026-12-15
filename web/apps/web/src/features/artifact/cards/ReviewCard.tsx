import { useState } from "react";
import { agoText } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { ErrorText } from "../../../components/ErrorText.tsx";
import { Html } from "../../../components/Html.tsx";
import { useAction } from "../../../lib/useAsync.ts";
import { useKeys } from "../keys.ts";
import type { Notify } from "../notify.ts";
import { WriteDialog } from "../WriteDialog.tsx";

/**
 * The agent asked for your OK (cadenza post --review, R32): Approve (a) or
 * Change… (c), which asks what should change. Both have Undo.
 */
export function ReviewCard({ q, agent, keys, notify }: { q: QuestionView; agent: string; keys: boolean; notify: Notify }) {
  const { client } = useServices();
  const [changing, setChanging] = useState(false);

  const answer = useAction(async (verdict: "approve" | "request_changes", text?: string) => {
    const out = await client.call("answer", { params: { id: q.id }, body: { verdict, text } });
    notify.done(verdict === "approve" ? "Approved" : "Sent: what should change", async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  });

  useKeys({ a: () => void answer.run("approve"), c: () => setChanging(true) }, keys && !changing);

  return (
    <section className="cz-ask" aria-label={`${agent} wants your OK`} id={`ask-${q.id}`}>
      <div className="cz-ask-who">
        <span>{agent} wants your OK</span>
        <span className="cz-mono">{agoText(q.created_at)}</span>
      </div>
      <Html className="cz-ask-q" html={q.text_html} />
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => setChanging(true)} disabled={answer.busy} aria-keyshortcuts="c">
          Change…
        </button>
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void answer.run("approve")}
          disabled={answer.busy}
          aria-keyshortcuts="a"
        >
          Approve
        </button>
      </div>
      <ErrorText error={answer.error} />
      {changing && (
        <WriteDialog
          title="What should change?"
          placeholder="What should change?"
          hint={`${agent} reads it the next time it checks, and answers with a new round.`}
          action="Send"
          onClose={() => setChanging(false)}
          onSend={async (text) => {
            await answer.run("request_changes", text);
            setChanging(false);
          }}
        />
      )}
    </section>
  );
}
