import { useContext, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import {
  agoText,
  type AnsweredCard as Answered,
  answerWords,
  askedText,
  correctionArrived,
  isAnothers,
  notPickedUp,
  questionWords,
  type Recipient,
  wordsKey,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { ErrorText, useAction, useOpeningClick } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { S } from "@cadenza/strings";
import type { Notify } from "../notify.ts";
import { answerWithNames } from "../mentions/replyWords.tsx";
import { SentFiles } from "../post/SentFiles.tsx";
import { WritersContext } from "../writers.ts";
import { useAnswers } from "./answers.ts";
import { AnswerForm } from "./AnswerForm.tsx";
import { AskedText } from "./AskedText.tsx";
import { Verdict } from "./ReviewCard.tsx";

/** Whether the question's text is cut off by its two lines; it follows the card's width. */
function useCut(box: RefObject<HTMLElement | null>, html: string): boolean {
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = box.current?.querySelector(".cz-asked");
    if (!el) return;
    const measure = () => setCut(el.scrollHeight - el.clientHeight > 1);
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const seen = new ResizeObserver(measure);
    seen.observe(el);
    return () => seen.disconnect();
  }, [box, html]);
  return cut;
}

/**
 * An answer you or somebody else gave; on somebody else's artifact only your own can be changed. Until the agent has it, Change takes it back: the question opens again, or the answer it
 * corrected stands again. Once the agent has it, Answer again sends a correction; one half written is open again.
 * When that session has ended, it says so instead.
 */
export function AnsweredCard({
  card,
  agent,
  goes,
  posts,
  notify,
}: {
  card: Answered;
  agent: string;
  /** Who gets a correction. */
  goes?: Recipient;
  posts: PostView[];
  notify: Notify;
}) {
  const { client } = useServices();
  const { question: q, reply } = card;
  const { who } = useContext(WritersContext);
  const by = who(reply);
  const others = isAnothers(by);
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
  const asked = askedText(q) || (reply.question_text ?? "");
  const [whole, setWhole] = useState(false);
  const cut = useCut(box, asked);
  const refused =
    notify.reopening?.failed && notify.reopening.reply === reply.id && Object.keys(answers.read(wordsKey.answer(q.id))).length > 0;
  const again = opened && card.canAnswerAgain;
  useOpeningClick(again); // Answer again becomes Cancel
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
      className={`cz-ask answered${again || refused ? " again" : ""}${whole ? " whole" : ""}`}
      id={`answered-${q.id}`}
      aria-label={others ? S.member.answered : "Your answer"}
      aria-labelledby={`answered-${q.id} asked-${q.id}`}
      ref={box}
    >
      <AskedText q={q} id={`asked-${q.id}`} instead={reply.question_text} whole={whole} />
      {!again && (cut || whole) && (
        <div className="cz-asked-more">
          <button type="button" className="cz-link" aria-expanded={whole} onClick={() => setWhole(!whole)}>
            {whole ? answerWords.showLess : answerWords.showAll}
          </button>
        </div>
      )}
      <span className="cz-ans-ck" aria-hidden="true">
        ✓
      </span>
      <span className="cz-answered-text">
        {/* With a part named, the words show at its pin in the document. */}
        {answerWithNames({ ...reply, files: undefined, ...(reply.spot ? { text: undefined } : {}) }, posts, by)}
        <SentFiles files={reply.files} />
        <small className={reply.delivered ? "cz-deliv got" : "cz-deliv"}>
          {[others && agoText(reply.created_at), reply.correction && answerWords.correction, picked].filter(Boolean).join(" · ")}
        </small>
      </span>
      {card.canTakeBack && (
        <button type="button" className="cz-link" onClick={() => void takeBack.run()} disabled={takeBack.busy}>
          {reply.skipped ? questionWords.answerAfterAll : others ? answerWords.takeBack : "Change"}
        </button>
      )}
      {card.canAnswerAgain && (
        <button
          type="button"
          className="cz-link"
          onClick={() => {
            pressed.current = true;
            const left = answers.read(wordsKey.answer(q.id));
            if (reply.skipped && !again && Object.keys(left).length > 0) {
              // What you had written before you skipped.
              answers.keep(wordsKey.again(q.id), left);
              answers.keep(wordsKey.answer(q.id), {});
            }
            setOpened(!again);
          }}
        >
          {again ? "Cancel" : reply.skipped ? questionWords.answerAfterAll : answerWords.again}
        </button>
      )}
      <ErrorText error={takeBack.error} />
      {refused && !again && <AnswerForm q={q} agent={agent} notify={notify} labelledBy={`asked-${q.id}`} to={goes} />}
      {again && (
        <p className="cz-hint" role={ended ? "status" : undefined}>
          {ended ? answerWords.sessionEnded(agent) : answerWords.correctionHint(agent, others)}
        </p>
      )}
      {again &&
        !ended &&
        (q.review ? (
          <Verdict q={q} agent={agent} notify={notify} post={posts.find((p) => p.id === reply.post)} postId={reply.post} to={goes} again />
        ) : (
          <AnswerForm q={q} agent={agent} notify={notify} labelledBy={`asked-${q.id}`} to={goes} again />
        ))}
    </section>
  );
}
