// Sends the queue in one call, all of it or none. The connection can drop after the server stored it: the id of the
// send is kept until its outcome is known, so pressing Send all again never sends anything twice.
import type { Client } from "@cadenza/app-transport";
import type { AgentRef, PostView, QuestionView, SendAnswersInput, SendAnswersOutput, ThreadView } from "@cadenza/app-transport/api";
import { postParts, type PostPart } from "../artifact/spots.ts";
import { newId } from "../artifact/newId.ts";
import { wordsKey, type Words } from "../artifact/unsent.ts";
import { askedOn } from "./order.ts";
import { answerBody, bodyOf, commentsOf, keepComments, parseComments, type QueuedComment, type WordsStore } from "./queue.ts";
import { MAX_ANSWERS, MAX_COMMENTS, questionWords, tooMuchLine } from "./wording.ts";

/** Your decision on the version, sent with everything that waits. */
export interface ReviewDecision {
  questionId: string;
  verdict: "approve" | "request_changes";
  text?: string;
  part?: PostPart;
  /** The session that gets it. */
  session_id?: string;
}

export interface SendQueue {
  client: Pick<Client, "call">;
  store: WordsStore;
  view: ThreadView;
  /** The version whose answers and comments go. */
  postId: string;
  review?: ReviewDecision;
  /** The session each answer and comment goes to; without it the server gives them to the agent that asked or wrote. */
  sessionFor?: { answer: (q: QuestionView) => string | undefined; comment: (c: QueuedComment) => string | undefined };
  /** Reads the artifact from the server again. */
  refresh: () => Promise<ThreadView>;
  /** Runs one at a time what has the same name, also in the other tabs of a browser. */
  alone?: <T>(name: string, run: () => Promise<T>) => Promise<T>;
}

interface Sent {
  sent: number;
  open: number;
  /** Who got them, each once. Empty on a server that doesn't say. */
  to: AgentRef[];
}

type Batch = Omit<SendAnswersInput, "send_id">;

const goes = (session_id: string | undefined) => (session_id ? { session_id } : {});

function commentBody(c: QueuedComment, post: PostView, session?: string): NonNullable<Batch["comments"]>[number] {
  const spot = c.spot ?? postParts(post).find((p) => p.key === c.part)?.spot;
  // Its id goes along: another tab may send the same comment, and the server stores it once.
  return { post_id: post.id, kind: spot ? "comment" : "note", text: c.text, ...(spot ? { spot } : {}), ...goes(session), send_id: c.id };
}

/** What waited when you pressed Send: each answer by its question, and the comments, with what they said. */
interface Pressed {
  answers: Map<string, string>;
  comments: Set<string>;
}

const said = (w: Words) => JSON.stringify([w.choice, w.decision, w.note, w.why, w.to].map((v) => v ?? ""));

function waitingNow({ store, view, postId }: SendQueue): Pressed {
  const read = (key: string) => store.read(key);
  const waiting = askedOn(view, postId, read).filter((a) => a.state === "waiting");
  return {
    answers: new Map(waiting.map(({ q }) => [q.id, said(read(wordsKey.answer(q.id)))])),
    comments: new Set(commentsOf(read, postId).map((c) => JSON.stringify(c))),
  };
}

/** What goes: what waited at the press and still says the same. What was queued or changed since waits for the next press. */
function collect(o: SendQueue, view: ThreadView, pressed: Pressed): { batch: Batch; comments: QueuedComment[] } {
  const read = (key: string) => o.store.read(key);
  const waiting = askedOn(view, o.postId, read).filter(
    ({ q, state }) => state === "waiting" && pressed.answers.get(q.id) === said(read(wordsKey.answer(q.id))),
  );
  const post = view.posts.find((p) => p.id === o.postId);
  const written = post ? commentsOf(read, o.postId).filter((c) => pressed.comments.has(JSON.stringify(c))) : [];
  const tooMuch = o.review && tooMuchLine(waiting.length, written.length);
  if (tooMuch) throw new Error(tooMuch);
  // Without a decision the first ones go, and the rest keeps waiting.
  const comments = written.slice(0, MAX_COMMENTS);
  const answers = waiting.slice(0, MAX_ANSWERS).map(({ q }) => ({
    question_id: q.id,
    ...answerBody(q, read(wordsKey.answer(q.id))),
    ...goes(o.sessionFor?.answer(q)),
  }));
  const r = o.review;
  const batch: Batch = {
    ...(answers.length ? { answers } : {}),
    ...(post && comments.length ? { comments: comments.map((c) => commentBody(c, post, o.sessionFor?.comment(c))) } : {}),
    ...(r
      ? {
          review: {
            question_id: r.questionId,
            verdict: r.verdict,
            ...(r.text ? { text: r.text } : {}),
            ...(r.part ? { spot: r.part.spot } : {}),
            post_id: o.postId,
            ...goes(r.session_id),
          },
        }
      : {}),
  };
  return { batch, comments };
}

const isEmpty = (b: Batch) => !b.answers && !b.comments && !b.review;

/** The words of a request for changes, to tell later whether they were edited after a send. */
function changesWords(store: WordsStore, review: Batch["review"]): string | undefined {
  if (!review) return undefined;
  const { text, part } = store.read(wordsKey.changes(review.question_id));
  return JSON.stringify([text ?? "", part ?? ""]);
}

/** Whether the words kept for an answer are still the ones in a send. */
function saysTheSame(store: WordsStore, { question_id, session_id: _, ...body }: NonNullable<Batch["answers"]>[number]): boolean {
  return JSON.stringify(bodyOf(store.read(wordsKey.answer(question_id)), !!body.decision)) === JSON.stringify(body);
}

/** Takes what was sent off the device. What you changed since stays: it has not been said. */
function clearSent(store: WordsStore, postId: string, batch: Batch, comments: readonly QueuedComment[], changes?: string | null): void {
  for (const a of batch.answers ?? []) {
    const key = wordsKey.answer(a.question_id);
    store.keep(key, saysTheSame(store, a) ? {} : { ...store.read(key), queued: undefined, sending: undefined });
  }
  const sent = new Map(comments.map((c) => [c.id, c]));
  const left = commentsOf((key) => store.read(key), postId).filter((c) => {
    const was = sent.get(c.id);
    return !was || JSON.stringify(was) !== JSON.stringify(c);
  });
  keepComments(store, postId, left);
  // The words of a request for changes went with it, or an approval made them pointless.
  if (batch.review && changesWords(store, batch.review) === changes) store.keep(wordsKey.changes(batch.review.question_id), {});
}

function parseBatch(text: string | null | undefined): Batch | undefined {
  try {
    const b: unknown = JSON.parse(text || "null");
    return b && typeof b === "object" ? (b as Batch) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * Finds out from the artifact whether a send whose answer got lost arrived after all, and if so clears the queue of
 * it. Call it whenever the artifact is read again. Returns whether it had arrived.
 */
export function settleSend(view: ThreadView, store: WordsStore): boolean {
  const last = unsettled(store, view.thread.id);
  if (!last || !view.replies.some((r) => r.send_id === last.send_id)) return false;
  clearSent(store, last.postId, last.batch, last.comments, last.changes);
  forgetSend(store, wordsKey.send(view.thread.id), last.send_id);
  return true;
}

/** The server said no, as opposed to not answering or failing half way: nothing was stored. */
function refused(e: unknown): boolean {
  const status = (e as { status?: unknown } | null)?.status;
  return typeof status === "number" && status >= 400 && status < 500;
}

/** While the answers are on their way they are marked, so an update that shows them answered doesn't call them unsent. */
function mark(store: WordsStore, batch: Batch, sending: string | undefined): void {
  for (const a of batch.answers ?? []) {
    const key = wordsKey.answer(a.question_id);
    const w: Words = store.read(key);
    if (w.queued) store.keep(key, { ...w, sending });
  }
}

/** One call of send-answers: what goes, and what it was made from. */
interface Delivery {
  send_id: string;
  postId: string;
  batch: Batch;
  comments: readonly QueuedComment[];
  changes?: string | null;
}

/** Forgets this send, and not one another tab began since. */
function forgetSend(store: WordsStore, key: string, sendId: string): void {
  if (store.read(key).send_id === sendId) store.keep(key, {});
}

/**
 * Resolves once what is kept is on the device. Without its id there, a send whose answer gets lost could go twice, so
 * nothing may leave when this fails.
 */
export async function onDevice(store: WordsStore): Promise<void> {
  await store.saved?.().catch(() => {
    throw new Error(questionWords.noRoom);
  });
}

async function deliver({ client, store, view, refresh }: SendQueue, d: Delivery): Promise<SendAnswersOutput> {
  const { send_id, batch, comments } = d;
  const thread = view.thread.id;
  const key = wordsKey.send(thread);
  store.keep(key, { send_id, body: JSON.stringify(batch), list: JSON.stringify(comments), post: d.postId, text: d.changes });
  // Without its id on the device, a send whose answer gets lost could go twice.
  const kept = async () => {
    await store.saved?.();
    return store.read(key).send_id === send_id;
  };
  if (!(await kept().catch(() => false))) {
    forgetSend(store, key, send_id);
    throw new Error(questionWords.noRoom);
  }
  mark(store, batch, "1");
  try {
    const out = await client.call("send-answers", { params: { id: thread }, body: { send_id, ...batch } });
    clearSent(store, d.postId, batch, comments, d.changes);
    forgetSend(store, key, send_id);
    return out;
  } catch (e) {
    mark(store, batch, undefined);
    if (refused(e)) {
      forgetSend(store, key, send_id);
      // Shows which questions were closed meanwhile; the reason shown stays the server's.
      await refresh().catch(() => undefined);
    }
    throw e;
  }
}

/**
 * Whether all of an earlier send still waits as it was, so that sending it again says nothing you took back. With a
 * question the agent took back it can't: the server refuses the whole send, now and if it is still on its way.
 */
function stillWaits(store: WordsStore, d: Delivery, now: ThreadView, review: Batch["review"]): boolean {
  const gone = new Set(now.questions.filter((q) => q.status === "withdrawn").map((q) => q.id));
  const waiting = commentsOf((key) => store.read(key), d.postId).map((c) => JSON.stringify(c));
  return (
    (d.batch.answers ?? []).every(
      (a) => !gone.has(a.question_id) && !!store.read(wordsKey.answer(a.question_id)).queued && saysTheSame(store, a),
    ) &&
    d.comments.every((c) => waiting.includes(JSON.stringify(c))) &&
    (!d.batch.review || JSON.stringify(d.batch.review) === JSON.stringify(review))
  );
}

/** The last send, while its outcome isn't known. */
function unsettled(store: WordsStore, threadId: string): Delivery | undefined {
  const { send_id, body, list, post, text } = store.read(wordsKey.send(threadId));
  const batch = parseBatch(body);
  return send_id && batch && post ? { send_id, batch, postId: post, comments: parseComments(list), changes: text } : undefined;
}

function whoGot(replies: SendAnswersOutput["replies"]): AgentRef[] {
  return [...new Map(replies.flatMap((r) => (r.to ? [[r.to.session_id, r.to] as const] : []))).values()];
}

async function sendNow(o: SendQueue, pressed: Pressed): Promise<Sent | undefined> {
  const { store } = o;
  const thread = o.view.thread.id;
  let next = collect(o, o.view, pressed);
  let before = unsettled(store, thread);
  let earlier: SendAnswersOutput | undefined;
  if (before && JSON.stringify(before.batch) !== JSON.stringify(next.batch)) {
    // It may have arrived, and the queue changed since. If it isn't there yet it may still be on its way: with its own
    // id it can go again without being stored twice. What is new goes after it.
    const now = await o.refresh();
    if (!settleSend(now, store)) {
      if (stillWaits(store, before, now, next.batch.review)) earlier = await deliver(o, before);
      else forgetSend(store, wordsKey.send(thread), before.send_id);
    }
    before = undefined;
    next = collect(o, now, pressed);
    if (earlier?.replies.some((r) => r.question_id === next.batch.review?.question_id)) delete next.batch.review;
  }
  const { batch, comments } = next;
  if (isEmpty(batch)) return earlier && { sent: earlier.replies.length, open: earlier.open, to: whoGot(earlier.replies) };
  const send_id = before?.send_id ?? `s_${newId()}`;
  const out = await deliver(o, { send_id, postId: o.postId, batch, comments, changes: changesWords(store, batch.review) });
  const replies = [...(earlier?.replies ?? []), ...out.replies];
  return { sent: replies.length, open: out.open, to: whoGot(replies) };
}

/** The last send of each artifact: the next one waits for it, or both would take the same comments along. */
const running = new Map<string, Promise<unknown>>();

/**
 * Sends every answer and comment that waits on a version, with your decision on it when there is one. Returns how many
 * replies were stored and how many questions are still open; undefined when it turns out nothing was left to send.
 * One send of an artifact runs at a time.
 */
export function sendQueue(o: SendQueue): Promise<Sent | undefined> {
  const id = o.view.thread.id;
  // Taken now: this send may wait for another one, also in another tab, and you may go on answering meanwhile.
  const pressed = waitingNow(o);
  const send = () => sendNow(o, pressed);
  const alone = () => (o.alone ? o.alone(`cadenza.send.${id}`, send) : send());
  const mine = (running.get(id) ?? Promise.resolve()).then(alone, alone);
  const done = () => void (running.get(id) === mine && running.delete(id));
  running.set(id, mine);
  mine.then(done, done);
  return mine;
}
