import { useContext, type ReactNode } from "react";
import { artifactCards, elsewhereLine, waitingElsewhere, workVersion } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { AccessRequestCard } from "./cards/AccessRequestCard.tsx";
import { AnsweredCard } from "./cards/AnsweredCard.tsx";
import { useUnsent } from "./cards/answers.ts";
import { PublishRequestCards } from "./cards/PublishRequestCards.tsx";
import { ReviewCard } from "./cards/ReviewCard.tsx";
import { useSecondPress } from "./cards/useSecondPress.ts";
import { UnsentCard } from "./cards/UnsentCard.tsx";
import { answeredBy, askedBy } from "./GoesTo.tsx";
import { ReadCard } from "./member/ReadCard.tsx";
import type { Notify } from "./notify.ts";
import type { Questions } from "./questions/useQuestions.ts";
import type { AccessData } from "./useArtifactAccess.ts";
import { WritersContext } from "./writers.ts";

/** The cards above an artifact's body: what an agent asks, and what you wrote for it and couldn't send. Each button shows the key that presses it. */
export function RequestCards({
  view,
  postId,
  onShowPost,
  access,
  agent,
  notify,
  questions,
  top,
  received = false,
  viewsOnly = false,
}: {
  /** Somebody else's, which you can only view: nothing here is yours to answer. */
  viewsOnly?: boolean;
  received?: boolean;
  view: ThreadView;
  /** The version shown: cards belong to it. */
  postId?: string;
  /** Shows another version, from the "a question waits on version N" line. */
  onShowPost?: (postId: string) => void;
  access: AccessData;
  agent: string;
  notify: Notify;
  questions: Questions;
  /** The questions about the whole version. */
  top: ReactNode;
}) {
  const { judge } = useContext(WritersContext);
  const cards = artifactCards(view, postId, judge);
  const verdicts = cards.answered.filter((c) => c.question.review);
  const unsent = useUnsent(view, postId, judge, viewsOnly);
  const waiting = [...cards.reviews, ...cards.questions, ...access.requests].map((c) => c.id);
  const onlyFirstPress = useSecondPress(view.thread.id, waiting);
  return (
    <div className="cz-cards" id="requests" onClickCapture={onlyFirstPress}>
      {cards.reviews.map((q) =>
        viewsOnly ? (
          <ReadCard key={q.id} q={q} posts={view.posts} />
        ) : (
          <ReviewCard key={q.id} q={q} {...askedBy(q.asked_by, access, agent)} posts={view.posts} notify={notify} questions={questions} />
        ),
      )}
      {top}
      {unsent.map((u) => (
        <UnsentCard key={u.key} unsent={u} />
      ))}
      {verdicts.map((c) =>
        viewsOnly ? (
          <ReadCard key={c.reply.id} q={c.question} reply={c.reply} posts={view.posts} />
        ) : (
          <AnsweredCard
            key={c.reply.id}
            card={c}
            {...answeredBy(c.reply.to, c.question.asked_by, access, agent)}
            posts={view.posts}
            notify={notify}
          />
        ),
      )}
      {access.requests.map((r) => (
        <AccessRequestCard received={received} key={r.id} req={r} names={access.names} notify={notify} />
      ))}
      {waitingElsewhere(view, postId).map((w) => {
        const p = w.post;
        return (
          <p key={p?.id ?? "gone"} className="cz-elsewhere">
            {elsewhereLine(w, workVersion(view.posts, p?.id), !!p)}
            {onShowPost && p ? (
              <>
                {" · "}
                <button type="button" className="cz-link" onClick={() => onShowPost(p.id)}>
                  Show
                </button>
              </>
            ) : null}
          </p>
        );
      })}
      <PublishRequestCards
        artifactId={view.thread.id}
        notify={notify}
        above={cards.reviews.length + cards.questions.length + cards.answered.length + access.requests.length}
      />
    </div>
  );
}
