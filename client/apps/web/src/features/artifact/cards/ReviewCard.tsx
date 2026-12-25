import { useEffect, useState } from "react";
import { agoText, answerWords, changesBody, postParts, sendWords, wordsKey, type PostPart } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import { useAnswers } from "./answers.ts";
import type { Notify } from "../notify.ts";
import { WriteDialog } from "../WriteDialog.tsx";

/** Approve and Ask for changes on one version; again sends the verdict as a correction. a and c press the buttons. */
export function Verdict({
  q,
  agent,
  notify,
  post,
  postId,
  stale = false,
  again = false,
}: {
  q: QuestionView;
  agent: string;
  notify: Notify;
  /** The version reviewed: its parts can be pointed at. */
  post?: PostView;
  postId?: string;
  stale?: boolean;
  again?: boolean;
}) {
  const { client } = useServices();
  const answers = useAnswers();
  const [changing, setChanging] = useState(false);
  const kept = again ? wordsKey.again(q.id) : wordsKey.changes(q.id);
  const submit = async (verdict: "approve" | "request_changes", text?: string, part?: PostPart) => {
    const out = await client.call("answer", {
      params: { id: q.id },
      body: {
        verdict,
        ...(text ? await changesBody(client, text, part) : {}),
        ...(postId ? { post_id: postId } : {}),
        ...(again ? { again } : {}),
      },
    });
    const sent = verdict === "approve" ? `Approved. Sent to ${agent}` : "Sent: what should change";
    notify.done(again ? answerWords.correctionSent(agent) : sent, async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  };
  const answer = useAction(() => {
    // Approving drops a request for changes written before it.
    const words = answers.read(kept);
    return sendWords(answers.whileSending(kept, words), words, () => submit("approve"));
  });
  return (
    <>
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => setChanging(true)} disabled={answer.busy || stale} aria-keyshortcuts="c">
          {S.artifact.askForChanges}
          <kbd aria-hidden="true">c</kbd>
        </button>
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void answer.run()}
          disabled={answer.busy || stale}
          aria-keyshortcuts="a"
        >
          Approve
          <kbd aria-hidden="true">a</kbd>
        </button>
      </div>
      <ErrorText error={answer.error} />
      {changing && (
        <WriteDialog
          keepAs={kept}
          about={<Html className="cz-about" html={q.text_html} />}
          title="What should change?"
          placeholder="What should change?"
          hint={`${agent} reads it the next time it checks, and answers with a new version.`}
          action="Send"
          disabled={stale}
          warning={stale ? S.artifact.staleReview : undefined}
          parts={postParts(post)}
          onClose={() => setChanging(false)}
          onSend={async (text, part) => {
            await submit("request_changes", text, part);
            setChanging(false);
          }}
        />
      )}
    </>
  );
}

/**
 * The agent asked for your OK (`cadenza post --review`). Once a newer round arrives, verdicts are disabled and the
 * stale card can be dismissed.
 */
export function ReviewCard({ q, agent, notify, posts }: { q: QuestionView; agent: string; notify: Notify; posts: PostView[] }) {
  const { client } = useServices();
  const latestPostId = [...posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const [openedRound, setOpenedRound] = useState<string | undefined>(q.post_id || latestPostId);
  useEffect(() => {
    if (!openedRound && latestPostId) setOpenedRound(latestPostId);
  }, [openedRound, latestPostId]);
  const postId = q.post_id || openedRound || latestPostId;
  const stale = !!postId && !!latestPostId && postId !== latestPostId;
  const dismiss = useAction(async () => {
    await client.call("dismiss", { params: { id: q.id } });
    notify.changed();
  });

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
      <Verdict q={q} agent={agent} notify={notify} post={posts.find((p) => p.id === postId)} postId={postId} stale={stale} />
      {stale ? (
        <div className="cz-more-acts">
          <button type="button" onClick={() => void dismiss.run()} disabled={dismiss.busy}>
            {S.artifact.dismiss}
          </button>
        </div>
      ) : null}
      <ErrorText error={dismiss.error} />
    </section>
  );
}
