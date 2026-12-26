/** Answering share requests: the messages after one, and what an agent asks for. */
import type { PublishRequest, SharedItem } from "@cadenza/app-transport/api";
import { pagesLine } from "../artifact/pages.ts";
import { personLabel } from "./wording.ts";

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

/** Whether an answer can be taken back. For an artifact itself only Decline: you leave it, and Settings → People unblocks. */
export function canUndoAnswer(it: Pick<SharedItem, "what">, decision: string): boolean {
  return it.what !== "original" || decision === "decline";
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
