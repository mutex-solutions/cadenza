// The answers and comments that wait until you press Send all. They are the words an app keeps for a question anyway,
// marked as queued, so they live, survive and go exactly like a half-written answer.
import type { PostView, QuestionView, Spot } from "@cadenza/app-transport/api";
import { describeSpot, postParts } from "../artifact/spots.ts";
import { wordsKey, written, type Words } from "../artifact/unsent.ts";
import { decisionNames } from "../artifact/wording.ts";
import type { Asked } from "./order.ts";

/** Where an app keeps words on the device. */
export interface WordsStore {
  read(key: string): Words;
  /** Words without anything in them go. */
  keep(key: string, words: Words): void;
  /** Resolves once what was kept is on the device, and fails when it isn't. For a store that writes behind. */
  saved?(): Promise<void>;
}

/** What you say to a proposal. "change" needs the new wording. */
export type ProposalDecision = "approve" | "change" | "reject";

export interface AnswerBody {
  choice?: string;
  /** For a change: the new wording. */
  text?: string;
  /** What you say with a decision on a proposal. */
  note?: string;
  decision?: ProposalDecision;
}

function decisionOf(w: Words): ProposalDecision | undefined {
  return w.decision === "approve" || w.decision === "change" || w.decision === "reject" ? w.decision : undefined;
}

/** What is sent for these words; only a proposal takes a decision. */
export function bodyOf(words: Words, proposal: boolean): AnswerBody {
  const said = words.note?.trim();
  const decision = proposal ? decisionOf(words) : undefined;
  const text = decision && decision !== "change" ? undefined : said;
  const note = decision === "change" ? words.why?.trim() : decision && said;
  return {
    ...(words.choice ? { choice: words.choice } : {}),
    ...(decision ? { decision } : {}),
    ...(text ? { text } : {}),
    ...(note ? { note } : {}),
  };
}

/** What is sent for an answer written like this. */
export function answerBody(q: QuestionView, words: Words): AnswerBody {
  return bodyOf(words, !!q.proposal_html);
}

/** Whether there is enough to send. A proposal needs a decision, and a change its new wording. */
export function canSend(q: QuestionView, words: Words): boolean {
  const { choice, text, decision } = answerBody(q, words);
  if (q.proposal_html) return !!decision && (decision !== "change" || !!text);
  return !!choice || !!text;
}

/** Puts an answer in the queue. */
export function queueAnswer(store: WordsStore, q: QuestionView, words: Words): void {
  store.keep(wordsKey.answer(q.id), {
    choice: words.choice,
    note: words.note,
    why: words.why,
    decision: words.decision,
    to: words.to,
    queued: "1",
  });
}

/** Takes an answer out of the queue to change it: its words are in the form again. */
export function changeWaiting(store: WordsStore, q: QuestionView): void {
  store.keep(wordsKey.answer(q.id), { ...store.read(wordsKey.answer(q.id)), queued: undefined });
}

/** Takes an answer out of the queue. What you picked goes; words you typed stay in the form. */
export function takeOut(store: WordsStore, q: QuestionView): void {
  const { note, why } = store.read(wordsKey.answer(q.id));
  store.keep(wordsKey.answer(q.id), { note, why });
}

/** An answer that waits, in one line: "Fixed · “until Monday”". */
export function waitingAnswer(q: QuestionView, words: Words): string {
  const { choice, decision, text, note } = answerBody(q, words);
  return [choice, decision && decisionNames[decision], text && `“${text}”`, note && `“${note}”`].filter(Boolean).join(" · ");
}

/** The questions "Use recommended for the rest" answers. Never a proposal, and never one you wrote something for. */
export function recommendedRest(asked: readonly Asked[], read: (key: string) => Words): Asked[] {
  return asked.filter(({ q, state }) => {
    if (state !== "open" || q.proposal_html || !q.recommend || !q.choices?.includes(q.recommend)) return false;
    const w = read(wordsKey.answer(q.id));
    return !w.choice && !w.note?.trim();
  });
}

/** Puts the recommended answer in the queue for every question you haven't answered. Returns how many. */
export function queueRecommended(store: WordsStore, asked: readonly Asked[]): number {
  const rest = recommendedRest(asked, (key) => store.read(key));
  for (const { q } of rest) queueAnswer(store, q, { choice: q.recommend });
  return rest.length;
}

/** A comment you collected on a version, to go with your decision. */
export interface QueuedComment {
  id: string;
  text: string;
  /** The part it is about (PostPart.key); none for the whole version. */
  part?: string;
  /** The exact spot, e.g. a line or a point on a picture. It says more than part. */
  spot?: Spot;
  /** The session picked for it, when the agent that made the version can't get it. */
  to?: string;
}

function isComment(v: unknown): v is QueuedComment {
  const c = v as Partial<QueuedComment> | null;
  return (
    typeof c?.id === "string" &&
    typeof c.text === "string" &&
    (c.part === undefined || typeof c.part === "string") &&
    (c.to === undefined || typeof c.to === "string") &&
    (c.spot === undefined || typeof c.spot?.attachment === "number")
  );
}

/** Reads a list of comments kept as text; empty when there is none. */
export function parseComments(text: string | null | undefined): QueuedComment[] {
  try {
    const list: unknown = JSON.parse(text || "[]");
    return Array.isArray(list) ? list.filter(isComment) : [];
  } catch {
    return [];
  }
}

export function commentsOf(read: (key: string) => Words, postId: string | undefined): QueuedComment[] {
  return postId ? parseComments(read(wordsKey.comments(postId)).list) : [];
}

/** Keeps the comments that wait. One that is gone takes its half changed words along: nothing shows them any more. */
export function keepComments(store: WordsStore, postId: string, comments: readonly QueuedComment[]): void {
  const left = new Set(comments.map((c) => c.id));
  for (const { id } of commentsOf((key) => store.read(key), postId))
    if (!left.has(id) && written(store.read(wordsKey.edit(id)))) store.keep(wordsKey.edit(id), {});
  store.keep(wordsKey.comments(postId), { list: comments.length ? JSON.stringify(comments) : undefined });
}

/** Adds a comment to the ones that wait, or changes the one with this id. */
export function keepComment(store: WordsStore, postId: string, comment: Omit<QueuedComment, "id"> & { id?: string }): void {
  const list = commentsOf((key) => store.read(key), postId);
  const id = comment.id ?? newId();
  const next = {
    id,
    text: comment.text.trim(),
    ...(comment.part ? { part: comment.part } : {}),
    ...(comment.spot ? { spot: comment.spot } : {}),
    ...(comment.to ? { to: comment.to } : {}),
  };
  const known = list.some((c) => c.id === id);
  keepComments(store, postId, known ? list.map((c) => (c.id === id ? next : c)) : [...list, next]);
}

export function dropComment(store: WordsStore, postId: string, id: string): void {
  keepComments(
    store,
    postId,
    commentsOf((key) => store.read(key), postId).filter((c) => c.id !== id),
  );
}

const partOf = (spot: Spot) => `${spot.attachment}:${spot.block ?? ""}`;

/** The words begun for a comment on this part of a version. */
export function spotDraft(read: (key: string) => Words, postId: string, spot: Spot): string {
  return parseComments(read(wordsKey.spots(postId)).list).find((c) => c.id === partOf(spot))?.text ?? "";
}

/** Keeps the words begun for a comment on a part, until it is sent or collected. Without words it goes. */
export function keepSpotDraft(store: WordsStore, postId: string, spot: Spot, text: string): void {
  const key = wordsKey.spots(postId);
  const others = parseComments(store.read(key).list).filter((c) => c.id !== partOf(spot));
  const list = text.trim() ? [...others, { id: partOf(spot), text }] : others;
  store.keep(key, { list: list.length ? JSON.stringify(list) : undefined });
}

/** Where a comment points, in the words the version uses for it. */
export function commentPart(comment: QueuedComment, post: PostView | undefined): string | undefined {
  if (comment.spot) return describeSpot(comment.spot, post);
  return postParts(post).find((p) => p.key === comment.part)?.label;
}

export function newId(): string {
  return [...globalThis.crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
}
