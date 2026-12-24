import { artifactCards, workVersion } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { AccessRequestCard } from "./cards/AccessRequestCard.tsx";
import { AnsweredCard } from "./cards/AnsweredCard.tsx";
import { useUnsent } from "./cards/answers.ts";
import { AskCard } from "./cards/AskCard.tsx";
import { PublishRequestCards } from "./cards/PublishRequestCards.tsx";
import { ReviewCard } from "./cards/ReviewCard.tsx";
import { UnsentCard } from "./cards/UnsentCard.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";

/** The cards above an artifact's body: what an agent asks, and what you wrote for it and couldn't send. Each button shows the key that presses it. */
export function RequestCards({
  view,
  postId,
  onShowPost,
  access,
  agent,
  notify,
}: {
  view: ThreadView;
  /** The version shown: cards belong to it. */
  postId?: string;
  /** Shows another version, from the "a question waits on version N" line. */
  onShowPost?: (postId: string) => void;
  access: AccessData;
  agent: string;
  notify: Notify;
}) {
  const cards = artifactCards(view, postId);
  const unsent = useUnsent(view, postId);
  return (
    <div className="cz-cards" id="requests">
      {cards.reviews.map((q) => (
        <ReviewCard key={q.id} q={q} agent={agent} posts={view.posts} notify={notify} />
      ))}
      {cards.questions.map((q) => (
        <AskCard key={q.id} q={q} agent={agent} notify={notify} />
      ))}
      {unsent.map((u) => (
        <UnsentCard key={u.key} unsent={u} />
      ))}
      {cards.answered.map((c) => (
        <AnsweredCard key={c.reply.id} card={c} agent={agent} posts={view.posts} notify={notify} />
      ))}
      {access.requests.map((r) => (
        <AccessRequestCard key={r.id} req={r} names={access.names} notify={notify} />
      ))}
      {cards.elsewhere.map((q) => {
        const p = view.posts.find((x) => x.id === q.post_id);
        const n = workVersion(view.posts, p?.id);
        return (
          <p key={q.id} className="cz-elsewhere">
            {q.review ? "A review" : "A question"} waits {n ? `on version ${n}` : p ? "in its own tab" : "on another version"}
            {onShowPost && p ? (
              <>
                {" · "}
                <button type="button" className="cz-link" onClick={() => onShowPost(p.id)}>
                  Show it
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
