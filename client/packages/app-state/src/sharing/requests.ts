/** Share requests in the library: which copies wait for your answer, and the message after one. */
import type { PublishRequest, SharedItem } from "@cadenza/app-transport/api";
import { pagesLine } from "../artifact/pages.ts";
import { personLabel } from "./wording.ts";

/** The copies sent to you that wait for an answer, newest first. */
export function shareRequests(items: SharedItem[]): SharedItem[] {
  return items.filter((i) => i.state === "request").sort((a, b) => b.created_at - a.created_at);
}

const SHARE_EVENTS = new Set(["share.requested", "share.decided", "copy.shared", "copy.taken_back", "shared.changed"]);

/** Whether an event may change what people shared with you: something arrived, was answered, changed, or was taken back. */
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

/** Which version an agent's request sends, numbered as the tabs are, and whether the copy keeps up to date. A server before v0.3.5 names none and sends the latest. */
export function publishScope(r: PublishRequest): string {
  const mode = r.sync ? "Keeps up to date" : "Once";
  return `${r.version ? `Version ${r.number ?? r.version}` : "Latest version"} · ${mode}`;
}

/** That an agent's request sends every page of its version; empty without pages, and from a server that doesn't count them. */
export function publishPages(r: PublishRequest): string {
  return pagesLine(r.pages ?? 0);
}

/**
 * The answer to an agent's request. An allow names the version shown: the server sends that one, or refuses if there is a
 * newer one. `as` is the @name the card showed, for a send to a person.
 */
export function publishDecision(
  r: PublishRequest,
  decision: "allow" | "deny",
  as: { as?: string } = {},
): { decision: string; version?: number; as?: string } {
  return decision === "allow" ? { decision, ...(r.version ? { version: r.version } : {}), ...as } : { decision };
}
