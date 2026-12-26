import { useEffect, useRef, useState } from "react";
import { questionWords, waitingLine } from "@cadenza/app-state";
import { SendAll, SendProblem } from "./SendAll.tsx";
import type { Questions } from "./useQuestions.ts";

/** How long the bar says "All answered" before it goes. */
const DONE_MS = 4000;

/** True for a moment after the last open question got its answer. */
function useJustDone(show: boolean): boolean {
  const [done, setDone] = useState(false);
  const before = useRef(show);
  useEffect(() => {
    const was = before.current;
    before.current = show;
    if (show) setDone(false);
    if (show || !was) return;
    setDone(true);
    const t = setTimeout(() => setDone(false), DONE_MS);
    return () => clearTimeout(t);
  }, [show]);
  return done;
}

/** Stays on top while you scroll: where you are among the questions, what is left, and what waits to be sent. */
export function QuestionBar({ questions, onList }: { questions: Questions; onList: () => void }) {
  const { bar, step } = questions;
  const done = useJustDone(bar.show && bar.steps);
  if (!bar.show) {
    return done && bar.left ? (
      <div className="cz-qbar" role="status">
        {bar.left}
      </div>
    ) : null;
  }
  const where = bar.counts ? bar.position : [bar.position, bar.left].filter(Boolean).join(" · ");
  const queue = bar.waiting > 0 && (
    <>
      <span className="cz-qbar-queue">
        <button type="button" className="cz-qbar-where" onClick={onList}>
          {waitingLine(bar.waiting)}
        </button>
        <SendAll questions={questions} />
      </span>
      <SendProblem questions={questions} />
    </>
  );
  if (!bar.steps) {
    return (
      <div className="cz-qbar" role="group" aria-label={questionWords.waiting}>
        {queue}
      </div>
    );
  }
  return (
    <div className="cz-qbar" role="group" aria-label={questionWords.questions}>
      <span className="cz-qbar-steps">
        <button type="button" className="cz-qbar-step" aria-label={questionWords.previous} disabled={!bar.open} onClick={() => step(-1)}>
          ‹
        </button>
        <button type="button" className="cz-qbar-where" onClick={onList}>
          {where || questionWords.questions}
          {bar.counts && bar.left && <small>{bar.left}</small>}
        </button>
        <button type="button" className="cz-qbar-step" aria-label={questionWords.next} disabled={!bar.open} onClick={() => step(1)}>
          ›
        </button>
      </span>
      {queue}
    </div>
  );
}
