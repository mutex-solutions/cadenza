import { answerSummary, type AnsweredCard as Answered } from "@cadenza/app-state";
import { useServices } from "../../../app/services.tsx";
import { ErrorText } from "../../../components/ErrorText.tsx";
import { useAction } from "../../../lib/useAsync.ts";
import type { Notify } from "../notify.ts";

/**
 * An answer you sent, and whether the agent has it. Until it does, Take back
 * removes it and the question opens again (reply-take-back).
 */
export function AnsweredCard({ card, agent, notify }: { card: Answered; agent: string; notify: Notify }) {
  const { client } = useServices();
  const takeBack = useAction(async () => {
    await client.call("reply-take-back", { params: { id: card.reply.id } });
    notify.done("Taken back");
  });
  return (
    <section className="cz-ask answered" aria-label="Your answer">
      <span className="cz-check" aria-hidden="true">
        ✓
      </span>
      <span className="cz-answered-text">
        {answerSummary(card.reply)}
        <small className={card.reply.delivered ? "cz-deliv got" : "cz-deliv"}>
          {card.reply.delivered ? `${agent} has it` : "Not picked up yet"}
        </small>
      </span>
      {card.canTakeBack && (
        <button type="button" className="cz-link" onClick={() => void takeBack.run()} disabled={takeBack.busy}>
          Take back
        </button>
      )}
      <ErrorText error={takeBack.error} />
    </section>
  );
}
