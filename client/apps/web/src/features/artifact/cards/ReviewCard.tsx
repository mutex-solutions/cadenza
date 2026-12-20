import { useEffect, useState } from "react";
import { agoText } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { QuestionView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useKeys } from "../../../app/keys.tsx";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import { inReadingPane } from "../keys.ts";
import type { Notify } from "../notify.ts";
import { WriteDialog } from "../WriteDialog.tsx";

/**
 * The agent asked for your OK (cadenza post --review, R32): Approve (a) or
 * Ask for changes (c), which asks what should change. Both have Undo. When a
 * newer round arrives, verdicts are disabled and the stale card can be
 * dismissed.
 */
export function ReviewCard({
  q,
  agent,
  keys,
  notify,
  latestPostId,
}: {
  q: QuestionView;
  agent: string;
  keys: boolean;
  notify: Notify;
  latestPostId?: string;
}) {
  const { client } = useServices();
  const [changing, setChanging] = useState(false);
  const [openedRound, setOpenedRound] = useState<string | undefined>(q.post_id || latestPostId);
  useEffect(() => {
    if (!openedRound && latestPostId) setOpenedRound(latestPostId);
  }, [openedRound, latestPostId]);
  const selectedPostId = q.post_id || openedRound || latestPostId;
  const stale = !!selectedPostId && !!latestPostId && selectedPostId !== latestPostId;
  const round = selectedPostId ? { post_id: selectedPostId } : {};

  const submit = async (verdict: "approve" | "request_changes", text?: string) => {
    const out = await client.call("answer", { params: { id: q.id }, body: { verdict, text, ...round } });
    notify.done(verdict === "approve" ? `Approved. Sent to ${agent}` : "Sent: what should change", async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  };
  const answer = useAction((verdict: "approve" | "request_changes", text?: string) => submit(verdict, text));
  const dismiss = useAction(async () => {
    await client.call("dismiss", { params: { id: q.id } });
    notify.changed();
  });

  useKeys(
    keys && !changing && !stale
      ? {
          approve: (e) => {
            if (!inReadingPane(e.target)) return false;
            void answer.run("approve");
          },
          comment: (e) => {
            if (!inReadingPane(e.target)) return false;
            setChanging(true);
          },
        }
      : {},
  );

  return (
    <section className="cz-ask" aria-label={`${agent} wants your OK`} id={`ask-${q.id}`}>
      <div className="cz-ask-who">
        <span>{agent} wants your OK</span>
        <span className="cz-mono">{agoText(q.created_at)}</span>
      </div>
      <Html className="cz-ask-q" html={q.text_html} />
      {stale ? (
        <p className="cz-hint" role="status">
          {S.artifact.staleReview}
        </p>
      ) : null}
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => setChanging(true)} disabled={answer.busy || stale} aria-keyshortcuts="c">
          {S.artifact.askForChanges}
          <kbd aria-hidden="true">c</kbd>
        </button>
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void answer.run("approve")}
          disabled={answer.busy || stale}
          aria-keyshortcuts="a"
        >
          Approve
          <kbd aria-hidden="true">a</kbd>
        </button>
      </div>
      {stale ? (
        <div className="cz-more-acts">
          <button type="button" onClick={() => void dismiss.run()} disabled={dismiss.busy}>
            {S.artifact.dismiss}
          </button>
        </div>
      ) : null}
      <ErrorText error={answer.error ?? dismiss.error} />
      {changing && (
        <WriteDialog
          title="What should change?"
          placeholder="What should change?"
          hint={`${agent} reads it the next time it checks, and answers with a new version.`}
          action="Send"
          disabled={stale}
          onClose={() => setChanging(false)}
          onSend={async (text) => {
            await submit("request_changes", text);
            setChanging(false);
          }}
        />
      )}
    </section>
  );
}
