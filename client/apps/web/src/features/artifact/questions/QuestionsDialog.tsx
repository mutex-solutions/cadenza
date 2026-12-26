import { useContext, useEffect, useRef, useState } from "react";
import {
  answerSummary,
  approvedLine,
  askedLine,
  changeWaiting,
  isAnothers,
  questionWords,
  recommendedRest,
  takeOut,
  waitingAnswer,
  type Asked,
  type Who,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { Segmented } from "@cadenza/ui-web";
import { useAnswers } from "../cards/answers.ts";
import { WritersContext } from "../writers.ts";
import { Dialog } from "../ui/Dialog.tsx";
import { CommentRows } from "./ReviewComments.tsx";
import { SendAll, SendProblem } from "./SendAll.tsx";
import { useApprovals } from "./useApprovals.ts";
import type { Questions } from "./useQuestions.ts";
import { WaitingRow } from "./WaitingRow.tsx";

const FILTERS = [
  { value: "all", label: questionWords.all },
  { value: "open", label: questionWords.open },
] as const;

function stateLine(a: Asked, posts: PostView[], who: Who): string {
  switch (a.state) {
    case "open":
      return questionWords.notAnswered;
    case "waiting":
      return questionWords.waiting;
    case "withdrawn":
      return questionWords.withdrawn;
    case "skipped":
      return a.reply && isAnothers(who(a.reply)) ? answerSummary(a.reply, posts, who(a.reply)) : questionWords.skipped;
    case "answered":
      return a.reply ? answerSummary(a.reply, posts, who(a.reply)) : "";
  }
}

/** What "Approve open proposals" did, with Undo. It takes the focus of the button that went, so it is read out. */
function Approved({ count, onUndo }: { count: number; onUndo: () => void }) {
  const line = useRef<HTMLParagraphElement>(null);
  useEffect(() => line.current?.focus(), []);
  return (
    <p ref={line} tabIndex={-1} className="cz-approved">
      {approvedLine(count)}{" "}
      <button type="button" className="cz-link" onClick={onUndo}>
        Undo
      </button>
    </p>
  );
}

/** What waits to be sent: look it over, change or take out, then send all of it. */
function Queue({ questions, post, onGo }: { questions: Questions; post?: PostView; onGo: (id: string) => void }) {
  const answers = useAnswers();
  const { asked, comments, bar, canQueue } = questions;
  const waiting = asked.filter((a) => a.state === "waiting");
  const box = useRef<HTMLElement>(null);
  const approvals = useApprovals(asked, canQueue);
  const rest = canQueue ? recommendedRest(asked, answers.read) : [];
  const recommend = () => {
    approvals.recommend();
    // The button goes with what it answered: the focus stays in the dialog, and the list where it is.
    box.current?.focus({ preventScroll: true });
  };
  return (
    <section ref={box} tabIndex={-1} className="cz-queue" aria-label={questionWords.waiting}>
      {approvals.approved > 0 && (
        <Approved
          key={approvals.approvals}
          count={approvals.approved}
          onUndo={() => {
            approvals.undo();
            // Undo goes with its line: the focus stays in the dialog.
            box.current?.focus();
          }}
        />
      )}
      {bar.waiting > 0 && <h3>{questionWords.waiting}</h3>}
      {waiting.length > 0 && (
        <ul className="cz-waiting">
          {waiting.map(({ q }) => {
            const text = askedLine(q);
            return (
              <WaitingRow
                key={q.id}
                about={text}
                onChange={() => {
                  changeWaiting(answers, q);
                  onGo(q.id);
                }}
                onTakeOut={() => takeOut(answers, q)}
              >
                {text}
                <b> {waitingAnswer(q, answers.read(q.id))}</b>
              </WaitingRow>
            );
          })}
        </ul>
      )}
      {comments.length > 0 && post && <CommentRows comments={comments} post={post} named />}
      {bar.waiting > 0 && (
        <div className="cz-send">
          <SendAll questions={questions} wait={approvals.fresh} />
        </div>
      )}
      <SendProblem questions={questions} />
      <div className="cz-bulk">
        {rest.length > 0 && (
          <button type="button" className="cz-link" disabled={approvals.fresh} onClick={recommend}>
            {questionWords.useRecommended} ({rest.length})
          </button>
        )}
        {approvals.open > 0 && (
          <button type="button" className="cz-link" disabled={approvals.fresh} onClick={approvals.approve}>
            {questionWords.approveOpen} ({approvals.open})
          </button>
        )}
      </div>
    </section>
  );
}

/** What waits, then the other questions of the version, or only the open ones; a press goes to the question. */
export default function QuestionsDialog({
  questions,
  posts,
  postId,
  onClose,
}: {
  questions: Questions;
  posts: PostView[];
  postId?: string;
  onClose: () => void;
}) {
  const { who } = useContext(WritersContext);
  const [filter, setFilter] = useState<"all" | "open">("all");
  const go = (id: string) => {
    onClose();
    questions.goTo(id);
  };
  const rows = questions.asked.filter((a) => (filter === "all" ? a.state !== "waiting" : a.state === "open"));
  return (
    <Dialog title={questionWords.questions} onClose={onClose}>
      <Queue questions={questions} post={posts.find((p) => p.id === postId)} onGo={go} />
      <Segmented label="Show" options={FILTERS} value={filter} onChange={setFilter} small />
      {rows.length === 0 && <p className="cz-hint">{questionWords.nothingOpen}</p>}
      <ul className="cz-qlist">
        {rows.map((a, i) => (
          // One without a group after a group stands apart, or it would read as part of it.
          <li key={a.q.id} className={!a.q.group && rows[i - 1]?.q.group ? "cz-qlist-apart" : undefined}>
            {a.q.group && a.q.group !== rows[i - 1]?.q.group && <h3>{a.q.group}</h3>}
            <button type="button" className="cz-qlist-row" onClick={() => go(a.q.id)}>
              <span>{askedLine(a.q)}</span>
              <small>{stateLine(a, posts, who)}</small>
            </button>
          </li>
        ))}
      </ul>
    </Dialog>
  );
}
