import { useEffect, useState, type FormEvent } from "react";
import {
  answerBody,
  answerWords,
  canSend,
  queueAnswer,
  questionWords,
  recommendedNote,
  sendWords,
  wordsKey,
  type ProposalDecision,
  type Recipient,
  type Words,
} from "@cadenza/app-state";
import type { QuestionView, ReplyOutput } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { GoesTo, orAskAgain, sentTo, useGoes } from "../GoesTo.tsx";
import type { Notify } from "../notify.ts";
import { useAnswers } from "./answers.ts";
import { ChoiceList, type Choice } from "./ChoiceList.tsx";
import { answeredBeforePref, QueueHint } from "./QueueHint.tsx";

const DECISIONS: readonly (Choice & { value: ProposalDecision })[] = [
  { value: "approve", label: questionWords.approve, hint: "a", shortcut: "a" },
  { value: "change", label: questionWords.change, hint: "c", shortcut: "c" },
  { value: "reject", label: questionWords.reject, hint: "n", shortcut: "n" },
];

function choicesOf(q: QuestionView): readonly Choice[] {
  if (q.proposal_html) return DECISIONS;
  return (q.choices ?? []).map((c, i) => ({
    value: c,
    label: c,
    note: c === q.recommend ? recommendedNote(q.reason) : undefined,
    hint: i < 9 ? String(i + 1) : undefined,
  }));
}

/** What the text box asks for: it depends on what you picked. */
function boxLabel(q: QuestionView, words: Words, own: boolean): string {
  if (q.proposal_html) return words.decision === "change" ? questionWords.newWording : questionWords.addNote;
  if (!q.choices?.length) return "Your answer";
  return own && !words.choice ? questionWords.writeYourOwn : questionWords.addNote;
}

/** A reload while an answer is on its way would drop it without a word: the browser asks first. */
function useHoldPage(on: boolean): void {
  useEffect(() => {
    if (!on) return;
    const hold = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", hold);
    return () => window.removeEventListener("beforeunload", hold);
  }, [on]);
}

/**
 * The answers, a note, and Send, Add to queue or Skip; again sends it as a correction. Undo takes it back while the
 * agent hasn't picked it up. What is half written is kept until it is sent.
 */
export function AnswerForm({
  q,
  agent,
  notify,
  labelledBy,
  again = false,
  canQueue = false,
  to,
}: {
  q: QuestionView;
  agent: string;
  /** Who gets it; nothing on a server that doesn't say. */
  to?: Recipient;
  notify: Notify;
  /** The id of the question's text: several forms can be on one page. */
  labelledBy: string;
  again?: boolean;
  /** The server takes several answers together, and Skip. */
  canQueue?: boolean;
}) {
  const { client } = useServices();
  const goes = useGoes(to);
  // A half-written answer survives closing the tab: kept in this browser until it's sent.
  const answers = useAnswers();
  const key = again ? wordsKey.again(q.id) : wordsKey.answer(q.id);
  const [words, setWords] = useState<Words>(() => answers.read(key));
  const change = (more: Words) => {
    // Words that change are no longer the ones a send was cut off on.
    const next = { ...words, ...more, failed: undefined };
    setWords(next);
    answers.keep(key, next);
  };
  const choices = choicesOf(q);
  const picked = (q.proposal_html ? words.decision : words.choice) ?? null;
  const pick = (value: string) => change(q.proposal_html ? { decision: value } : { choice: value });

  // The agent named on screen gets it. When the server refuses, who can get it is asked again; the words stay.
  const post = (body: object) =>
    orAskAgain(
      () => client.call("answer", { params: { id: q.id }, body: { ...body, ...(goes.session ? { session_id: goes.session } : {}) } }),
      notify.changed,
    );
  const said = (out: ReplyOutput, done: string) => {
    answeredBeforePref.set(true);
    notify.done(done, async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  };
  const send = useAction(async () => {
    const body = { ...answerBody(q, words), ...(again ? { again } : {}) };
    const out = await sendWords(answers.whileSending(key, words), words, () => post(body));
    said(out, again ? answerWords.correctionSent(agent) : `Sent to ${sentTo(goes, agent)}`);
  });
  // What is written stays, for Answer after all.
  const skip = useAction(async () => said(await post({ skip: true }), questionWords.skipped));
  const busy = send.busy || skip.busy;
  useHoldPage(busy);

  const ready = canSend(q, words) && !busy && goes.ready;
  const trySend = () => {
    if (ready) void send.run();
  };
  const label = boxLabel(q, words, canQueue);
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        trySend();
      }}
      aria-labelledby={labelledBy}
    >
      {choices.length > 0 && <ChoiceList choices={choices} picked={picked} onPick={pick} onSend={trySend} />}
      {(choices.length === 0 || canQueue || !!picked || !!words.note) && (
        <textarea
          className={choices.length ? "cz-field" : "cz-field cz-long"}
          rows={choices.length ? 1 : 3}
          aria-label={label}
          placeholder={label}
          value={words.note ?? ""}
          onChange={(e) => change({ note: e.target.value })}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) trySend();
          }}
        />
      )}
      {words.decision === "change" && (
        <textarea
          className="cz-field cz-reason"
          rows={1}
          aria-label={questionWords.addReason}
          placeholder={questionWords.addReason}
          value={words.why ?? ""}
          onChange={(e) => change({ why: e.target.value })}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) trySend();
          }}
        />
      )}
      <GoesTo goes={goes} />
      {canQueue && !again && <QueueHint />}
      <div className="cz-send">
        {canQueue && !again ? (
          <button type="button" className="cz-link" disabled={busy || !goes.ready} onClick={() => void skip.run()}>
            {questionWords.skip}
          </button>
        ) : (
          <span className="cz-muted">{choices.length ? "Optional" : ""}</span>
        )}
        <span className="cz-send-acts">
          {canQueue && !again && (
            <button type="button" className="cz-btn" disabled={!ready} aria-keyshortcuts="q" onClick={() => queueAnswer(answers, q, words)}>
              {questionWords.addToQueue}
              <kbd aria-hidden="true">q</kbd>
            </button>
          )}
          <button type="submit" className="cz-btn primary" disabled={!ready}>
            {send.busy ? "Sending…" : questionWords.send}
            <kbd aria-hidden="true">enter</kbd>
          </button>
        </span>
      </div>
      <ErrorText error={send.error ?? skip.error} />
      {!busy && !send.error && !skip.error && !!answers.read(key).failed && (
        <p className="cz-hint" role="status">
          {answerWords.notSentYet}
        </p>
      )}
    </form>
  );
}
