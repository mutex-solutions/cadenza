/** Share requests in the library: which copies wait for your answer, and the message after one. */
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

/** The message after answering a request. A decline or block never reaches the sender. */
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
