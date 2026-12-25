// What a person wrote on an artifact and hasn't sent: which version and question the words belong to, sending them,
// and which of them can't be sent any more. Each app keeps the words its own way.
import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { answerWords } from "./wording.ts";
import { changesText, postParts } from "./spots.ts";

/** The words of one answer or comment, with the state of a send attempt. */
export type Words = Readonly<Partial<Record<"choice" | "note" | "text" | "part" | "sending" | "failed", string | null>>>;

/** Where the words for a question or a version are kept. Ids never repeat, so another question can't show them. */
export const wordsKey = {
  answer: (questionId: string) => questionId,
  changes: (questionId: string) => `${questionId}.changes`,
  /** A correction of an answer the agent has. */
  again: (questionId: string) => `${questionId}.again`,
  comment: (postId: string) => `${postId}.comment`,
};

function written(w: Words): boolean {
  return !!(w.choice || w.note?.trim() || w.text?.trim());
}

/** Sends words. They stay kept until the server has them, and when it refuses. */
export async function sendWords<T>(keep: (words: Words) => void, words: Words, send: () => Promise<T>): Promise<T> {
  keep({ ...words, sending: "1" });
  try {
    const out = await send();
    keep({});
    return out;
  } catch (e) {
    keep(written(words) ? { ...words, failed: "1" } : words);
    throw e;
  }
}

/** Whether two sets of words say the same, however far they got. */
export function sameWords(a: Words, b: Words): boolean {
  const said = ({ choice, note, text, part }: Words) => JSON.stringify([choice, note, text, part].map((v) => v || ""));
  return said(a) === said(b);
}

/**
 * How sendWords keeps the words it sends: once they are on their way, only those are cleared or marked as failed. What
 * was written meanwhile stays, and words forgotten at sign-out don't come back.
 */
export function keepWhileSending(read: () => Words, keep: (words: Words) => void, sent: Words): (words: Words) => void {
  return (words) => {
    if (words.sending || sameWords(read(), sent)) keep(words);
  };
}

/** Whether something is written on this version: a version that arrives now must not take its place on screen. */
export function writingOn(view: ThreadView, postId: string, read: (key: string) => Words): boolean {
  if (written(read(wordsKey.comment(postId)))) return true;
  return view.questions.some(
    (q) => q.post_id === postId && [wordsKey.answer(q.id), wordsKey.changes(q.id), wordsKey.again(q.id)].some((k) => written(read(k))),
  );
}

/** Words that can't be sent any more. */
export interface Unsent {
  key: string;
  question: QuestionView;
  text: string;
  why: string;
}

function textOf(w: Words, post?: PostView): string {
  const part = postParts(post).find((p) => p.key === w.part)?.label;
  const text = [w.choice, w.note?.trim(), w.text?.trim()].filter(Boolean).join("\n");
  return part ? `${part}: ${text}` : text;
}

function storedText(text?: string | null): string {
  // Replies expose the original Markdown; only trim and reconcile platform line endings.
  return (text ?? "").replace(/\r\n?/g, "\n").trim();
}

function matchesAnswer(w: Words, reply: ReplyView, post: PostView | undefined): boolean {
  if (!reply.verdict) return (w.choice ?? "") === (reply.choice ?? "") && storedText(w.note) === storedText(reply.text);
  if (reply.verdict !== "request_changes") return false;
  const text = storedText(w.text);
  if (!w.part) return !reply.spot && text === storedText(reply.text);
  const part = postParts(post).find((p) => p.key === w.part);
  if (!part) return false;
  const spot = reply.spot;
  if (!spot) return storedText(changesText(text, part)) === storedText(reply.text);
  return (
    spot.attachment === part.spot.attachment &&
    spot.block === part.spot.block &&
    Object.keys(spot).every((key) => key === "attachment" || key === "block") &&
    text === storedText(reply.text)
  );
}

/** A kept correction already stored by the server, rather than one still being written. */
export function correctionArrived(words: Words, reply: ReplyView, post?: PostView, editable = reply.delivered): boolean {
  // An editable correction can repeat what the agent already has before Send is pressed.
  return !!reply.correction && (!editable || !!words.failed) && matchesAnswer(words, reply, post);
}

/** Words that can't be sent from this version, and the keys the app can clear because the server has them. */
export function unsentWords(view: ThreadView, read: (key: string) => Words, postId?: string): { unsent: Unsent[]; arrived: string[] } {
  const latest = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const first = new Map<string, ReplyView>();
  const last = new Map<string, ReplyView>();
  // Thread replies are oldest first. A correction never proves that a first answer arrived, or vice versa.
  for (const reply of view.replies) {
    if (reply.kind !== "answer" || !reply.question) continue;
    if (!first.has(reply.question)) first.set(reply.question, reply);
    last.set(reply.question, reply);
  }
  const unsent: Unsent[] = [];
  const arrived: string[] = [];
  for (const q of view.questions) {
    const visible = !postId || (q.post_id || latest) === postId;
    const reply = last.get(q.id);
    if (!visible && !reply) continue;
    const about = reply?.post || q.post_id || latest;
    const old = !!q.review && about !== latest;
    const stored = q.status === "answered" ? reply : undefined;
    const initial = stored && first.get(q.id);
    const again = wordsKey.again(q.id);
    const sendable = !!stored?.delivered && !old;
    // Words the agent already has only stay a draft while a correction can still be written.
    const editable = sendable && !stored?.session_ended;
    const add = (key: string, why: string | undefined, candidate?: ReplyView) => {
      const w = read(key);
      if (w.sending || !written(w)) return;
      const post = view.posts.find((p) => p.id === (candidate?.post || about));
      if (candidate && (key === again ? correctionArrived(w, candidate, post, editable) : matchesAnswer(w, candidate, post)))
        arrived.push(key);
      else if (visible && why) unsent.push({ key, question: q, text: textOf(w, post), why });
    };
    const gone = old
      ? answerWords.unsent.newVersion
      : q.status === "open"
        ? undefined
        : q.status === "answered"
          ? answerWords.unsent.answered
          : answerWords.unsent.closed;
    add(wordsKey.answer(q.id), gone, initial);
    add(wordsKey.changes(q.id), gone, initial);
    // A correction can go once the agent has the answer before it, while its session is there.
    // An older matching correction doesn't prove a new attempt to restore those words arrived.
    const late = stored?.session_ended ? answerWords.unsent.ended : undefined;
    add(again, sendable ? late : (gone ?? answerWords.unsent.answered), stored);
  }
  // Only after a failed send: the same comment can be meant twice.
  for (const { id } of view.posts) {
    const w = read(wordsKey.comment(id));
    const isThis = (r: ReplyView) => r.kind === "note" && r.post === id && storedText(r.text) === storedText(w.text);
    if (w.failed && !w.sending && written(w) && view.replies.some(isThis)) arrived.push(wordsKey.comment(id));
  }
  return { unsent, arrived };
}
