/**
 * The words sharing screens show that depend on data: where a sent copy
 * stands (never a decline or a block, R72), how a share request reads before
 * and after its title is shown (R60), and who a person is (R74).
 */
import type { Person, PublishRequest, SentCopy, SharedItem } from "@cadenza/app-transport/api";

const COPY_STATES: Record<string, string> = {
  public: "Public",
  sent: "Sent",
  opened: "Opened",
  invited: "Invited",
  removed: "Removed",
};

/**
 * The state of a copy you sent, as the sender may see it. A copy to someone
 * who hasn't accepted you went as a request and reads the same whether they
 * accepted it this once, declined or haven't answered (R72), so it never
 * says they still have to accept (F-15). Unknown states read "Sent".
 */
export function copyStateLabel(c: SentCopy): string {
  if (c.state === "pending") return c.to ? `Sent to ${c.to} as a request` : "Sent as a request";
  return COPY_STATES[c.state] ?? "Sent";
}

/** "2 versions behind" when the original moved on, or "" when the copy is current. */
export function behindLabel(c: SentCopy): string {
  if (c.behind <= 0 || c.state === "removed") return "";
  return c.behind === 1 ? "1 version behind" : `${c.behind} versions behind`;
}

/** Where a copy went: its host for a public link, the person for a send. */
export function copyWhere(c: SentCopy): string {
  if (c.audience === "public") return c.host ? `Public link on ${c.host}` : "Public link";
  return c.host ? `${c.to ?? ""} via ${c.host}` : (c.to ?? "");
}

/** A person as others see them: their name, or @handle on its server. */
export function personLabel(p: Person): string {
  return p.name || `@${p.handle}`;
}

/** The warning on someone whose name looks like one of your contacts', or "". */
export function looksLikeWarning(p: Person): string {
  return p.looks_like ? `Looks like @${p.looks_like}, who you know. Check before accepting.` : "";
}

/** A row in Shared with you: a request says who and what kind, never the title until asked. */
export function sharedLine(it: SharedItem, shownTitle?: string): string {
  const who = personLabel(it.from);
  if (it.state === "request") return shownTitle ? `${who} wants to share “${shownTitle}”` : `${who} wants to share a ${it.kind}`;
  const by = it.sent_by ? `, sent by ${it.sent_by}` : "";
  return `${it.title ?? "Untitled"} · from ${who}${by}`;
}

/** What the owner is asked about an agent's publish or send request. */
export function publishRequestLine(r: PublishRequest): string {
  const where = r.dest === "host" ? `publish it to ${r.host || "another source"}` : `send it to ${r.to ?? "a person"}`;
  return `${r.agent} asks to ${where}`;
}
