import { useEffect, useRef, useState, useSyncExternalStore, type Dispatch, type SetStateAction } from "react";
import {
  answerBody,
  artifactsBody,
  answerWords,
  askServer,
  canSend,
  filesMayWait,
  keptFiles,
  changeWaiting,
  keepWhileSending,
  questionWords,
  queueAnswer,
  saidIn,
  sendQueue,
  sendWords,
  namesOf,
  notSentLine,
  sentLine,
  takeOut,
  waitingNow,
  waitsStill,
  wordsKey,
  type Asked,
  type AttachPlace,
  type Goes,
  type Pressed,
  type QueuedComment,
  type ReviewDecision,
  type Words,
  type WordsStore,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ReplyOutput, ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../../app/shell";
import { useSourceHere, useWhenBack } from "../../../app/useWhenBack";
import { errorText, useApp } from "../../../context";
import type { QuestionAct } from "../../../lib/hostQuestions";
import { choose } from "../../../lib/questionCard";
import { unsent } from "../../../lib/unsent";
import { haptics } from "../../../native/haptics";
import { attachingOf, wordsPlace } from "../attach/attaching";
import type { useAsked } from "./useAsked";

/** What is open over the artifact: the list of questions, or the sheet to write one answer in. */
export type QuestionSheet = { name: "list" } | { name: "answer"; id: string; again?: boolean; pick?: "files" | "picture" | "artifact" };

const ASK_AGAIN_MS = 5000;

/**
 * Whether the server takes a queue of answers and skips (together); undefined until it has said so, and it is asked again
 * while it can't be reached. canQueue: answers can be collected here, also while the server can't be reached.
 */
function useTogether(ask: boolean): { together: boolean | undefined; unreached: boolean; canQueue: boolean } {
  const { client } = useApp();
  // Asked again at once when it is back, not after the pause.
  const here = useSourceHere();
  const [together, setTogether] = useState<boolean>();
  const [unreached, setUnreached] = useState(false);
  useEffect(() => {
    if (!ask) return;
    let live = true;
    let later: ReturnType<typeof setTimeout> | undefined;
    const now = async () => {
      const yes = await askServer(client, "questions");
      if (!live) return;
      setUnreached(yes === undefined);
      if (yes === undefined) later = setTimeout(() => void now(), ASK_AGAIN_MS);
      else setTogether(yes);
    };
    void now();
    return () => {
      live = false;
      clearTimeout(later);
    };
  }, [client, ask, here]);
  return { together, unreached, canQueue: together ?? unreached };
}

/** A send that went wrong. */
interface Failed {
  id: string;
  error: unknown;
  /** Where its question stood at the press. */
  at: string;
  /** What its words said when it failed. */
  said: string;
  /** What waited at the press of Send all, and on which version. */
  all?: { postId: string; was: Pressed };
}

/** Nothing was sent, or it may have gone through. */
const unanswered = (f: Failed) => f.error instanceof ApiError && f.error.offline;

/** Runs one send at a time. Each question keeps its own warning until the draft changes or an answer arrives. */
function useOneSend(store: WordsStore, view: ThreadView | undefined, postId: string | undefined) {
  // The ref stops a second tap before the first one shows as busy.
  const under = useRef(false);
  const [busy, setBusy] = useState("");
  const [failures, setFailures] = useState<readonly Failed[]>([]);
  const at = (id: string) =>
    `${view?.questions.find((q) => q.id === id)?.status} ${view?.replies.filter((r) => r.question === id).at(-1)?.id}`;
  const said = (id: string) =>
    [wordsKey.answer(id), wordsKey.again(id)].map((key) => saidIn(store.read(key)) + (store.read(key).queued ?? "")).join();
  useSyncExternalStore(unsent.subscribe, () => failures.map((f) => said(f.id)).join());
  const stands = (f: Failed) =>
    !view ||
    !unanswered(f) ||
    (f.all ? waitsStill({ store, view, postId: f.all.postId }, f.all.was) : f.at === at(f.id) && f.said === said(f.id));
  const failed = failures.filter(stands);
  // Editing back to the original words must not bring an old warning back.
  if (failed.length < failures.length) setFailures(failed);
  const clear = (id: string) => setFailures((all) => all.filter((f) => f.id !== id));
  async function run(id: string, work: () => Promise<unknown>, was?: Pressed): Promise<boolean> {
    if (under.current) return false;
    under.current = true;
    setBusy(id);
    setFailures((all) => all.filter((f) => f.id !== id && unanswered(f)));
    try {
      await work();
      haptics.success();
      return true;
    } catch (error) {
      const all = was && postId ? { postId, was } : undefined;
      setFailures((others) => [...others, { id, error, at: at(id), said: said(id), all }]);
      return false;
    } finally {
      under.current = false;
      setBusy("");
    }
  }
  const errors: Record<string, string> = Object.fromEntries(
    failed
      .filter((f) => !f.all || f.all.postId === postId)
      .map((f) => [f.id, (f.id === ALL && notSentLine(f.error)) || errorText(f.error)]),
  );
  return { busy, errors, run, clear };
}

/** What you had written before you skipped is there again when you answer after all. */
function bringBack(store: WordsStore, id: string): void {
  const left = store.read(wordsKey.answer(id));
  if (!Object.values(left).some(Boolean)) return;
  store.keep(wordsKey.again(id), left);
  store.keep(wordsKey.answer(id), {});
}

interface Answering {
  view?: ThreadView;
  postId?: string;
  agent: string;
  agentOf: (a: Asked) => string;
  goesOf: (a: Asked, again?: boolean) => Goes;
  commentGoes: (c: QueuedComment) => Goes;
  /** Asks again who can edit: after a send that was refused. */
  reload: () => void;
  setSheet: Dispatch<SetStateAction<QuestionSheet | null>>;
}

/** The agent each thing that waits goes to. */
function sessionsFor(asked: readonly Asked[], { goesOf, commentGoes }: Answering) {
  const byId = new Map(asked.map((a) => [a.q.id, a]));
  return {
    answer: (q: Asked["q"]) => goesOf(byId.get(q.id) ?? { q, state: "waiting" }).sessionId,
    comment: (c: QueuedComment) => commentGoes(c).sessionId,
  };
}

/** Takes an answer back, also with the Undo of the line that says it was sent. */
export function useTakeBack(threadId: string) {
  const { client, sync } = useApp();
  const { toast } = useShell();
  const refresh = () => sync.refreshThread(threadId);
  const takeBack = (reply: string) => client.call("reply-take-back", { params: { id: reply } });
  const sent = (text: string, { reply }: ReplyOutput, onUndo: () => void = refresh) => {
    const undo = () => void takeBack(reply).then(onUndo, (e: unknown) => toast(errorText(e)));
    toast(text, undo, undefined, (remove) => {
      const check = () => {
        if (sync.getState().threads[threadId]?.replies.some((r) => r.id === reply && r.delivered)) remove();
      };
      check();
      return sync.subscribe(check);
    });
  };
  return { refresh, takeBack, sent };
}

/** The files attached to answers: which answers still have some going up, and how they are brought up before a send. */
function useAnswerFiles(asked: readonly Asked[], store: WordsStore) {
  const { client, sourceId } = useApp();
  const all = attachingOf(client, sourceId);
  // Also those of an answer whose sheet is closed.
  useWhenBack(all.back);
  const goesUp = (id: string) => all.list(wordsPlace(store, wordsKey.answer(id))).some((f) => f.state === "up");
  useSyncExternalStore(all.subscribe, () =>
    asked
      .filter((a) => goesUp(a.q.id))
      .map((a) => a.q.id)
      .join(),
  );
  return {
    goesUp,
    /** Runs a send once its files are up; the phone needs them no more after it. */
    async with(place: AttachPlace, send: () => Promise<void>) {
      const files = keptFiles(place.read());
      if (files.length) await all.settle(place);
      await send();
      all.sent(place, files);
    },
    /** Brings the files up for an answer that is to wait; fails where the server can't take them that way. */
    async toWait(place: AttachPlace) {
      await all.settle(place);
      await filesMayWait(client, { files: place.read() });
    },
  };
}

type At = Omit<ReturnType<typeof useAsked>, "setCurrent"> & { setCurrent: (id: string) => void };

interface Sending {
  run: ReturnType<typeof useOneSend>["run"];
  attached: ReturnType<typeof useAnswerFiles>;
  taking: ReturnType<typeof useTakeBack>;
}

/** Sending one answer, or a skip. */
function useSendOne({ store, asked }: At, o: Answering, { run, attached, taking: { refresh, sent } }: Sending) {
  const { client } = useApp();
  return async function answer(
    { q, state }: Asked,
    bodyOf: (words: Words) => object,
    key: string,
    done: (open: number) => string,
    withFiles = true,
  ) {
    const send = async () => {
      const words = store.read(key);
      const body = bodyOf(words);
      const post = () => client.call("answer", { params: { id: q.id }, body });
      // What you wrote stays when you skip, for Answer after all.
      const keep = keepWhileSending(
        () => store.read(key),
        (w) => store.keep(key, w),
        words,
      );
      const out = "skip" in body ? await post() : await sendWords(keep, words, post);
      sent(done(asked.filter((a) => a.state === "open").length - (state === "open" ? 1 : 0)), out);
    };
    const ok = await run(q.id, () => (withFiles ? attached.with(wordsPlace(store, key), send) : send()));
    // Refused may mean that agent can't get it any more: the ones that can are offered.
    if (!ok) o.reload();
    // Another sheet you opened meanwhile stays.
    if (ok) o.setSheet((s) => (s?.name === "answer" && s.id === q.id ? null : s));
    // An answer that lost a race shows as what the question is now.
    await refresh().catch(() => undefined);
  };
}

/** Sending what waits, all at once. */
function useSendAll({ store, asked }: At, o: Answering, { run, taking: { refresh } }: Sending) {
  const { client, sourceId } = useApp();
  const { toast } = useShell();

  /** What waits now, for a send that brings its files up first. */
  const pressed = () => (o.view && o.postId ? waitingNow({ store, view: o.view, postId: o.postId }) : undefined);

  /** Sends what waits, or waited at the press, with your decision on the version when there is one. */
  const sendAll = (review?: ReviewDecision, waited?: Pressed): Promise<boolean> => {
    const { view, postId } = o;
    if (!view || !postId) return Promise.resolve(false);
    const was = waited ?? pressed();
    const send = async () => {
      const sessionFor = sessionsFor(asked, o);
      const files = attachingOf(client, sourceId);
      const out = await sendQueue({
        client,
        store,
        view,
        postId,
        refresh,
        sessionFor,
        files,
        pressed: was,
        ...(review ? { review } : {}),
      });
      if (out) toast(sentLine(namesOf(out.to, o.agent), out.open));
      await refresh().catch(() => undefined);
    };
    return run(ALL, send, was).then((ok) => {
      if (!ok) o.reload();
      return ok;
    });
  };
  return { pressed, sendAll };
}

/** What you can do with the questions of a version, and which of it is under way or went wrong. */
export function useAnswering(at: At, o: Answering) {
  const { store, asked } = at;
  const { together, unreached, canQueue } = useTogether(
    at.comments.length > 0 || !!o.view?.questions.some((q) => q.status === "open" || store.read(wordsKey.answer(q.id)).queued),
  );
  const { busy, errors, run, clear } = useOneSend(store, o.view, o.postId);
  const attached = useAnswerFiles(asked, store);
  const taking = useTakeBack(o.view?.thread.id ?? "");
  const { refresh, takeBack } = taking;
  const sending = { run, attached, taking };
  const answer = useSendOne(at, o, sending);

  function act(id: string, what: QuestionAct, choice?: number, again = false): void {
    if (what === "list") return o.setSheet({ name: "list" });
    const a = asked.find((x) => x.q.id === id);
    if (!a) return;
    const { q, reply } = a;
    const key = again ? wordsKey.again(id) : wordsKey.answer(id);
    const words = store.read(key);
    at.setCurrent(id);
    const goes = o.goesOf(a, again);
    const to = goes.sessionId ? { session_id: goes.sessionId } : {};
    const name = goes.other ?? o.agentOf(a);
    const sent = (open: number) => (again ? answerWords.correctionSent(name) : sentLine(name, open));
    if (what === "choose" && choice !== undefined) store.keep(key, choose(q, words, choice));
    else if (what === "to" && choice !== undefined) store.keep(key, { ...words, to: goes.who?.choices[choice]?.session_id });
    else if (what === "files" || what === "picture" || what === "artifact") {
      if (a.state === "open" && busy !== id) o.setSheet({ name: "answer", id, pick: what });
    } else if (what === "write") o.setSheet({ name: "answer", id });
    else if (what === "again") {
      if (reply?.skipped) bringBack(store, id);
      o.setSheet({ name: "answer", id, again: true });
    } else if (what === "send")
      void answer(a, (now) => ({ ...answerBody(q, now), ...artifactsBody(now), ...(again ? { again: true } : {}), ...to }), key, sent);
    else if (what === "skip")
      void answer(
        a,
        () => ({ skip: true, ...to }),
        key,
        () => questionWords.skipped,
        false,
      );
    else if (what === "queue") {
      const wait = () => {
        // What was changed while a file went up counts; without enough left to say it stays in the form.
        const now = store.read(key);
        if (!canSend(q, now)) return;
        queueAnswer(store, q, now);
        o.setSheet(null);
      };
      if (!words.files) return wait();
      void run(id, async () => {
        await attached.toWait(wordsPlace(store, key));
        wait();
      });
    } else if (what === "change") changeWaiting(store, q);
    else if (what === "take-out") takeOut(store, q);
    else if (what === "take-back" && reply) void run(id, () => takeBack(reply.id).then(refresh));
  }

  return { together, unreached, canQueue, busy, errors, clearError: clear, goesUp: attached.goesUp, act, ...useSendAll(at, o, sending) };
}

/** The key of Send all among busy and errors. */
export const ALL = "all";
