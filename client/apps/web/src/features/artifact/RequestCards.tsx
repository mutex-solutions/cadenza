import { artifactCards } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { AccessRequestCard } from "./cards/AccessRequestCard.tsx";
import { AnsweredCard } from "./cards/AnsweredCard.tsx";
import { AskCard } from "./cards/AskCard.tsx";
import { PublishRequestCards } from "./cards/PublishRequestCards.tsx";
import { ReviewCard } from "./cards/ReviewCard.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";

/**
 * The cards above an artifact's body, only when an agent asks (R32): its
 * review, its questions, your answers it hasn't picked up, then requests to
 * read this. Keys go to the first card of each kind.
 */
export function RequestCards({
  view,
  access,
  agent,
  keys,
  notify,
}: {
  view: ThreadView;
  access: AccessData;
  agent: string;
  keys: boolean;
  notify: Notify;
}) {
  const cards = artifactCards(view);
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
      <PublishRequestCards artifactId={view.thread.id} notify={notify} />
    </div>
  );
}
