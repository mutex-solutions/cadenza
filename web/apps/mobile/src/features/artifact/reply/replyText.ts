/** Plain-words labels for the reply panel: where a pin points and what kind of reply was sent. */
import type { ReplyView, Spot } from "@cadenza/app-transport/api";

/** Where a picked spot is, e.g. "attachment 1 · fix · line 12 (old)". */
export function pinnedSpotText(s: Spot): string {
  const parts = [`attachment ${s.attachment + 1}`];
  if (s.block) parts.push(s.block);
  if (s.line) parts.push(`line ${s.line}${s.side ? ` (${s.side})` : ""}`);
  if (s.time_ms !== undefined) parts.push(`at ${Math.floor(s.time_ms / 1000)} s`);
  if (s.x !== undefined && s.y !== undefined) parts.push(`at ${Math.round(s.x * 100)}%, ${Math.round(s.y * 100)}%`);
  return parts.join(" · ");
}

/** The heading of a reply already sent. */
export function replyLabel(r: ReplyView): string {
  switch (r.kind) {
    case "answer":
      return r.choice ? `Answer: ${r.choice}` : "Answer";
    case "verdict":
      return r.verdict === "approve" ? "Approved" : "Requested changes";
    case "comment":
      return "Pinned comment";
    case "sketch":
      return "Sketch";
    default:
      return "Note";
  }
}
