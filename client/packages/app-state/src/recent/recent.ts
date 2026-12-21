// Recently viewed: what this device opened (artifacts from any source, public and shared links), newest first,
// and whether something changed since you last opened it (the dot on a row). What rows say is in wording.ts, apart,
// so the library's first screen loads only this.
import type { LibraryItem } from "@cadenza/app-transport/api";

/** What was opened: an artifact in a source, a public page (/p/) or a copy shared with you (/s/). */
export type RecentKind = "artifact" | "public" | "shared";

/** One thing you opened on this device. */
export interface RecentEntry {
  /** Its canonical web address (https://host/a/<id>, /p/<slug>, /s/<slug>); one entry per address. */
  url: string;
  kind: RecentKind;
  title: string;
  /** The source's name, or the link's host. */
  where: string;
  /** For an artifact: the source it is on ("" is the web app's own server) and its id. */
  source?: string;
  id?: string;
  /** What it is, e.g. "Plan · version 2"; empty for links. */
  what?: string;
  openedAt: number;
}

/** What an app says when something is opened; the time is added by the store. */
export type RecentOpen = Omit<RecentEntry, "openedAt">;

/** Where a device keeps the list (localStorage in a browser, the secure store on a phone). */
export const RECENT_KEY = "cadenza.recent";

/**
 * How many entries a device keeps; older ones fall off.
 * @internal Exported for its tests.
 */
export const RECENT_LIMIT = 50;

const KINDS: readonly RecentKind[] = ["artifact", "public", "shared"];

/** Puts an opened thing first, replacing an older entry for the same address. */
export function rememberOpened(list: readonly RecentEntry[], e: RecentEntry, limit = RECENT_LIMIT): RecentEntry[] {
  const old = list.find((x) => x.url === e.url);
  // A link opened without its title keeps the title it had.
  const title = e.title || old?.title || "";
  return [{ ...old, ...e, title }, ...list.filter((x) => x.url !== e.url)].slice(0, limit);
}

/** Leaves one entry out. */
export function forgetRecent(list: readonly RecentEntry[], url: string): RecentEntry[] {
  return list.filter((x) => x.url !== url);
}

function str(v: unknown): string | undefined {
  return typeof v === "string" ? v : undefined;
}

/** Reads the saved list; anything unreadable is dropped, never thrown. */
export function parseRecent(raw: string | null | undefined): RecentEntry[] {
  if (!raw) return [];
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(data)) return [];
  const out: RecentEntry[] = [];
  for (const x of data as Record<string, unknown>[]) {
    const url = str(x?.url);
    const kind = KINDS.find((k) => k === x?.kind);
    if (!url || !kind || typeof x.openedAt !== "number") continue;
    const e: RecentEntry = { url, kind, title: str(x.title) ?? "", where: str(x.where) ?? "", openedAt: x.openedAt };
    const source = str(x.source);
    const id = str(x.id);
    const what = str(x.what);
    if (source !== undefined) e.source = source;
    if (id) e.id = id;
    if (what) e.what = what;
    if (!out.some((o) => o.url === url)) out.push(e);
  }
  return out.sort((a, b) => b.openedAt - a.openedAt).slice(0, RECENT_LIMIT);
}

export function serializeRecent(list: readonly RecentEntry[]): string {
  return JSON.stringify(list);
}

/**
 * A /p/ or /s/ link in its canonical form (lower-case host, no query or trailing slash), also from inside
 * cadenza://open?url=; null for anything else. Kept apart from parseLink so the library's first screen stays small.
 */
function canonicalLink(raw: string): { url: string; kind: "public" | "shared"; host: string } | null {
  let text = raw.trim();
  if (text.startsWith("cadenza://open?")) text = new URLSearchParams(text.slice("cadenza://open?".length)).get("url") ?? "";
  let u: URL;
  try {
    u = new URL(text.includes("://") ? text : `https://${text}`);
  } catch {
    return null;
  }
  const m = /^\/([ps])\/([A-Za-z0-9_-]{1,128})\/?$/.exec(u.pathname);
  if (!m?.[2] || (u.protocol !== "https:" && u.protocol !== "http:") || u.username || u.password) return null;
  const host = u.host.toLowerCase();
  return { url: `${u.protocol}//${host}/${m[1]}/${m[2]}`, kind: m[1] === "p" ? "public" : "shared", host };
}

/** A public or shared link as an entry, from its address; null when it is not one. */
export function linkOpened(raw: string, title = ""): RecentOpen | null {
  const l = canonicalLink(raw);
  return l ? { url: l.url, kind: l.kind, title, where: l.host } : null;
}

/**
 * The canonical address of an artifact on a source at origin.
 * @internal Exported for its tests.
 */
export function artifactUrl(origin: string, id: string): string {
  return `${origin.replace(/\/+$/, "")}/a/${encodeURIComponent(id)}`;
}

/** An opened artifact as an entry, on the source with this id and address. */
export function artifactOpened(a: { source: string; origin: string; where: string; id: string; title: string; what?: string }): RecentOpen {
  const e: RecentOpen = { url: artifactUrl(a.origin, a.id), kind: "artifact", title: a.title, where: a.where, source: a.source, id: a.id };
  return a.what ? { ...e, what: a.what } : e;
}

/** The canonical address of a shared row's link, to find its entry. */
export function sharedKey(item: Pick<LibraryItem, "shared_url">): string | undefined {
  return item.shared_url ? (canonicalLink(item.shared_url)?.url ?? item.shared_url) : undefined;
}

/**
 * Whether a library row shows the dot: changed since you last opened it. For your artifacts that is the server's
 * unread (your own changes never count, and opening it on any device clears it). A copy shared with you is never
 * unread on the server, so it counts as new until this device opened it after its last change.
 */
export function rowIsNew(item: LibraryItem, recent: readonly RecentEntry[]): boolean {
  if (item.status === "archived") return false;
  const key = item.author === "shared" ? sharedKey(item) : undefined;
  if (key) {
    const seen = recent.find((e) => e.url === key);
    return !seen || item.updated_at > seen.openedAt;
  }
  return item.unread === true;
}
