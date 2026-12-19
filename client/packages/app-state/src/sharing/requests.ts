/**
 * Share requests in the library (R60–R62): which copies wait for your
 * answer, which events change them, and what the message after an answer
 * says. Both apps show them the same way.
 */
import type { SharedItem } from "@cadenza/app-transport/api";
import { personLabel } from "./wording.ts";

/** The copies sent to you that wait for an answer, newest first. */
export function shareRequests(items: SharedItem[]): SharedItem[] {
  return items.filter((i) => i.state === "request").sort((a, b) => b.created_at - a.created_at);
}

const SHARE_EVENTS = new Set(["share.requested", "share.decided", "copy.shared"]);

/** Whether an event may change the share requests: one arrived, or one was answered. */
export function shareEvent(kind: string): boolean {
  return SHARE_EVENTS.has(kind);
}

/** The message after answering a request. A decline or block never reaches the sender (R72). */
export function shareAnswerLine(it: SharedItem, decision: string): string {
  const who = personLabel(it.from);
  switch (decision) {
    case "always":
      return `${who} can now share with you directly`;
    case "decline":
      return `Declined. ${who} isn't told`;
    case "block":
      return `Blocked ${who} and reported them. They can't send to you again`;
    default:
      return it.title ? `Accepted “${it.title}”` : "Accepted";
  }
}
