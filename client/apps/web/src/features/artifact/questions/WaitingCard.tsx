import { useEffect } from "react";
import { changeWaiting, questionWords, takeOut, waitingAnswer } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { AskedText } from "../cards/AskedText.tsx";
import { useAnswers } from "../cards/answers.ts";
import { answeredBeforePref } from "../cards/QueueHint.tsx";

/** A question whose answer waits in the queue: what you will send, and Change or Remove. */
export function WaitingCard({ q, titled }: { q: QuestionView; titled: boolean }) {
  const answers = useAnswers();
  useEffect(() => answeredBeforePref.set(true), []);
  return (
    <section className="cz-ask answered" aria-label={questionWords.waiting} id={`ask-${q.id}`}>
      <AskedText q={q} titled={titled} />
      <span className="cz-answered-text">
        {waitingAnswer(q, answers.read(q.id))}
        <small className="cz-deliv">{questionWords.waiting}</small>
      </span>
      <button type="button" className="cz-link" onClick={() => changeWaiting(answers, q)}>
        {questionWords.change}
      </button>
      <button type="button" className="cz-link" onClick={() => takeOut(answers, q)}>
        {questionWords.takeOut}
      </button>
    </section>
  );
}
