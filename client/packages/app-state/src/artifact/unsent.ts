// What a person wrote on an artifact and hasn't sent: which version and question the words belong to, sending them,
// and which of them can't be sent any more. Each app keeps the words its own way.
import type { PostView, QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { answerWords } from "./wording.ts";
import { postParts } from "./spots.ts";

/** The words of one answer or comment. Only the fields someone filled in; sending is set while they are on their way. */
export type Words = Readonly<Partial<Record<"choice" | "note" | "text" | "part" | "sending", string | null>>>;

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
    keep(words);
    throw e;
  }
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

/** What you wrote for the questions of one version (all versions without one) and can't send, and why. */
export function unsentWords(view: ThreadView, read: (key: string) => Words, postId?: string): Unsent[] {
  const latest = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const last = new Map(view.replies.flatMap((r) => (r.question ? [[r.question, r] as const] : [])));
  const out: Unsent[] = [];
  for (const q of view.questions) {
    if (postId && (q.post_id || latest) !== postId) continue;
    const reply = last.get(q.id);
    const about = reply?.post || q.post_id || latest;
    const old = !!q.review && about !== latest;
    const add = (key: string, why: string | undefined) => {
      const w = read(key);
      if (!why || w.sending || !written(w)) return;
      out.push({
        key,
        question: q,
        text: textOf(
          w,
          view.posts.find((p) => p.id === about),
        ),
        why,
      });
    };
    const gone = old
      ? answerWords.unsent.newVersion
      : q.status === "open"
        ? undefined
        : q.status === "answered"
          ? answerWords.unsent.answered
          : answerWords.unsent.closed;
    add(wordsKey.answer(q.id), gone);
    add(wordsKey.changes(q.id), gone);
    // A correction can go once the agent has the answer before it, while its session is there.
    const late = reply?.session_ended ? answerWords.unsent.ended : undefined;
    add(wordsKey.again(q.id), q.status === "answered" && reply?.delivered && !old ? late : (gone ?? answerWords.unsent.answered));
  }
  return out;
}
