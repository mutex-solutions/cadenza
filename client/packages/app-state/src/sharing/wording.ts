/** The words sharing screens show that depend on data. */
import type { Person, PublishRequest, SentCopy, SharedItem } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";

import { personLabel } from "./theirRow.ts";

export { personLabel };

const kindWord = (kind?: string): string => (kind === "canvas" ? "note" : kind === "upload" ? "upload" : "artifact");

const COPY_STATES: Record<string, string> = {
  public: "Public",
  sent: "Sent",
  opened: "Opened",
  invited: "Invited",
  pending: "Invited",
  removed: "Removed",
  taken_down: "Taken down",
  unconfirmed: "Not confirmed",
};

/**
 * The state of a copy you sent, as the sender may see it.
 * A request reads the same whether it was accepted once, declined or not answered, so a decline never shows.
 */
export function copyStateLabel(c: SentCopy): string {
  return COPY_STATES[c.state] ?? "Sent";
}

/** "2 versions behind" when the original moved on, or "" when the copy is current. */
export function behindLabel(c: SentCopy): string {
  if (c.behind <= 0 || c.state === "removed") return "";
  return c.behind === 1 ? "1 version behind" : `${c.behind} versions behind`;
}

/** Where a copy went: its host for a public page, the person for a send; and that its source never confirmed it. */
export function copyWhere(c: SentCopy): string {
  const via = c.host ? ` via ${c.host}` : "";
  if (c.audience === "link") return `Copy link${via}${c.state === "unconfirmed" ? " · not confirmed" : ""}`;
  const where = c.audience !== "public" ? `${c.to ?? ""}${via}` : c.host ? `Published on ${c.host}` : "Published";
  return c.state === "unconfirmed" ? `${where} · not confirmed` : where;
}

/** The warning on someone whose name looks like one of your contacts', or "". */
export function looksLikeWarning(p: Person): string {
  return p.looks_like ? `Looks like @${p.looks_like}, who you know. Check before accepting.` : "";
}

/**
 * Under the title of what someone gave you, in the list and on the copy itself, which adds that it is read-only. A public
 * page says so: anybody with its address reads it. A server from before pages could be told of doesn't say what it is.
 */
export function receivedLine(from: Person, version?: number, what?: SharedItem["what"]): string {
  const page = what === "page" ? " · public page" : "";
  // A page that is off or has ended comes without its title, version and address.
  const which = version ? ` · version ${version}` : page && " · not open now";
  return `From ${personLabel(from)}${page}${which}`;
}

/** What a received item is called: a public page that is off or has ended comes without its title and address. */
export const receivedTitle = (it: SharedItem): string => it.title || (it.what === "page" && !it.link ? "Public page closed" : "Untitled");

/**
 * What a share request says: who, and whether it is a copy or a public page, never the title until asked. A server from
 * before pages could be told of doesn't say which.
 */
export function sharedLine(it: SharedItem, shownTitle?: string): string {
  const who = personLabel(it.from);
  if (it.what === "page") return shownTitle ? `${who} sent you the public page “${shownTitle}”` : `${who} sent you a public page`;
  if (it.what === "copy") return shownTitle ? `${who} sent you a copy of “${shownTitle}”` : `${who} sent you a copy`;
  const kind = kindWord(it.kind);
  return shownTitle ? `${who} wants to share “${shownTitle}”` : `${who} wants to share ${/^[aeiou]/.test(kind) ? "an" : "a"} ${kind}`;
}

/** What the owner is asked about an agent's publish or send request, naming the artifact. */
export function publishRequestLine(r: PublishRequest): string {
  const what = r.title ? `“${r.title}”` : "an artifact";
  const where = r.dest === "host" ? `publish ${what} to ${r.host || "another source"}` : `send a copy of ${what} to ${r.to ?? "a person"}`;
  return `${agentLabel(r.agent)} asks to ${where}`;
}

/** The line under an agent's reason for a publish or send request: nothing checks it. */
export const agentReasonNote = "Written by the agent, not verified. Check it fits what you asked for.";

/** The toast after you answer an agent's publish or send request. */
export function publishAnswerLine(r: PublishRequest, decision: "allow" | "deny"): string {
  const send = r.dest === "person" || (!!r.to && !r.host);
  if (decision === "deny") return `Not ${send ? "sent" : "published"}.`;
  return send ? `Sent to ${r.to ?? "them"} in your name` : `Published on ${r.host ?? "the other source"}`;
}

/** From when an agent that waits is told a no: the server's sharingdomain.UndoWindow. The apps offer Undo for as long. */
export const NO_TOLD_AFTER_MS = 10_000;

/**
 * What a late Undo of a no says: the request waits again, but the agent may be gone. `pressed` is when Don't allow
 * was. Undefined while the agent has heard nothing.
 */
export function undoneLateLine(r: PublishRequest, pressed: number, now: number = Date.now()): string | undefined {
  if (now - pressed < NO_TOLD_AFTER_MS) return undefined;
  return `It waits for you again. ${agentLabel(r.agent)} may have heard no already, so tell it to ask again`;
}

/** Name the source that gets permission, not the host that holds the copies. */
export function connectionLine(who: string): string {
  return `${who} can publish public pages and send copies to people under your name.`;
}

/** What Remove asks before a source (here, by its name) forgets a place it publishes to: its copies there stay. */
export function removeHostAsk(name: string, copies: number, here: string): { title: string; message: string } {
  const left =
    copies === 0
      ? ""
      : copies === 1
        ? ` The copy already on ${name} stays until you remove it there.`
        : ` The ${copies} copies already on ${name} stay until you remove them there.`;
  return { title: `Remove ${name}?`, message: `${here} stops publishing there.${left}` };
}

/** What Unpublish does when its source is not connected any more: the page itself has to be removed where it is. */
export function goneAsk(name: string): string {
  return `${name} is disconnected, so the page is still public. Open its link signed in to ${name}, unpublish it there, then remove it here.`;
}

/** What removing one copy from a source (by its name) asks, wherever copies are listed: the original may be deleted already. */
export function removeCopyAsk(c: SentCopy, source: string, disconnected = false): string {
  if (c.audience === "link") return `Take “${c.title}” back? The link stops working and everyone loses access.`;
  if (c.audience !== "public") return `Take “${c.title}” back from ${c.to || "them"}? They may have seen it.`;
  if (disconnected) return goneAsk(source);
  return `Unpublish “${c.title}” from ${source}? The link stops working. People who opened it may have saved it.`;
}
