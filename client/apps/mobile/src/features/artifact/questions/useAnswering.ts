import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import {
  answerBody,
  answerWords,
  askServer,
  changeWaiting,
  keepWhileSending,
  questionWords,
  queueAnswer,
  sendQueue,
  sendWords,
  namesOf,
  notSentLine,
  sentLine,
  takeOut,
  wordsKey,
  type Asked,
  type Goes,
  type QueuedComment,
  type ReviewDecision,
  type WordsStore,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ReplyOutput, ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../../app/shell";
import { errorText, useApp, useSync } from "../../../context";
import type { QuestionAct } from "../../../lib/hostQuestions";
import { choose } from "../../../lib/questionCard";
import { haptics } from "../../../native/haptics";
import type { useAsked } from "./useAsked";

/** What is open over the artifact: the list of questions, or the sheet to write one answer in. */
export type QuestionSheet = { name: "list" } | { name: "answer"; id: string; again?: boolean };

const ASK_AGAIN_MS = 5000;

/**
 * Whether the server takes a queue of answers and skips (together); undefined until it has said so, and it is asked again
 * while it can't be reached. canQueue: answers can be collected here, also while the server can't be reached.
 */
function useTogether(ask: boolean): { together: boolean | undefined; unreached: boolean; canQueue: boolean } {
  const { client } = useApp();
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
  }, [client, ask]);
  return { together, unreached, canQueue: together ?? unreached };
}

/** Runs one send at a time: which one is under way, and what went wrong with the last. */
function useOneSend() {
  // The ref stops a second tap before the first one shows as busy.
  const under = useRef(false);
  const [busy, setBusy] = useState("");
  const [failed, setFailed] = useState<{ id: string; error: unknown }>();
  const { connection } = useSync();
  useEffect(() => {
    // "Can't reach the server" is over once it answers again.
    if (connection === "live" || connection === "polling")
      setFailed((f) => (f?.error instanceof ApiError && f.error.offline ? undefined : f));
  }, [connection]);
  async function run(id: string, work: () => Promise<unknown>): Promise<boolean> {
    if (under.current) return false;
    under.current = true;
    setBusy(id);
    setFailed(undefined);
    try {
      await work();
      haptics.success();
      return true;
    } catch (error) {
      setFailed({ id, error });
      return false;
    } finally {
      under.current = false;
      setBusy("");
    }
  }
  const errors: Record<string, string> = failed
    ? { [failed.id]: (failed.id === ALL && notSentLine(failed.error)) || errorText(failed.error) }
    : {};
  return { busy, errors, run };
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
function useTakeBack(threadId: string) {
  const { client, sync } = useApp();
  const { toast } = useShell();
  const refresh = () => sync.refreshThread(threadId);
  const takeBack = (reply: string) => client.call("reply-take-back", { params: { id: reply } });
  const undo = (out: ReplyOutput) => () => void takeBack(out.reply).then(refresh, (e: unknown) => toast(errorText(e)));
  return { refresh, takeBack, undo };
}

/** What you can do with the questions of a version, and which of it is under way or went wrong. */
export function useAnswering(at: Omit<ReturnType<typeof useAsked>, "setCurrent"> & { setCurrent: (id: string) => void }, o: Answering) {
  const { client } = useApp();
  const { toast } = useShell();
  const { store, asked } = at;
  const { together, unreached, canQueue } = useTogether(
    at.comments.length > 0 || !!o.view?.questions.some((q) => q.status === "open" || store.read(wordsKey.answer(q.id)).queued),
  );
  const { busy, errors, run } = useOneSend();
  const { refresh, takeBack, undo } = useTakeBack(o.view?.thread.id ?? "");

  async function answer({ q, state }: Asked, body: object, key: string, done: (open: number) => string) {
    const ok = await run(q.id, async () => {
      const post = () => client.call("answer", { params: { id: q.id }, body });
      // What you wrote stays when you skip, for Answer after all.
      const words = store.read(key);
      const keep = keepWhileSending(
        () => store.read(key),
        (w) => store.keep(key, w),
        words,
      );
      const out = "skip" in body ? await post() : await sendWords(keep, words, post);
      toast(done(asked.filter((a) => a.state === "open").length - (state === "open" ? 1 : 0)), undo(out));
    });
    // Refused may mean that agent can't get it any more: the ones that can are offered.
    if (!ok) o.reload();
    // Another sheet you opened meanwhile stays.
    if (ok) o.setSheet((s) => (s?.name === "answer" && s.id === q.id ? null : s));
    // An answer that lost a race shows as what the question is now.
    await refresh().catch(() => undefined);
  }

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
    else if (what === "write") o.setSheet({ name: "answer", id });
    else if (what === "again") {
      if (reply?.skipped) bringBack(store, id);
      o.setSheet({ name: "answer", id, again: true });
    } else if (what === "send") void answer(a, { ...answerBody(q, words), ...(again ? { again: true } : {}), ...to }, key, sent);
    else if (what === "skip") void answer(a, { skip: true, ...to }, key, () => questionWords.skipped);
    else if (what === "queue") {
      queueAnswer(store, q, words);
      o.setSheet(null);
    } else if (what === "change") changeWaiting(store, q);
    else if (what === "take-out") takeOut(store, q);
    else if (what === "take-back" && reply) void run(id, () => takeBack(reply.id).then(refresh));
  }

  /** Sends what waits, with your decision on the version when there is one. */
  const sendAll = (review?: ReviewDecision): Promise<boolean> => {
    const { view, postId } = o;
    if (!view || !postId) return Promise.resolve(false);
    return run(ALL, async () => {
      const sessionFor = sessionsFor(asked, o);
      const out = await sendQueue({ client, store, view, postId, refresh, sessionFor, ...(review ? { review } : {}) });
      if (out) toast(sentLine(namesOf(out.to, o.agent), out.open));
      await refresh().catch(() => undefined);
    }).then((ok) => {
      if (!ok) o.reload();
      return ok;
    });
  };

  return { together, unreached, canQueue, busy, errors, act, sendAll };
}

/** The key of Send all among busy and errors. */
export const ALL = "all";
