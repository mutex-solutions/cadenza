/** The public pages of one artifact, for the list and for one page: which are open, and what each says about itself. */
import { ApiError, type Client, serverNow } from "@cadenza/app-transport";
import type { CopySetInput, SentCopy } from "@cadenza/app-transport/api";
import { dayText, madeDay } from "../exactFormat.ts";
import { sourceId } from "../sources/address.ts";
import type { ShareSource } from "./destinations.ts";

type Caller = Pick<Client, "call">;

export type PageState = "active" | "off" | "ended" | "taken_down" | "unconfirmed";

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

/** Whether visitors get in. A page can end while the list is open, so the clock counts too. */
export function pageState(c: SentCopy, now: number = serverNow()): PageState {
  if (c.state === "taken_down" || c.state === "unconfirmed") return c.state;
  if (c.off) return "off";
  return c.ended || (!!c.ends_at && c.ends_at <= now) ? "ended" : "active";
}

export const pageStateLabels: Record<PageState, string> = {
  active: "Active",
  off: "Off",
  ended: "Expired",
  taken_down: "Taken down",
  unconfirmed: "Not confirmed",
};

/** The public pages that still stand, newest first: those anybody can open, and the others. */
export function publicPages(copies: readonly SentCopy[], now: number = serverNow()): { active: SentCopy[]; shut: SentCopy[] } {
  const pages = copies.filter((c) => c.audience === "public" && c.state !== "removed").sort((a, b) => b.created_at - a.created_at);
  return {
    active: pages.filter((c) => pageState(c, now) === "active"),
    shut: pages.filter((c) => pageState(c, now) !== "active"),
  };
}

/** "Never expires", "Expires in 6 days", "Expired 25 Dec". */
export function endLine(endsAt: number | undefined, now: number = serverNow()): string {
  if (!endsAt) return "Never expires";
  const left = endsAt - now;
  if (left <= 0) return `Expired ${dayText(endsAt, now)}`;
  if (left <= HOUR) return "Expires within an hour";
  // "1 day" chosen a moment ago reads "1 day", not "24 hours".
  const [n, unit] = left <= DAY - HOUR ? [Math.ceil(left / HOUR), "hour"] : [Math.ceil(left / DAY), "day"];
  return `Expires in ${n} ${unit}${n === 1 ? "" : "s"}`;
}

/** What a page is called: the name its owner gave it, else where it is. */
export const pageTitle = (c: SentCopy, place: { name: string }): string => c.name || `Page on ${place.name}`;

/** The line under a page in the list: "version 3 of 4 · expires in 6 days". One without a name also says its day. */
export function pageLine(c: SentCopy, now: number = serverNow()): string {
  const end = c.ends_at ? endLine(c.ends_at, now) : "";
  const day = c.name ? "" : `created ${madeDay(c.created_at, now)}`;
  const version = `version ${c.version}${c.behind > 0 ? ` of ${c.version + c.behind}` : ""}`;
  return [version, day, end.toLowerCase().replace(/^expired .*/, ""), c.sent_by && `by ${c.sent_by}`].filter(Boolean).join(" · ");
}

/** The row that leads to the list: "2 active · 1 inactive". */
export function pagesCount({ active, shut }: { active: readonly unknown[]; shut: readonly unknown[] }): string {
  const not = shut.length ? ` · ${shut.length} inactive` : "";
  return `${active.length || "None"} active${not}`;
}

/** Turning a link back on does not extend its expiry. */
export function offLine(expired: boolean): string {
  return expired ? "Turn it on and set a later expiry." : "The same link works again when you turn it on.";
}

/** What the page's switch says beside its state. */
export function pageStateLine(c: SentCopy, now: number = serverNow()): string {
  switch (pageState(c, now)) {
    case "active":
      return "Anyone with the link can view\u00a0it.";
    case "off":
      return offLine(!!c.ended || (!!c.ends_at && c.ends_at <= now));
    case "ended":
      return "Set a later date and the same link works again.";
    case "taken_down":
      return "An admin took it down after a report. Open the link to see why and to send a counter-notice.";
    case "unconfirmed":
      return "The server didn't respond. The page may be public.";
  }
}

/** Where a page is, and whether that server can still be asked to change it. */
export { copyPlace as pagePlace } from "./destinations.ts";

/** What resetting a public page's link asks. A page has readers, nobody to remove. */
export const resetPageAsk = "The old link stops working for everyone. Send readers the new link.";

/** The last thing to do with a page: what the row, the question and the message after it say. */
export function unpublishWords(place: { name: string; url: string; disconnected: boolean }, here: ShareSource) {
  // A server that is not connected can't be asked to take the page down, unless the page is on this one.
  if (place.disconnected && sourceId(place.url) !== sourceId(here.url)) {
    return {
      onlyHere: true,
      action: "Remove from this list",
      line: `This won't unpublish the page on ${place.name}.`,
      title: "Remove from the list?",
      ask: `${place.name} is disconnected, so this won't unpublish the page. To unpublish it, open its link signed in to ${place.name}.`,
      done: "Removed from this list",
    };
  }
  return {
    onlyHere: false,
    action: "Unpublish",
    line: "",
    title: "Unpublish this page?",
    ask: "The link stops working for good. People who opened it may have saved it. Your artifact isn't changed.",
    done: "Unpublished",
  };
}

/** Said for a page on a server from before pages had an end and a switch. */
export const OLD_HOST = "This server can't expire or turn off a page. You can still unpublish.";

export interface HostCan {
  copyLinks?: boolean;
  setPages: boolean;
  tell: boolean;
  /** An invite opens only for an account with the address it went to. */
  matchEmail: boolean;
}

/** What this server itself can do with a page: the first one gives it an id as a place, and changes nothing about it. */
export const HERE_CAN: HostCan = { setPages: true, tell: true, matchEmail: true };

/** What the server that holds a page can do with it. "" is this server, not set up as a place yet. */
export async function hostCan(client: Caller, hostId: string): Promise<HostCan> {
  if (!hostId) return HERE_CAN;
  const can = await client.call("share-host-can", { params: { id: hostId } });
  return { setPages: can.set_pages, tell: can.tell, matchEmail: can.match_email, copyLinks: can.copy_links };
}

/** No answer came, so what was asked may have been done all the same. */
export const unanswered = (e: unknown): boolean => e instanceof ApiError && (e.offline || e.kind === "unavailable");

/** Sets a page. After an answer that got lost, what the page's server has is read back, so the list tells the truth. */
export async function setPage(client: Caller, id: string, change: CopySetInput): Promise<SentCopy> {
  try {
    return await client.call("copy-set", { params: { id }, body: change });
  } catch (e) {
    if (unanswered(e)) await client.call("copy-set", { params: { id }, body: {} }).catch(() => undefined);
    throw e;
  }
}

/** Resets a page's link. Asking twice with the same old link resets it only once. */
export async function renewPage(client: Caller, c: Pick<SentCopy, "id" | "link">): Promise<SentCopy> {
  const ask = () => client.call("copy-renew", { params: { id: c.id }, body: { link: c.link } });
  try {
    return await ask();
  } catch (e) {
    if (unanswered(e)) return ask();
    throw e;
  }
}

/** Under "Version 3 is public": the page's name, or who reads it when it has none, and your version when it is behind. */
export function inForceLine(c: SentCopy, now: number = serverNow()): string {
  const yours = c.behind > 0 ? `You are at version\u00a0${c.version + c.behind}.` : "";
  return c.name ? [`“${c.name}”`, yours].filter(Boolean).join(" · ") : [pageStateLine(c, now), yours].filter(Boolean).join(" ");
}

/** What turning Keep up to date back on will send, including changes by other people. */
export function syncHint(copy: SentCopy, line: string): string {
  return copy.sync_paused ? `Paused because others can edit. If you turn it on, their edits go there too. ${line}` : line;
}
