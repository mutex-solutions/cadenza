// Where a reply points on a version, in plain words, the parts a request for changes can name, and which replies
// show as numbered pins: the same on the web and the phone.
import type { PostView, ReplyView, Spot } from "@cadenza/app-transport/api";
import { clock } from "../format.ts";

type SpotPost = Pick<PostView, "attachments">;

interface Slot {
  name: string;
  label?: string;
}

function slotsOf(data: unknown): Slot[] {
  const slots = (data as { slots?: unknown } | null | undefined)?.slots;
  return Array.isArray(slots) ? (slots as Slot[]).filter((s) => !!s?.name) : [];
}

function pct(n: number): string {
  return `${Math.round(n * 100)}%`;
}

/** Where a reply points, in plain words, e.g. "line 12 of Fix". */
export function describeSpot(spot: Spot, post?: SpotPost): string {
  const att = post?.attachments.find((a) => a.index === spot.attachment);
  const part = spot.block
    ? slotsOf(att?.data).find((s) => s.name === spot.block)?.label || spot.block
    : (att?.file?.name ?? `attachment ${spot.attachment + 1}`);
  if (spot.line !== undefined) return `line ${spot.line}${spot.side === "old" ? " (old)" : ""} of ${part}`;
  if (spot.time_ms !== undefined) return `${clock(spot.time_ms)} in ${part}`;
  if (spot.x !== undefined && spot.y !== undefined) {
    const area = spot.w !== undefined && spot.h !== undefined ? "area" : "spot";
    return `${area} at ${pct(spot.x)} across, ${pct(spot.y)} down in ${part}`;
  }
  if (spot.quote) return `“${spot.quote.length > 40 ? `${spot.quote.slice(0, 40)}…` : spot.quote}” in ${part}`;
  return part;
}

/** A part of a version a request for changes can point at: a block of its template, or an attached file. */
export interface PostPart {
  key: string;
  label: string;
  spot: Spot;
}

/** The parts of a version, in the order they show. */
export function postParts(post?: SpotPost): PostPart[] {
  return (post?.attachments ?? []).flatMap((a) => {
    const slots = slotsOf(a.data);
    if (slots.length) {
      return slots.map((s) => ({ key: `${a.index}:${s.name}`, label: s.label || s.name, spot: { attachment: a.index, block: s.name } }));
    }
    return a.file ? [{ key: `${a.index}`, label: a.file.name, spot: { attachment: a.index } }] : [];
  });
}

/**
 * The replies that show as numbered pins, in the order they were sent: pinned comments, and a request for changes
 * that names a part. An answer you corrected since has no pin.
 */
export function pinnedReplies<R extends Pick<ReplyView, "id" | "kind" | "question" | "verdict" | "spot">>(
  replies: R[],
): (R & { spot: Spot })[] {
  const last = new Map<string, string>();
  for (const r of replies) if (r.question) last.set(r.question, r.id);
  return replies.filter(
    (r): r is R & { spot: Spot } =>
      !!r.spot && (r.kind === "comment" || (r.verdict === "request_changes" && !!r.question && last.get(r.question) === r.id)),
  );
}
