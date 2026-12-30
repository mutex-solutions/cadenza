// The comment button of a version's parts, the same on the web and the phone: who has one, what it says, which comments
// it opens and what a comment on a part or on a heading of the text sends.
import type { PostView, ReplyView, Spot, ThreadSummary, ThreadView } from "@cadenza/app-transport/api";
import { madeByAgent } from "./editing.ts";
import { isOwnArtifact } from "./heading.ts";
import { pinnedReplies } from "./spots.ts";

/** write: comments can be added. read: those that are there can be opened. none: nobody would get one. */
type Commenting = "write" | "read" | "none";

/**
 * Whether anybody reads what you write about a version: on personal work, only an agent’s version has somebody. Shared drawings also have readers. A copy
 * is nobody's work here: whoever made the original never hears of it.
 */
export function hasReader(
  view: { thread: Pick<ThreadSummary, "kind">; origin?: ThreadView["origin"] },
  post: Parameters<typeof madeByAgent>[0],
  shared = false,
): boolean {
  return !view.origin && (!isOwnArtifact(view.thread) || madeByAgent(post) || (shared && view.thread.kind === "drawing"));
}

/**
 * What the comment buttons of a version do for the person looking at it. Every rule about who may comment belongs here:
 * someone who can only view (viewer) reads the comments and adds none.
 */
export function commenting(
  view: Pick<ThreadView, "thread" | "origin">,
  post: PostView | undefined,
  viewer = false,
  shared = false,
): Commenting {
  if (!post || !hasReader(view, post, shared)) return "none";
  return viewer ? "read" : "write";
}

/**
 * What a comment is about: a part of the version, or a heading of its text. A heading has no spot, because the server
 * knows only the parts of attachments. An empty label is the text as a whole.
 */
export interface CommentPlace {
  label: string;
  spot?: Spot;
}

const LABEL_MAX = 80;

function headingLabel(text: string): string {
  const said = [...text.replace(/\s+/g, " ").trim()];
  return said.length > LABEL_MAX ? `${said.slice(0, LABEL_MAX).join("")}…` : said.join("");
}

/**
 * What each heading of a text is called, in order. A second one with the same words gets a number that no other heading
 * has, also not in its own words. taken: the names of another text of the same version.
 */
export function headingLabels(texts: readonly string[], taken: readonly string[] = []): string[] {
  const labels = texts.map(headingLabel);
  const own = new Set(labels);
  const used = new Set(taken);
  const next = new Map<string, number>();
  return labels.map((label) => {
    let name = label;
    let n = next.get(label) ?? 2;
    while (used.has(name) || (name !== label && own.has(name))) name = `${label} (${n++})`;
    next.set(label, n);
    used.add(name);
    return name;
  });
}

export const placeName = (place: CommentPlace): string => place.label || "the text";

/** The name of a comment button: "Comment on Summary", "2 comments on Numbers". */
export function commentButtonName(label: string, count: number): string {
  const on = placeName({ label });
  return count ? `${count} ${count === 1 ? "comment" : "comments"} on ${on}` : `Comment on ${on}`;
}

const HEAD = ["On “", "”: "] as const;
const headed = (label: string) => HEAD.join(label);

/** What a comment on a place says to the server. One on a heading names it in its words. */
export function commentSaid(place: CommentPlace, text: string): { kind: string; text: string; spot?: Spot } {
  if (place.spot) return { kind: "comment", text, spot: place.spot };
  return { kind: "note", text: place.label ? headed(place.label) + text : text };
}

/** Under which spot words begun for a place are kept on the device: a heading has one of its own, that no server sees. */
export function draftSpot(place: CommentPlace): Spot {
  return place.spot ?? { attachment: -1, block: `text:${place.label}` };
}

/** Whether a comment as it was sent is these words on the place their draft is kept under. */
export function saidOn(sent: { kind?: string; text?: string }, words: string, isPlace: (spot: Spot) => boolean): boolean {
  if (sent.text === words) return sent.kind !== "note" || isPlace(draftSpot({ label: "" }));
  const end = HEAD[1] + words;
  if (sent.kind !== "note" || !sent.text?.startsWith(HEAD[0]) || !sent.text.endsWith(end)) return false;
  return isPlace(draftSpot({ label: sent.text.slice(HEAD[0].length, -end.length) }));
}

export const samePart = (a: Spot, b: Spot): boolean => a.attachment === b.attachment && (a.block ?? "") === (b.block ?? "");

const isNote = (r: ReplyView, postId: string) => r.post === postId && r.kind === "note" && !r.question && !r.spot && !!r.text;

/** The comments on a place, in the order they were sent. */
export function commentsOn(replies: readonly ReplyView[], postId: string, place: CommentPlace): ReplyView[] {
  const { spot, label } = place;
  if (spot) return pinnedReplies([...replies]).filter((r) => r.post === postId && samePart(r.spot, spot));
  return replies.filter((r) => isNote(r, postId) && (!label || r.text?.startsWith(headed(label))));
}

/** The words of a comment as they show among those on a place, which needs no naming there. */
export function wordsListed({ text = "" }: Pick<ReplyView, "text">, { spot, label }: CommentPlace): string {
  const head = headed(label);
  return !spot && label && text.startsWith(head) ? text.slice(head.length) : text;
}

/** No label is longer: its characters may be two units each, and "…" and a number like " (12)" follow. */
const LABEL_UNITS = 2 * LABEL_MAX + 12;

/** Every label a comment can name with its first words: a heading may itself have a quoted word before a colon. */
function labelsNamed(text: string): string[] {
  const line = text.slice(0, HEAD[0].length + LABEL_UNITS + HEAD[1].length).split("\n", 1)[0] ?? "";
  if (!line.startsWith(HEAD[0])) return [];
  const ends: number[] = [];
  for (let at = line.indexOf(HEAD[1]); at >= 0; at = line.indexOf(HEAD[1], at + 1)) ends.push(at);
  return ends.map((end) => line.slice(HEAD[0].length, end)).filter(Boolean);
}

/** How many labels are counted for notes that could name several. Few notes do, and a phone hands the counts to its page. */
const LABELS_MAX = 1000;

/** How many comments each heading has, by its label, the same that commentsOn lists; under "" those on the whole text. */
export function headingCounts(replies: readonly ReplyView[], postId: string): Record<string, number> {
  const counts = new Map<string, number>();
  for (const r of replies) {
    if (!isNote(r, postId)) continue;
    const named = labelsNamed(r.text ?? "");
    for (const label of ["", ...named]) {
      if (named.length > 1 && counts.size >= LABELS_MAX && !counts.has(label)) continue;
      counts.set(label, (counts.get(label) ?? 0) + 1);
    }
  }
  return Object.fromEntries(counts);
}

const PICTURE_BLOCKS = ["image", "gallery", "compare"];

/** Whether a place is a picture, where one spot can be pointed at. */
export function isPicture(post: Pick<PostView, "attachments">, { spot }: CommentPlace): boolean {
  const attachment = post.attachments.find((a) => a.index === spot?.attachment);
  if (attachment?.file) return attachment.file.type.startsWith("image/");
  const slots = (attachment?.data as { slots?: unknown } | undefined)?.slots;
  const slot = Array.isArray(slots) && (slots as { name?: string; block?: string }[]).find((s) => s.name === spot?.block);
  return !!slot && PICTURE_BLOCKS.includes(slot.block ?? "");
}
