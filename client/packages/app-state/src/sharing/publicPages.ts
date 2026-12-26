/** The public pages of one artifact, for the list and for one page: which are open, and what each says about itself. */
import { ApiError, type Client } from "@cadenza/app-transport";
import type { CopySetInput, SentCopy } from "@cadenza/app-transport/api";
import { dayText } from "../format.ts";
import { sourceId } from "../sources/address.ts";
import type { ShareSource } from "./destinations.ts";

type Caller = Pick<Client, "call">;

export type PageState = "active" | "off" | "ended" | "taken_down" | "unconfirmed";

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

/** Whether visitors get in. A page can end while the list is open, so the clock counts too. */
export function pageState(c: SentCopy, now: number = Date.now()): PageState {
  if (c.state === "taken_down" || c.state === "unconfirmed") return c.state;
  if (c.off) return "off";
  return c.ended || (!!c.ends_at && c.ends_at <= now) ? "ended" : "active";
}

export const pageStateLabels: Record<PageState, string> = {
  active: "Active",
  off: "Off",
  ended: "Ended",
  taken_down: "Taken down",
  unconfirmed: "Not confirmed",
};

/** The public pages that still stand, newest first: those anybody can open, and the others. */
export function publicPages(copies: readonly SentCopy[], now: number = Date.now()): { active: SentCopy[]; shut: SentCopy[] } {
  const pages = copies.filter((c) => c.audience === "public" && c.state !== "removed").sort((a, b) => b.created_at - a.created_at);
  return {
    active: pages.filter((c) => pageState(c, now) === "active"),
    shut: pages.filter((c) => pageState(c, now) !== "active"),
  };
}

/** "Never ends", "Ends in 6 days", "Ended 25 Dec". */
export function endLine(endsAt: number | undefined, now: number = Date.now()): string {
  if (!endsAt) return "Never ends";
  const left = endsAt - now;
  if (left <= 0) return `Ended ${dayText(endsAt, now)}`;
  if (left <= HOUR) return "Ends within an hour";
  // "1 day" chosen a moment ago reads "1 day", not "24 hours".
  const [n, unit] = left <= DAY - HOUR ? [Math.ceil(left / HOUR), "hour"] : [Math.ceil(left / DAY), "day"];
  return `Ends in ${n} ${unit}${n === 1 ? "" : "s"}`;
}

/** What a page is called: the name its owner gave it, else where it is. */
export const pageTitle = (c: SentCopy, place: { name: string }): string => c.name || `Page on ${place.name}`;

/** The line under a page in the list: "version 3 of 4 · ends in 6 days". One without a name also says its day. */
export function pageLine(c: SentCopy, now: number = Date.now()): string {
  const end = c.ends_at ? endLine(c.ends_at, now) : "";
  const day = c.name ? "" : `made ${dayText(c.created_at, now)}`;
  const version = `version ${c.version}${c.behind > 0 ? ` of ${c.version + c.behind}` : ""}`;
  return [version, day, end.toLowerCase().replace(/^ended .*/, ""), c.sent_by && `by ${c.sent_by}`].filter(Boolean).join(" · ");
}

/** The row that leads to the list: "2 active · 1 not active". */
export function pagesCount({ active, shut }: { active: readonly unknown[]; shut: readonly unknown[] }): string {
  const not = shut.length ? ` · ${shut.length} not active` : "";
  return `${active.length || "None"} active${not}`;
}

/** What the page's switch says beside its state. */
export function pageStateLine(c: SentCopy, now: number = Date.now()): string {
  switch (pageState(c, now)) {
    case "active":
      return "Anybody with the address reads\u00a0it.";
    case "off":
      return "Nobody can open it. The address stays.";
    case "ended":
      return "Nobody can open it. A later end opens it again, at the same address.";
    case "taken_down":
      return "An admin took it down after a report. Open the address to see why and to send a counter-notice.";
    case "unconfirmed":
      return "The server did not answer when this was published, so a page may be there or not.";
  }
}

/** Where a page is, and whether that server can still be asked to change it. */
export { copyPlace as pagePlace } from "./destinations.ts";

export const newAddressAsk = "The old address stops working at once. Send the new one to the people who still need it.";

/** The last thing to do with a page: what the row, the question and the message after it say. */
export function unpublishWords(place: { name: string; url: string; disconnected: boolean }, here: ShareSource) {
  // A server that is not connected can't be asked to take the page down, unless the page is on this one.
  if (place.disconnected && sourceId(place.url) !== sourceId(here.url)) {
    return {
      onlyHere: true,
      action: "Remove from this list",
      line: `The page on ${place.name} stays as it is.`,
      title: "Remove from the list?",
      ask: `${place.name} is not connected any more, so this doesn't change the page there. To take it down, open its address signed in to ${place.name} and press Remove this page.`,
      done: "Removed from this list",
    };
  }
  return {
    onlyHere: false,
    action: "Unpublish",
    line: "For good. Your artifact stays.",
    title: "Unpublish this page?",
    ask: "The address stops working for good. People who already opened it may have kept what they saw.",
    done: "Unpublished",
  };
}

/** Said for a page on a server from before pages had an end and a switch. */
export const OLD_HOST = "This host can't end or switch off a page. Unpublish works.";

export interface HostCan {
  copyLinks?: boolean;
  setPages: boolean;
  tell: boolean;
  /** An invite opens only for an account with the address it went to. */
  matchEmail: boolean;
}

/** What the server that holds a page can do with it. "" is this server, not set up as a place yet. */
export async function hostCan(client: Caller, hostId: string): Promise<HostCan> {
  if (!hostId) return { setPages: true, tell: true, matchEmail: true };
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

/** Gives a page a new address. Asked twice with the same old address, the server makes one new one. */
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
export function inForceLine(c: SentCopy, now: number = Date.now()): string {
  const yours = c.behind > 0 ? `You are at version\u00a0${c.version + c.behind}.` : "";
  return c.name ? [`“${c.name}”`, yours].filter(Boolean).join(" · ") : [pageStateLine(c, now), yours].filter(Boolean).join(" ");
}

/** What turning Keep up to date back on will send, including changes by other people. */
export function syncHint(copy: SentCopy, line: string): string {
  return copy.sync_paused ? `Paused. Others can edit. If you turn this on, what they write appears there too. ${line}` : line;
}
