// The questions of one version in the order you read them, which one a place shows, and what the bar on top says.
import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { pagesOf, pageOfPart } from "../artifact/pages.ts";
import type { Words } from "../artifact/unsent.ts";
import { commentsWait, wordsKey } from "../artifact/unsent.ts";

/** A page question goes before its first block. Older viewers use that block as the fallback. */
export interface Place {
  attachment: number;
  block?: string;
  page?: string;
}

/** One question as you see it. waiting: your answer is in the queue and hasn't been sent. */
export interface Asked {
  q: QuestionView;
  /** Page containing the question, including questions at blocks. */
  page?: string;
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
  if (!at) return TOP;
  return at.page ? `${at.attachment}/${at.page}` : `${at.attachment}:${at.block ?? ""}`;
}

function slotNames(data: unknown): string[] {
  const slots = (data as { slots?: unknown } | null | undefined)?.slots;
  return Array.isArray(slots) ? (slots as { name?: string }[]).map((s) => s?.name ?? "") : [];
}

/** Map both page and block anchors to reading order, even when several questions share a block. */
function placesOf(post: PostView | undefined) {
  const places = new Map<string, { at: Place; page?: string; rank: number }>();
  for (const a of post?.attachments ?? []) {
    const attachment = a.index;
    const pages = pagesOf(a.data);
    const add = (at: Place, page?: string) => places.set(placeKey(at), { at, page, rank: places.size });
    for (const block of slotNames(a.data)) {
      const page = pageOfPart(pages, block);
      if (page?.parts[0] === block) add({ attachment, block, page: page.id }, page.id);
      add({ attachment, block }, page?.id);
    }
    add({ attachment });
  }
  return places;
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
  const rank = (at: Place | undefined) => places.get(placeKey(at))?.rank ?? -1;
  return view.questions
    .filter((q) => !q.review && (q.post_id || latest) === shown)
    .sort(inOrder)
    .flatMap((q): Asked[] => {
      const reply = replies.get(q.id);
      const state = stateOf(q, reply, read);
      if (!state) return [];
      const at = q.at;
      const place = at && places.get(placeKey(at.block ? { attachment: at.attachment, block: at.block } : at));
      const here = place && drawn(place.at) ? place : undefined;
      return [{ q, state, ...(here ? { at: here.at, ...(here.page ? { page: here.page } : {}) } : {}), ...(reply ? { reply } : {}) }];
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
  /** Pages keep the count even when nothing is left here. A single unplaced question needs no arrows. */
  show: boolean;
  /** With the count, the arrows and the list. Without, only the queue: a single question at the top needs no way to it. */
  steps: boolean;
  /** Local progress on pages; otherwise the position of the current question. */
  position: string;
  /** Open counts by page for Contents. */
  counts?: Record<string, number>;
  /** "13 left", "All answered", or "No questions left" after a skip or withdrawal. Empty while only the queue is left. */
  left: string;
  /** How many still have no answer, not even one that waits. */
  open: number;
  /** Answers and comments that wait to be sent. */
  waiting: number;
}

/** "2 of 3" among the questions of a version, without the withdrawn ones. Empty for one alone. */
export function placeOf(asked: readonly Asked[], id: string | undefined): string {
  const counted = asked.filter((a) => a.state !== "withdrawn");
  const at = counted.findIndex((a) => a.q.id === id);
  return at < 0 || counted.length < 2 ? "" : `${at + 1} of ${counted.length}`;
}

export function barOf(asked: readonly Asked[], current: string | undefined, comments = 0, page?: string): AskedBar {
  const counted = asked.filter((a) => a.state !== "withdrawn");
  const open = counted.filter((a) => a.state === "open").length;
  const waiting = counted.filter((a) => a.state === "waiting").length + comments;
  const needsArrows = asked.length > 1 || !!asked[0]?.at;
  if (page) {
    const counts: Record<string, number> = Object.create(null);
    for (const a of counted) if (a.page && a.state === "open") counts[a.page] = (counts[a.page] ?? 0) + 1;
    const total = counted.filter((a) => a.page === page).length;
    const left = counts[page] ?? 0;
    const steps = !!total || (open > 0 && needsArrows);
    return {
      show: steps || waiting > 0,
      steps,
      position: !total ? `None here · ${open} left overall` : `${total} question${total === 1 ? "" : "s"} here · ${left} left`,
      left: total && open > left ? `${open} left overall` : "",
      counts,
      open,
      waiting,
    };
  }
  const answered = counted.length && counted.every((a) => a.state === "answered");
  const at = counted.findIndex((a) => a.q.id === current);
  return {
    show: waiting > 0 || (open > 0 && needsArrows),
    steps: needsArrows,
    position: at < 0 ? "" : `${at + 1} of ${counted.length}`,
    left: open ? `${open} left` : waiting ? "" : answered ? "All answered" : "No questions left",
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
