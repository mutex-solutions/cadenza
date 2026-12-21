import { artifactCards, workVersion } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { AccessRequestCard } from "./cards/AccessRequestCard.tsx";
import { AnsweredCard } from "./cards/AnsweredCard.tsx";
import { AskCard } from "./cards/AskCard.tsx";
import { PublishRequestCards } from "./cards/PublishRequestCards.tsx";
import { ReviewCard } from "./cards/ReviewCard.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";

/** The cards above an artifact's body, only when an agent asks; keys go to the first card of each kind. */
export function RequestCards({
  view,
  postId,
  onShowPost,
  access,
  agent,
  keys,
  notify,
}: {
  view: ThreadView;
  /** The version shown: cards belong to it. */
  postId?: string;
  /** Shows another version, from the "a question waits on version N" line. */
  onShowPost?: (postId: string) => void;
  access: AccessData;
  agent: string;
  keys: boolean;
  notify: Notify;
}) {
  const cards = artifactCards(view, postId);
  const latestPostId = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  return (
    <div className="cz-cards" id="requests">
      {cards.reviews.map((q, i) => (
        <ReviewCard key={q.id} q={q} agent={agent} latestPostId={latestPostId} keys={keys && i === 0} notify={notify} />
      ))}
      {cards.questions.map((q, i) => (
        <AskCard key={q.id} q={q} agent={agent} keys={keys && i === 0} notify={notify} />
      ))}
      {cards.answered.map((c) => (
        <AnsweredCard key={c.reply.id} card={c} agent={agent} notify={notify} />
      ))}
      {access.requests.map((r, i) => (
        <AccessRequestCard key={r.id} req={r} names={access.names} keys={keys && i === 0} notify={notify} />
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
      <PublishRequestCards artifactId={view.thread.id} notify={notify} />
    </div>
  );
}
