// Where a reply points on a version, in plain words, the parts a request for changes can name, and which replies
// show as numbered pins: the same on the web and the phone.
import { shortened, type Client } from "@cadenza/app-transport";
import type { PostView, ReplyView, Spot } from "@cadenza/app-transport/api";
import { clock } from "../exactFormat.ts";
import { readVersion } from "../serverFeatures.ts";
import { isServerName, partName } from "../templates/words.ts";
import { pageOfPart, pagesOf } from "./pages.ts";

type SpotPost = Pick<PostView, "attachments">;

interface Slot {
  name: string;
  label?: string;
  block?: string;
  value?: unknown;
  /** A part's own heading in a paged version, where label also carries the page for older apps. */
  heading?: string;
}

/** How each part of an attachment is named: by its label, or in a paged version "Link rules, page Sharing". */
function partNamer(data: unknown): (s: Slot) => string {
  const pages = pagesOf(data);
  if (!pages.length) return partName;
  return (s) => {
    const page = pageOfPart(pages, s.name);
    if (!page) return s.heading || partName(s);
    return s.heading ? `${s.heading}, page ${page.title}` : `Page ${page.title}`;
  };
}

function slotsOf(data: unknown): Slot[] {
  const slots = (data as { slots?: unknown } | null | undefined)?.slots;
  return Array.isArray(slots) ? (slots as Slot[]).filter((s) => !!s?.name) : [];
}

/** Which place on its part a reply points at, e.g. "line 12", "line 1 of web/index.ts" or "a spot"; nothing when it is the part as a whole. */
export function spotOnPart(spot: Spot): string {
  if (spot.line !== undefined) return `line ${spot.line}${spot.side === "old" ? " (old)" : ""}${spot.file ? ` of ${spot.file}` : ""}`;
  if (spot.time_ms !== undefined) return clock(spot.time_ms);
  if (spot.x !== undefined && spot.y !== undefined) return spot.w !== undefined && spot.h !== undefined ? "an area" : "a spot";
  if (spot.quote) return `“${shortened(spot.quote, 40)}”`;
  return "";
}

/** Where a reply points, in plain words, e.g. "line 12 of Fix". */
export function describeSpot(spot: Spot, post?: SpotPost): string {
  const att = post?.attachments.find((a) => a.index === spot.attachment);
  if (att?.file && post?.attachments.some((a) => a.file?.drawing?.png === att.file?.sha256)) return "this drawing";
  const key = spot.block ? `${spot.attachment}:${spot.block}` : `${spot.attachment}`;
  // A part that is gone, or whose version isn't here, is not called by a name of the server's own.
  const block = spot.block && isServerName(spot.block) ? "a block" : spot.block;
  const part = postParts(post).find((p) => p.key === key)?.label || block || (att?.file?.name ?? `attachment ${spot.attachment + 1}`);
  const on = spotOnPart(spot);
  return on ? `${on} ${spot.line === undefined || spot.file ? "in" : "of"} ${part}` : part;
}

/**
 * The part a spot is on, without the place in it: the attachment, its block, and which picture of a gallery or a before
 * and after pair. Words begun for a comment are kept under it.
 */
export function spotPart({ attachment, block, quote }: Spot): string {
  const picture = /^(Image \d+|Before$|After$)/.exec(quote ?? "")?.[0] ?? "";
  return `${attachment}:${block ?? ""}:${picture}`;
}

/** A part of a version a request for changes can point at: a block of its template, or an attached file. */
export interface PostPart {
  key: string;
  label: string;
  /** Short title when the page name would be cut off. */
  heading?: string;
  spot: Spot;
}

/** The parts of a version, in the order they show. Two with the same name say which attachment, or block, each is. */
export function postParts(post?: SpotPost): PostPart[] {
  const parts = (post?.attachments ?? []).flatMap((a): PostPart[] => {
    const slots = slotsOf(a.data);
    if (slots.length) {
      const name = partNamer(a.data);
      return slots.map((s) => ({
        key: `${a.index}:${s.name}`,
        label: name(s),
        ...(s.heading ? { heading: s.heading } : {}),
        spot: { attachment: a.index, block: s.name },
      }));
    }
    return a.file ? [{ key: `${a.index}`, label: a.file.name, spot: { attachment: a.index } }] : [];
  });
  return parts.map((p) => {
    const same = parts.filter((o) => o !== p && o.label === p.label);
    const here = parts.filter((o) => o.label === p.label && o.spot.attachment === p.spot.attachment);
    const key = p.spot.block ?? "";
    const which = [
      here.length > 1 && (isServerName(key) ? `${here.indexOf(p) + 1}` : key),
      same.some((o) => o.spot.attachment !== p.spot.attachment) && `attachment ${p.spot.attachment + 1}`,
    ].filter(Boolean);
    return which.length ? { ...p, label: `${p.label} (${which.join(", ")})` } : p;
  });
}

/** Whether a server keeps the part an answer points at: servers before 0.3.2 drop it without a word. */
function keepsPart(server: string | undefined): boolean {
  if (!server) return false;
  const v = /^v?(\d+)\.(\d+)\.(\d+)/.exec(server);
  if (!v) return true; // built from source
  const [major = 0, minor = 0, patch = 0] = v.slice(1).map(Number);
  return major > 0 || minor > 3 || (minor === 3 && patch >= 2);
}

/** What a request for changes sends. A server that would drop the part gets its name in the words instead. */
export async function changesBody(client: Pick<Client, "call">, text: string, part?: PostPart): Promise<{ text: string; spot?: Spot }> {
  if (!part) return { text };
  const version = await readVersion(client).catch(() => undefined);
  return keepsPart(version?.server) ? { text, spot: part.spot } : { text: changesText(text, part) };
}

export function changesText(text: string, part: PostPart): string {
  return `On ${part.label}: ${text}`;
}

/**
 * The replies that show as numbered pins, in the order they were sent: pinned comments, and a request for changes
 * that names a part. An answer you corrected since has no pin.
 */
export function pinnedReplies<R extends Pick<ReplyView, "id" | "kind" | "question" | "verdict" | "spot">>(
  replies: R[],
): (R & { spot: Spot })[] {
  const old = correctedReplies(replies);
  return replies.filter(
    (r): r is R & { spot: Spot } =>
      !!r.spot && (r.kind === "comment" || (r.verdict === "request_changes" && !!r.question && !old.has(r.id))),
  );
}

/** The ids of answers a later answer to the same question corrected. */
export function correctedReplies(replies: readonly Pick<ReplyView, "id" | "question">[]): Set<string> {
  const last = new Map<string, string>();
  for (const r of replies) if (r.question) last.set(r.question, r.id);
  return new Set(replies.filter((r) => r.question && last.get(r.question) !== r.id).map((r) => r.id));
}
