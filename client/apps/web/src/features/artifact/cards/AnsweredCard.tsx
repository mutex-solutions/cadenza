import { useEffect, useRef, useState } from "react";
import { answerSummary, type AnsweredCard as Answered, answerWords, correctionArrived, notPickedUp, wordsKey } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import type { Notify } from "../notify.ts";
import { useAnswers } from "./answers.ts";
import { AnswerForm } from "./AskCard.tsx";
import { Verdict } from "./ReviewCard.tsx";

/**
 * An answer you sent. Until the agent has it, Change takes it back: the question opens again, or the answer it
 * corrected stands again. Once the agent has it, Answer again sends a correction; one half written is open again.
 * When that session has ended, it says so instead.
 */
export function AnsweredCard({ card, agent, posts, notify }: { card: Answered; agent: string; posts: PostView[]; notify: Notify }) {
  const { client } = useServices();
  const { question: q, reply } = card;
  const box = useRef<HTMLElement>(null);
  const answers = useAnswers();
  const [opened, setOpened] = useState(() => {
    const { sending, ...words } = answers.read(wordsKey.again(q.id));
    return (
      !sending &&
      Object.keys(words).length > 0 &&
      !correctionArrived(
        words,
        reply,
        posts.find((p) => p.id === reply.post),
      )
    );
  });
  const pressed = useRef(false);
  const again = opened && card.canAnswerAgain;
  const ended = !!reply.session_ended;
  useEffect(() => {
    // The button that opened the form is gone: focus goes to the first answer.
    if (again && pressed.current) box.current?.querySelector<HTMLElement>("[role=radio], textarea, .cz-send button")?.focus();
  }, [again]);
  const takeBack = useAction(async () => {
    await client.call("reply-take-back", { params: { id: reply.id } });
    notify.done(reply.correction ? answerWords.correctionTakenBack(agent) : "Taken back. Nothing was sent");
  });
  const picked = reply.delivered ? `${agent} has it` : notPickedUp(reply);
  return (
    <section
      className={again ? "cz-ask answered again" : "cz-ask answered"}
      id={`answered-${q.id}`}
      aria-label="Your answer"
      aria-labelledby={`answered-${q.id} asked-${q.id}`}
      ref={box}
    >
      <Html className="cz-asked" id={`asked-${q.id}`} html={q.text_html || (reply.question_text ?? "")} />
      <span className="cz-ans-ck" aria-hidden="true">
        ✓
      </span>
      <span className="cz-answered-text">
        {/* With a part named, the words show at its pin in the document. */}
        {answerSummary(reply.spot ? { ...reply, text: undefined } : reply, posts)}
        <small className={reply.delivered ? "cz-deliv got" : "cz-deliv"}>
          {reply.correction ? `${answerWords.correction} · ${picked}` : picked}
        </small>
      </span>
      {card.canTakeBack && (
        <button type="button" className="cz-link" onClick={() => void takeBack.run()} disabled={takeBack.busy}>
          Change
        </button>
      )}
      {card.canAnswerAgain && (
        <button
          type="button"
          className="cz-link"
          onClick={() => {
            pressed.current = true;
            setOpened(!again);
          }}
        >
          {again ? "Cancel" : answerWords.again}
        </button>
      )}
      <ErrorText error={takeBack.error} />
      {again && (
        <p className="cz-hint" role={ended ? "status" : undefined}>
          {ended ? answerWords.sessionEnded(agent) : answerWords.correctionHint(agent)}
        </p>
      )}
      {again &&
        !ended &&
        (q.review ? (
          <Verdict q={q} agent={agent} notify={notify} post={posts.find((p) => p.id === reply.post)} postId={reply.post} again />
        ) : (
          <AnswerForm q={q} agent={agent} notify={notify} labelledBy={`asked-${q.id}`} again />
        ))}
    </section>
  );
}
