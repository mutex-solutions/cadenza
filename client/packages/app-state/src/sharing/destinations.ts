/** Where a share link can live, named the way people say it: this source, Cadenza Hosted, or another connected source. */
import type { PostView, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { HOSTED_LINK_HOST, isHostedAddress as isHosted, sourceId } from "../sources/address.ts";
import { sharedPagesLine } from "../artifact/pages.ts";
import { isQuestion } from "./questions.ts";
import { behindLabel, copyStateLabel, goneAsk } from "./wording.ts";

const HOSTED_NAME = "Cadenza Hosted";

/** The private link's place, as the device remembers it. */
const PRIVATE_DEST = "private";

/** The source the Share sheet is open on. */
export interface ShareSource {
  /** What the app calls it ("Home"). */
  name: string;
  url: string;
  /** local or public, once known. */
  mode?: string;
  /** The operator turned Cadenza Hosted off: never offer it. */
  hostedOff?: boolean;
}

/** What a copy's card says under its name, and the words its controls need. */
export interface CopyWords {
  /** "version 2 · 1 version behind", "version 3 · up to date", "version 3 · taken down". */
  status: string;
  /** Which copy a control means, after "the copy": "on Cadenza Hosted", "sent to @bao". */
  where: string;
  /** The question before it is removed. */
  removeAsk: string;
  /** Its source is not connected any more: the copy can't be updated from here, only removed. */
  disconnected?: boolean;
  /** Its source never confirmed it: share it again (shareAgain) or remove it, nothing else. */
  unconfirmed?: boolean;
}

/** The artifact's own address, on both tabs of the new Share. */
export const ownLink = (here: ShareSource): { title: string; line: string } => ({
  title: "Link for people with access",
  line: `For people who already have access on ${serverName(here.name, here.url)}.`,
});

/** What a row that holds a link carries besides its words. */
interface Dest {
  /** What the device remembers the place by: "private", or the address a public link lives at. */
  dest: string;
  /** Share starts on this row: the place used last on this device, else the first place a public link can be made. */
  start?: boolean;
  /** The place used last on this device. */
  last?: boolean;
}

/** One row of "Where should the link live?", top to bottom. */
export type ShareRow =
  /** The artifact's own address on this source: no copy is made. */
  | ({ kind: "private"; title: string; address: string; line: string } & Dest)
  /** A place a public link can be made; hostId "" is this source itself, not set up yet. */
  | ({ kind: "create"; hostId: string; title: string; name: string; address: string; line: string } & Dest)
  /** A public link that exists. */
  | ({ kind: "link"; copy: SentCopy; title: string; name: string; address: string; line: string } & Dest & CopyWords)
  /** A source to connect by code: Cadenza Hosted, or one whose address you type. lead says why, when nothing is public yet. */
  | { kind: "connect"; hosted: boolean; lead?: string; title: string; address: string; line: string };

/** The address people see: host and port, no scheme. */
/** "cadenza.acme.com": a place by its address, for one without a name. */
export function addressOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

function sameServer(host: Pick<ShareHost, "url" | "here">, url: string): boolean {
  return host.here || sourceId(host.url) === sourceId(url);
}

/** A server's name for sharing: Cadenza Hosted by its address, whatever it was called before. */
function serverName(name: string, url: string): string {
  return isHosted(url) ? HOSTED_NAME : name;
}

/** A share host's name: this source by its own name, Cadenza Hosted by its address, never "This server". */
function hostName(h: Pick<ShareHost, "name" | "url" | "here">, here: ShareSource): string {
  if (sameServer(h, here.url)) return serverName(here.name, here.url);
  return serverName(h.name === "This server" || !h.name ? addressOf(h.url) : h.name, h.url);
}

/** The server a public copy is on, also one that is not connected any more: then it can't be asked to change the copy. */
export function copyPlace(
  c: SentCopy,
  here: ShareSource,
  hosts: readonly ShareHost[],
): { name: string; url: string; address: string; disconnected: boolean; here: boolean } {
  const h = hosts.find((x) => x.id === c.host_id);
  const url = h?.url ?? c.link ?? "";
  const name = hostName(h ?? { name: c.host ?? "", url }, here) || "another source";
  return { name, url, address: addressOf(url), disconnected: !h || !!h.disconnected, here: sameServer(h ?? { url }, here.url) };
}

/** Whether a place is this server itself; "" is this server, not set up as a place yet. */
export function isHere(hostId: string, here: ShareSource, hosts: readonly ShareHost[]): boolean {
  return !hostId || hosts.some((h) => h.id === hostId && sameServer(h, here.url));
}

const ANYONE = "Anyone with the link can view it without signing in.";

function place(name: string, address: string): string {
  return address && address !== name ? `${name} (${address})` : name;
}

/** The source never answered when the copy was sent: it may be there or not. */
const UNCONFIRMED = "not confirmed";
const UNCONFIRMED_ASK = `${UNCONFIRMED}: try again or remove it`;

function unconfirmed(c: SentCopy): boolean {
  return c.state === "unconfirmed";
}

function livePublic(c: SentCopy): boolean {
  return c.audience === "public" && c.state !== "removed";
}

/** An admin took the copy down after a report: nobody can open it until they restore it. */
function takenDown(c: SentCopy): boolean {
  return c.state === "taken_down";
}

/** "version 2 · 1 version behind" or "version 3 · up to date", then the agent that sent it. The switch says whether it is kept so. */
function copyStatus(c: SentCopy, disconnected: boolean): string {
  if (takenDown(c)) return `version ${c.version} · taken down`;
  if (unconfirmed(c) && !disconnected) return `version ${c.version} · ${UNCONFIRMED_ASK}`;
  if (unconfirmed(c)) return `version ${c.version} · ${UNCONFIRMED} · source disconnected`;
  if (disconnected) return `version ${c.version} · source disconnected`;
  const parts = [`version ${c.version}`, behindLabel(c) || "up to date"];
  if (c.sent_by) parts.push(`sent by ${c.sent_by}`);
  return parts.join(" · ");
}

function linkRow(copy: SentCopy, name: string, address: string, disconnected = false): ShareRow & { kind: "link" } {
  return {
    kind: "link",
    copy,
    title: `Published on ${name}`,
    name,
    address,
    dest: address,
    line: takenDown(copy)
      ? `An admin took this page down after a report, so no one can open it. Open the link to see why and to send a counter-notice.`
      : unconfirmed(copy)
        ? `${name} didn't respond when this was published, so the page may or may not be there.${disconnected ? "" : " Try again to finish it, or unpublish it."}`
        : `A public page is on ${place(name, address)}. ${ANYONE}`,
    status: copyStatus(copy, disconnected),
    ...(unconfirmed(copy) ? { unconfirmed: true } : {}),
    ...(disconnected ? { disconnected } : {}),
    where: `on ${name}`,
    removeAsk: `Unpublish this from ${name}? The link stops working. People who opened it may have saved it.`,
  };
}

/** Marks the row Share starts on: the place used last, else the first place a public link can be made, else the private link. */
function markStart(rows: ShareRow[], lastUsed?: string): ShareRow[] {
  const holds = (r: ShareRow): r is Exclude<ShareRow, { kind: "connect" }> => r.kind !== "connect";
  const last = lastUsed ? rows.filter(holds).find((r) => r.dest === lastUsed) : undefined;
  const start = last ?? rows.find((r) => r.kind === "create") ?? rows[0];
  return rows.map((r) => (r === start ? { ...r, start: true, ...(r === last ? { last: true } : {}) } : r));
}

/**
 * The rows of "Where should the link live?": the private link on this source, then each place a public link can
 * live (the link itself once it exists), then the sources you could connect. lastUsed is the place used last on
 * this device (a row's dest).
 */
export function shareRows(here: ShareSource, hosts: readonly ShareHost[], copies: readonly SentCopy[], lastUsed?: string): ShareRow[] {
  const hereName = serverName(here.name, here.url);
  const hereAddress = addressOf(here.url);
  const rows: ShareRow[] = [
    {
      kind: "private",
      title: `Link on ${hereName}`,
      address: hereAddress,
      dest: PRIVATE_DEST,
      line: `Only you can open it, signed in to ${hereName}. No copy is made.`,
    },
  ];
  const links = copies.filter(livePublic);
  const shown = new Set<string>();
  const add = (hostId: string, name: string, address: string) => {
    const mine = hostId ? links.filter((c) => c.host_id === hostId) : [];
    for (const c of mine) {
      shown.add(c.id);
      rows.push(linkRow(c, name, address));
    }
    if (mine.length === 0) {
      const line = `A public page goes on ${place(name, address)}. ${ANYONE}`;
      rows.push({ kind: "create", hostId, title: `Publish on ${name}`, name, address, dest: address, line });
    }
  };
  const publishing = hosts.filter((h) => h.publishes && !h.disconnected);
  // On a Public source, links can live on the source itself: first, before any connected one.
  const hereHost = publishing.find((h) => sameServer(h, here.url));
  if (here.mode === "public") add(hereHost?.id ?? "", hereName, hereHost ? addressOf(hereHost.url) : hereAddress);
  for (const h of publishing) {
    if (sameServer(h, here.url)) continue;
    add(h.id, hostName(h, here), addressOf(h.url));
  }
  // Links on a source that no longer takes new ones, or that disconnected this one, still show: they can be copied and removed.
  for (const c of links) {
    if (shown.has(c.id)) continue;
    const h = hosts.find((x) => x.id === c.host_id);
    if (here.mode === "local" && h && sameServer(h, here.url)) continue;
    const { name, url, address, disconnected } = copyPlace(c, here, hosts);
    const row = linkRow(c, name, address, disconnected);
    // A source that is not connected can't be asked to take the page down, unless the page is on this source.
    if (row.disconnected && sourceId(url) !== sourceId(here.url)) row.removeAsk = goneAsk(name);
    rows.push(row);
  }
  const none = rows.length === 1;
  const lead = "Publish";
  const offerHosted = !here.hostedOff && !isHosted(here.url) && !hosts.some((h) => isHosted(h.url) && !h.disconnected);
  if (offerHosted) {
    rows.push({
      kind: "connect",
      hosted: true,
      lead: none ? lead : undefined,
      title: `Connect ${HOSTED_NAME}`,
      address: HOSTED_LINK_HOST,
      line: none ? `${hereName} is private. Publish on ${HOSTED_NAME}.` : `You can also publish on ${HOSTED_NAME}.`,
    });
  }
  rows.push({
    kind: "connect",
    hosted: false,
    lead: none && !offerHosted ? lead : undefined,
    title: none && !offerHosted ? "Connect a source" : "Connect another source",
    address: "",
    line:
      none && !offerHosted
        ? `${hereName} is private. Publish on a Public source, like your company's.`
        : "A Public source, like your company's. You confirm a code on it.",
  });
  return markStart(rows, lastUsed);
}

/** Whether a new public copy follows new versions: the saved choice, but never for an older version. */
export function newCopySync(wanted: boolean, version?: number, latest?: number): boolean {
  return wanted && !(version !== undefined && latest !== undefined && version < latest);
}

/**
 * Where Send a copy can go: this source, then each one still connected. A Local source has no handles to send
 * by, so with a connected source it is left out.
 * @internal
 */
export function sendVia(here: ShareSource, hosts: readonly ShareHost[]): { value: string; label: string }[] {
  const others = hosts.filter((h) => !h.disconnected && !sameServer(h, here.url)).map((h) => ({ value: h.id, label: hostName(h, here) }));
  if (here.mode === "local" && others.length > 0) return others;
  return [{ value: "", label: serverName(here.name, here.url) }, ...others];
}

/** A Local server with no other server connected: whoever is typed into Send a copy can't be reached. */
export function nobodyToSend(here: ShareSource, hosts: readonly ShareHost[]): boolean {
  return here.mode === "local" && sendVia(here, hosts).every((v) => !v.value);
}

/** Said instead of taking another server for the one that was chosen. */
export const HOST_GONE = "The server you chose is not connected any more. Choose another one.";

/** What Via was set to so far. */
export interface Via {
  /** The server picked by hand; "" is this one. */
  chosen?: string;
  /** The server Via began on. It stands as a choice does, for as long as nobody chose. */
  first?: string;
  /** Only a new choice clears a disappearance. */
  gone?: boolean;
}

/**
 * What Via shows now, starting on the first one, and whether to show the picker: not for this source alone. The server
 * it began on or that was chosen stays the one when it is gone, so nothing goes another way unasked. Keep `next` by identity:
 * a batch belongs to this choice, not a later choice of the same server.
 */
export function viaChoice(here: ShareSource, hosts: readonly ShareHost[], was: Via) {
  const options = sendVia(here, hosts);
  // A Local server is only what stands there while no other is connected: nothing can be sent by it.
  const first = was.first ?? (here.mode && !nobodyToSend(here, hosts) ? options[0]?.value : undefined);
  const hostId = was.chosen ?? first ?? options[0]?.value ?? "";
  const now = options.find((v) => v.value === hostId);
  const gone = was.gone || !now;
  const next = first !== was.first || (gone && !was.gone) ? { ...was, first, gone } : was;
  return {
    options,
    hostId,
    name: now?.label ?? here.name,
    pick: options.length > 1 || hostId !== "" || !!was.gone,
    gone,
    next,
    first,
  };
}

/** A copy sent to a person: who, then its state, version and the source it went through. */
export function personCopy(c: SentCopy, here: ShareSource, hosts: readonly ShareHost[]): CopyWords & { title: string } {
  const h = hosts.find((x) => x.id === c.host_id);
  const via = h ? hostName(h, here) : c.host && c.host !== "This server" ? c.host : "";
  // The row is already titled with the person: a request needs no second "to …".
  const state = takenDown(c) ? "Taken down by an admin after a report, so they can't open it" : copyStateLabel(c);
  const disconnected = !!c.host_id && (!h || !!h.disconnected);
  const waiting = disconnected ? UNCONFIRMED : UNCONFIRMED_ASK;
  const link = c.audience === "link";
  const parts = [unconfirmed(c) ? waiting : link && !takenDown(c) ? "" : state, `version ${c.version}`];
  if (disconnected) parts.push("source disconnected");
  else if (c.behind > 0) parts.push(behindLabel(c));
  if (via) parts.push(`via ${via}`);
  if (c.sent_by) parts.push(`sent by ${c.sent_by}`);
  const title = link ? "Copy link" : c.to || "A person";
  return {
    title,
    status: parts.filter(Boolean).join(" · "),
    where: link ? "shared by link" : `sent to ${title}`,
    removeAsk: link
      ? "Take back this copy? The link stops working and everyone loses access."
      : `Take the copy back from ${title}? They may have seen it already.`,
    ...(unconfirmed(c) ? { unconfirmed: true } : {}),
    ...(disconnected ? { disconnected } : {}),
  };
}

/** A link can exist before anyone received the copy. */
export function copiesTitle(copies: readonly SentCopy[]): string {
  const live = personCopies(copies);
  if (!live.some((c) => c.audience === "link")) return "Copies sent";
  return live.every((c) => c.audience === "link") ? "Copy links" : "Copies and links";
}

/** The copies sent to people or shared by link that still stand. */
export function personCopies(copies: readonly SentCopy[]): SentCopy[] {
  return copies.filter((c) => c.audience !== "public" && c.state !== "removed");
}

/**
 * What Share freezes: the version on screen, or the latest work when a question is on screen; the latest version that
 * isn't a question; and what to say about the pages of the version it freezes.
 */
export function shareVersions(
  posts: readonly Pick<PostView, "question_only" | "attachments" | "seq">[],
  onScreen?: Pick<PostView, "question_only" | "attachments" | "seq">,
): { version?: number; latest?: number; note?: string } {
  const work = posts.filter((p) => !isQuestion(p));
  if (work.length === 0) return {};
  const latest = work.reduce((a, b) => (b.seq > a.seq ? b : a));
  const shared = onScreen && !isQuestion(onScreen) ? onScreen : latest;
  const note = sharedPagesLine(shared);
  return { version: shared.seq, latest: latest.seq, ...(note ? { note } : {}) };
}
