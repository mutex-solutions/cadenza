import { useContext, useEffect, useState, useSyncExternalStore, type FormEvent } from "react";
import {
  answerBody,
  artifactsBody,
  attachArtifactWords,
  answerWords,
  canSend,
  filesMayWait,
  queueAnswer,
  questionWords,
  recommendedNote,
  sameWords,
  sendWords,
  wordsKey,
  type ProposalDecision,
  type Recipient,
  type Words,
} from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";
import type { QuestionView, ReplyOutput } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { composing, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { computerOf, GoesTo, orAskAgain, sentTo, useGoes } from "../GoesTo.tsx";
import { Attachments } from "../attach/Attachments.tsx";
import { useAttached } from "../attach/useAttached.ts";
import type { Notify } from "../notify.ts";
import { useUnsentLine } from "../useWhenBack.ts";
import { WritersContext } from "../writers.ts";
import { subscribeAnswers, useAnswers } from "./answers.ts";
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
 * agent hasn't picked it up. What is half written is kept until it is sent. The owner can dismiss a question whose
 * agent can't get an answer any more.
 */
export function AnswerForm({
  q,
  agent,
  notify,
  labelledBy,
  again = false,
  canQueue = false,
  explain = false,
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
  /** Says what Add to queue and Skip do, until you have used one. */
  explain?: boolean;
}) {
  const { client } = useServices();
  const { answering, judge } = useContext(WritersContext);
  const goes = useGoes(to);
  // A half-written answer survives closing the tab: kept in this browser until it's sent.
  const answers = useAnswers();
  const key = again ? wordsKey.again(q.id) : wordsKey.answer(q.id);
  // The queue takes no artifacts.
  const alone = useSyncExternalStore(subscribeAnswers, () => !!answers.read(key).artifacts);
  const [words, setWords] = useState<Words>(() => answers.read(key));
  const change = (more: Words) => {
    // Words that change are no longer the ones a send was cut off on.
    const { files, artifacts } = answers.read(key);
    const next = { ...words, ...more, files, artifacts, failed: undefined };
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
  const [answeredHere, setAnsweredHere] = useState(false);
  const said = (out: ReplyOutput, done: string) => {
    setAnsweredHere(true);
    answeredBeforePref.set(true);
    notify.done(
      done,
      async () => {
        const wait = client.call("reply-take-back", { params: { id: out.reply } });
        if (!again) notify.reopen?.(q.id, out.reply, wait);
        await wait;
      },
      undefined,
      { reply: out.reply },
    );
  };
  const reopening = notify.reopening?.question === q.id && !again ? notify.reopening : undefined;
  const attached = useAttached(key, () => [send, queue].forEach((a) => a.setError(null)));
  const send = useAction(async () => {
    if (reopening) {
      // Undo reports its own error. Leave the new words untouched on refusal.
      try {
        await reopening.wait;
      } catch {
        return;
      }
    }
    await attached.settle();
    const { files, artifacts } = answers.read(key);
    const now = { ...words, files, artifacts };
    const body = { ...answerBody(q, now), ...artifactsBody(now), ...(again ? { again } : {}) };
    // Words typed while a file still went up are not the ones being sent, and stay.
    const keep = sameWords(answers.read(key), now) ? answers.whileSending(key, now) : () => undefined;
    const out = await sendWords(keep, now, () => post(body));
    attached.sent();
    said(out, again ? answerWords.correctionSent(agent) : `Sent to ${sentTo(goes, agent)}`);
  });
  // What is written stays, for Answer after all.
  const skip = useAction(async () => said(await post({ skip: true }), questionWords.skipped));
  const queue = useAction(async () => {
    if (attached.files.length) {
      await attached.settle();
      await filesMayWait(client, answers.read(key));
    }
    // What was changed while a file went up counts; without enough left to say it stays in the form.
    const now = answers.read(key);
    if (!canSend(q, now)) return;
    queueAnswer(answers, q, now);
    attached.queued();
  });
  const dismiss = useAction(async () => {
    await client.call("dismiss", { params: { id: q.id } });
    answers.keep(key, {});
    attached.sent();
    notify.changed();
  });
  useUnsentLine(key, send, skip, queue, dismiss);
  /** What went wrong with the one pressed before is over. */
  const start = (action: { run: () => Promise<unknown> }) => {
    [send, skip, queue, dismiss].forEach((a) => a.setError(null));
    void action.run();
  };
  const failed = send.error ?? skip.error ?? queue.error ?? dismiss.error;
  const busy = send.busy || skip.busy || queue.busy || dismiss.busy;
  useHoldPage(busy);
  const goingUp = attached.files.some((f) => f.state === "up");

  const enough = canSend(q, words);
  const ready = !reopening?.failed && enough && !busy && !goingUp && goes.ready;
  const trySend = () => {
    if (ready) start(send);
  };
  // Files can't go alone: there is always a place for the words that go with them.
  const withFiles = attached.files.length > 0;
  const label = boxLabel(q, words, canQueue || withFiles);
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        trySend();
      }}
      aria-labelledby={labelledBy}
      {...attached.takes(busy)}
    >
      {choices.length > 0 && <ChoiceList choices={choices} picked={picked} onPick={pick} onSend={trySend} />}
      {(choices.length === 0 || canQueue || withFiles || !!picked || !!words.note) && (
        <textarea
          className={choices.length ? "cz-field" : "cz-field cz-long"}
          rows={choices.length ? 1 : 3}
          aria-label={label}
          placeholder={label}
          value={words.note ?? ""}
          onChange={(e) => change({ note: e.target.value })}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !composing(e.nativeEvent) && (e.ctrlKey || e.metaKey)) trySend();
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
            if (e.key === "Enter" && !composing(e.nativeEvent) && (e.ctrlKey || e.metaKey)) trySend();
          }}
        />
      )}
      <Attachments
        keepAs={key}
        attached={attached}
        off={busy}
        inline={goes.to?.choices.length === 0}
        needsWords={!enough}
        said={failed ? errorLine(failed) : undefined}
        computer={computerOf(goes, agent)}
        onChange={() => [send, queue].forEach((a) => a.setError(null))}
      >
        <GoesTo goes={goes} />
      </Attachments>
      {answering && !again && <p className="cz-hint cz-goes">{answering}</p>}
      {alone && canQueue && !again && <p className="cz-hint">{attachArtifactWords.notQueued}</p>}
      {canQueue && explain && !answeredHere && !alone && <QueueHint />}
      <div className="cz-send">
        {canQueue && !again ? (
          <button type="button" className="cz-link" disabled={busy || !goes.ready} onClick={() => start(skip)}>
            {questionWords.skip}
          </button>
        ) : (
          <span className="cz-muted">{choices.length ? "Optional" : ""}</span>
        )}
        <span className="cz-send-acts">
          {canQueue && !again && (
            <button type="button" className="cz-btn" disabled={!ready || alone} aria-keyshortcuts="q" onClick={() => start(queue)}>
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
      {!again && !judge && goes.to?.blocked && (
        <div className="cz-more-acts">
          <button type="button" disabled={busy} onClick={() => start(dismiss)}>
            {S.artifact.dismiss}
          </button>
        </div>
      )}
      <ErrorText error={failed} />
      {!busy && !send.error && !skip.error && !!answers.read(key).failed && (
        <p className="cz-hint" role="status">
          {answerWords.notSentYet}
        </p>
      )}
    </form>
  );
}
