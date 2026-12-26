// The questions of one version in the order you read them, which one a place shows, and what the bar on top says.
import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import type { Words } from "../artifact/unsent.ts";
import { commentsWait, wordsKey } from "../artifact/unsent.ts";

/** The part of a version a question comes after: a block of an attachment, or the whole attachment. */
export interface Place {
  attachment: number;
  block?: string;
}

/** One question as you see it. waiting: your answer is in the queue and hasn't been sent. */
export interface Asked {
  q: QuestionView;
  /** Missing: it belongs to the whole version and shows at the top. */
  at?: Place;
  /** Your latest answer to it. */
  reply?: ReplyView;
  state: "open" | "waiting" | "answered" | "skipped" | "withdrawn";
}

/** The questions that show in one place. */
export interface AskedSpot {
  key: string;
  at?: Place;
  items: Asked[];
}

const TOP = "top";

function placeKey(at: Place | undefined): string {
  return at ? `${at.attachment}:${at.block ?? ""}` : TOP;
}

/** The last part of a page: a question about the whole page comes after it. */
function lastPart(data: unknown, page: string): string | undefined {
  const pages = (data as { pages?: unknown } | null | undefined)?.pages;
  if (!Array.isArray(pages)) return undefined;
  const parts = (pages as { id?: string; slots?: unknown }[]).find((p) => p?.id === page)?.slots;
  const last: unknown = Array.isArray(parts) ? parts.at(-1) : undefined;
  return typeof last === "string" ? last : undefined;
}

/** Where a question belongs in this version; undefined for the whole version, and for a page that isn't there. */
function placeOf(q: QuestionView, post: PostView | undefined): Place | undefined {
  if (!q.at) return undefined;
  const { attachment, page, block } = q.at;
  if (block || !page) return { attachment, ...(block ? { block } : {}) };
  const last = lastPart(post?.attachments?.find((a) => a.index === attachment)?.data, page);
  return last ? { attachment, block: last } : undefined;
}

function slotNames(data: unknown): string[] {
  const slots = (data as { slots?: unknown } | null | undefined)?.slots;
  return Array.isArray(slots) ? (slots as { name?: string }[]).map((s) => s?.name ?? "") : [];
}

/** Every place of a version, from top to bottom: after each block, then after its attachment. */
function placesOf(post: PostView | undefined): string[] {
  return (post?.attachments ?? []).flatMap((a) => [
    ...slotNames(a.data).map((block) => placeKey({ attachment: a.index, block })),
    placeKey({ attachment: a.index }),
  ]);
}

function stateOf(q: QuestionView, reply: ReplyView | undefined, read: (key: string) => Words): Asked["state"] | undefined {
  if (q.status === "open") return read(wordsKey.answer(q.id)).queued ? "waiting" : "open";
  if (q.status === "answered") return reply?.skipped ? "skipped" : "answered";
  return q.status === "withdrawn" ? "withdrawn" : undefined;
}

/** Among the questions of the top or one part: as the agent numbered them, then the ones asked alone, blocked on first. */
function inOrder(a: QuestionView, b: QuestionView): number {
  return (
    (a.n ?? Infinity) - (b.n ?? Infinity) ||
    Number(b.waiting) - Number(a.waiting) ||
    a.created_at - b.created_at ||
    a.id.localeCompare(b.id)
  );
}

/**
 * The questions of a version (the latest without one) from top to bottom. A review isn't one of them: it has its own
 * card. drawn says whether a part is really on screen; a question whose part isn't there goes to the top.
 */
export function askedOn(
  view: ThreadView,
  postId: string | undefined,
  read: (key: string) => Words,
  drawn: (at: Place) => boolean = () => true,
): Asked[] {
  const latest = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const shown = postId ?? latest;
  const post = view.posts.find((p) => p.id === shown);
  const places = placesOf(post);
  const replies = new Map(view.replies.flatMap((r) => (r.question ? [[r.question, r] as const] : [])));
  const rank = (at: Place | undefined) => (at ? places.indexOf(placeKey(at)) : -1);
  return view.questions
    .filter((q) => !q.review && (q.post_id || latest) === shown)
    .sort(inOrder)
    .flatMap((q): Asked[] => {
      const reply = replies.get(q.id);
      const state = stateOf(q, reply, read);
      if (!state) return [];
      const at = placeOf(q, post);
      const here = at && places.includes(placeKey(at)) && drawn(at) ? at : undefined;
      return [{ q, state, ...(here ? { at: here } : {}), ...(reply ? { reply } : {}) }];
    })
    .sort((a, b) => rank(a.at) - rank(b.at));
}

/** The places that have questions, each with its own, from top to bottom. */
export function spotsOf(asked: readonly Asked[]): AskedSpot[] {
  const spots = new Map<string, AskedSpot>();
  for (const a of asked) {
    const key = placeKey(a.at);
    const spot = spots.get(key);
    if (spot) spot.items.push(a);
    else spots.set(key, { key, items: [a], ...(a.at ? { at: a.at } : {}) });
  }
  return [...spots.values()];
}

/** The one question a place shows: the one you are at, else the first still open, else one that waits to be sent. */
export function shownIn(items: readonly Asked[], current: string | undefined): Asked | undefined {
  const by = (state: Asked["state"]) => items.find((a) => a.state === state);
  return items.find((a) => a.q.id === current) ?? by("open") ?? by("waiting");
}

/** The next (or previous) question still to answer, going round at the end. */
export function stepOpen(asked: readonly Asked[], current: string | undefined, dir: 1 | -1): string | undefined {
  const n = asked.length;
  const at = asked.findIndex((a) => a.q.id === current);
  const from = at < 0 && dir < 0 ? n : at;
  for (let i = 1; i <= n; i++) {
    const a = asked[(((from + dir * i) % n) + n) % n];
    if (a?.state === "open") return a.q.id;
  }
  return undefined;
}

/** What the bar on top says. */
export interface AskedBar {
  /** Not for a single question at the top, and not once nothing is left. One taken back counts: you may be at it. */
  show: boolean;
  /** With the count, the arrows and the list. Without, only the queue: a single question at the top needs no way to it. */
  steps: boolean;
  /** "3 of 16": the question you are at. Empty when you are at none. */
  position: string;
  /** "13 left", "All answered", or "No questions left" when the agent took them all back. Empty while only the queue is left. */
  left: string;
  /** How many still have no answer, not even one that waits. */
  open: number;
  /** Answers and comments that wait to be sent. */
  waiting: number;
}

export function barOf(asked: readonly Asked[], current: string | undefined, comments = 0): AskedBar {
  const counted = asked.filter((a) => a.state !== "withdrawn");
  const open = counted.filter((a) => a.state === "open").length;
  const waiting = counted.filter((a) => a.state === "waiting").length + comments;
  const at = counted.findIndex((a) => a.q.id === current);
  const steps = asked.length > 1 || !!asked[0]?.at;
  return {
    show: waiting > 0 || (open > 0 && steps),
    steps,
    position: at < 0 ? "" : `${at + 1} of ${counted.length}`,
    left: open ? `${open} left` : waiting ? "" : counted.length ? "All answered" : "No questions left",
    open,
    waiting,
  };
}

/** The questions that still wait on another version than the one shown, one entry per version. */
export function waitingElsewhere(view: ThreadView, postId: string | undefined): { post?: PostView; count: number; reviews: number }[] {
  const latest = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const shown = postId ?? latest;
  const by = new Map<string, { post?: PostView; count: number; reviews: number }>();
  for (const q of view.questions) {
    const id = q.post_id || latest;
    if (q.status !== "open" || !id || id === shown) continue;
    const entry = by.get(id) ?? { post: view.posts.find((p) => p.id === id), count: 0, reviews: 0 };
    entry.count += 1;
    if (q.review) entry.reviews += 1;
    by.set(id, entry);
  }
  return [...by.values()].sort((a, b) => (a.post?.seq ?? 0) - (b.post?.seq ?? 0));
}

/** The other versions that have comments you didn't send, oldest first. */
export function commentsElsewhere(view: ThreadView, postId: string | undefined, read: (key: string) => Words): PostView[] {
  const posts = [...view.posts].sort((a, b) => a.seq - b.seq);
  const shown = postId ?? posts.at(-1)?.id;
  return posts.filter((p) => p.id !== shown && commentsWait(p.id, read));
}

/** What the server asks in a review: 'Approve “Plan” (version 2)?'. */
const REVIEW = /Approve “.*” \((version \d+)\)\?/s;

/**
 * The question itself. text_html also holds the proposal and the advice, for apps that don't know those. A review is
 * shown right under the artifact's title, so it doesn't say it again.
 */
export function askedText(q: QuestionView): string {
  if (q.review) return q.text_html.replace(REVIEW, "Approve $1?");
  return q.ask_html || q.text_html;
}
