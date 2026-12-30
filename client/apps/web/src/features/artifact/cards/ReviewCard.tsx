import { useContext, useEffect, useRef, useState } from "react";
import {
  agoText,
  answerWords,
  askedText,
  changesBody,
  postParts,
  sendsLine,
  sendWords,
  wordsKey,
  type PostPart,
  type Pressed,
  type Recipient,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { FileRef, PostView, QuestionView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import { computerOf, GoesTo, orAskAgain, sentTo, useGoes } from "../GoesTo.tsx";
import { ReviewComments } from "../questions/ReviewComments.tsx";
import type { Questions } from "../questions/useQuestions.ts";
import { useUnsentLine } from "../useWhenBack.ts";
import { WritersContext } from "../writers.ts";
import { useAnswers } from "./answers.ts";
import type { Notify } from "../notify.ts";
import { WriteDialog, type WithWords } from "../WriteDialog.tsx";

/** Approve and Request changes on one version; again sends the verdict as a correction. a and c press the buttons. */
export function Verdict({
  q,
  agent,
  notify,
  post,
  postId,
  stale = false,
  again = false,
  questions,
  to,
}: {
  q: QuestionView;
  agent: string;
  /** Who gets it; nothing on a server that doesn't say. */
  to?: Recipient;
  notify: Notify;
  /** The version reviewed: its parts can be pointed at. */
  post?: PostView;
  postId?: string;
  stale?: boolean;
  again?: boolean;
  /** What waits goes with the verdict. */
  questions?: Questions;
}) {
  const { client } = useServices();
  const answers = useAnswers();
  const [changing, setChanging] = useState(false);
  const { answering } = useContext(WritersContext);
  const goes = useGoes(to);
  const kept = again ? wordsKey.again(q.id) : wordsKey.changes(q.id);
  const collects = !!questions && !!post && !again && !stale;
  const along = collects && questions.bar.waiting > 0;
  // Never a decision without what waits: not before the server said it takes both, and not on one that doesn't.
  const held = along && !questions.canQueue;
  /** What waited when Send was pressed: its files may take a while to go up. */
  const pressed = useRef<Pressed>(undefined);
  const submit = async (
    verdict: "approve" | "request_changes",
    text?: string,
    part?: PostPart,
    files: FileRef[] = [],
    more: WithWords = {},
  ) => {
    if (along) return questions.send({ questionId: q.id, verdict, text, part, files }, files.length ? pressed.current : undefined);
    const body = {
      verdict,
      ...(text ? await changesBody(client, text, part) : {}),
      ...(files.length ? { files } : {}),
      ...more,
      ...(postId ? { post_id: postId } : {}),
      ...(again ? { again } : {}),
      ...(goes.session ? { session_id: goes.session } : {}),
    };
    const out = await orAskAgain(() => client.call("answer", { params: { id: q.id }, body }), notify.changed);
    const sent = verdict === "approve" ? `Approved. Sent to ${sentTo(goes, agent)}` : "Sent: what should change";
    notify.done(
      again ? answerWords.correctionSent(agent) : sent,
      async () => {
        await client.call("reply-take-back", { params: { id: out.reply } });
      },
      undefined,
      { reply: out.reply, review: true },
    );
  };
  const answer = useAction(() => {
    // What waits is sent by the queue, which keeps its own words.
    if (along) return submit("approve");
    // Approving drops a request for changes written before it.
    const words = answers.read(kept);
    return sendWords(answers.whileSending(kept, words), words, () => submit("approve"));
  });
  useUnsentLine(kept, answer);
  return (
    <>
      {collects && <ReviewComments questions={questions} post={post} />}
      {held && (
        <p className="cz-hint" role="status">
          {questions.held}
        </p>
      )}
      <GoesTo goes={goes} />
      {answering && !again && !stale && <p className="cz-hint cz-goes">{answering}</p>}
      <div className="cz-send two">
        <button
          type="button"
          className="cz-btn"
          onClick={() => setChanging(true)}
          disabled={answer.busy || stale || held}
          aria-keyshortcuts="c"
        >
          {S.artifact.askForChanges}
          <kbd aria-hidden="true">c</kbd>
        </button>
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void answer.run()}
          disabled={answer.busy || stale || held || !goes.ready}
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
          title="What should change?"
          placeholder="What should change?"
          hint={
            along ? (
              sendsLine(questions.bar.waiting - questions.comments.length, questions.comments.length)
            ) : goes.to ? (
              <GoesTo goes={goes} />
            ) : (
              `${agent} reads it the next time it checks, and answers with a new version.`
            )
          }
          action="Send"
          disabled={stale || held || !goes.ready}
          warning={stale ? S.artifact.staleReview : undefined}
          parts={postParts(post)}
          optional={along}
          onClose={() => setChanging(false)}
          onPress={() => void (pressed.current = along ? questions.pressed() : undefined)}
          computer={along ? undefined : computerOf(goes, agent)}
          onSend={async (text, part, _, files, more) => {
            await submit("request_changes", text, part, files, more);
            setChanging(false);
          }}
        />
      )}
    </>
  );
}

/**
 * The agent asked for your OK (`cadenza post --review`). Once a newer round arrives, verdicts are disabled and the
 * stale card can be dismissed, as can one whose agent can't get an answer any more.
 */
export function ReviewCard({
  q,
  agent,
  goes,
  notify,
  posts,
  questions,
}: {
  q: QuestionView;
  agent: string;
  goes?: Recipient;
  notify: Notify;
  posts: PostView[];
  questions?: Questions;
}) {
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
      <Html className="cz-ask-q" html={askedText(q)} />
      {stale ? (
        <p className="cz-hint" role="status">
          {S.artifact.staleReview}
        </p>
      ) : null}
      <Verdict
        q={q}
        agent={agent}
        to={goes}
        notify={notify}
        post={posts.find((p) => p.id === postId)}
        postId={postId}
        stale={stale}
        questions={questions}
      />
      {stale || goes?.blocked ? (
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
