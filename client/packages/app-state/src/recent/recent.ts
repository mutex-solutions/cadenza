// Recently viewed: what this device opened (artifacts from any source, public and shared links), newest first,
// and whether something changed since you last opened it (the dot on a row).
import type { LibraryItem } from "@cadenza/app-transport/api";
import { parseLink } from "../links/pastedLink.ts";
import { rowKind } from "../library/rowkind.ts";
import { shortAgo } from "../library/wording.ts";

/** What was opened: an artifact in a source, a public page (/p/) or a copy shared with you (/s/). */
type RecentKind = "artifact" | "public" | "shared";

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

/** A public or shared link as an entry, from its address; null when it is not one. */
export function linkOpened(raw: string, title = ""): RecentOpen | null {
  const l = parseLink(raw);
  if (!l || l.kind === "artifact") return null;
  return { url: l.url, kind: l.kind, title, where: l.host };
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

/** An artifact's kind line for its entry ("Plan · version 2"), from its library row when loaded. */
export function openedWhat(row: LibraryItem | undefined): string {
  return row ? rowKind(row) : "";
}

const KIND_LABEL: Record<RecentKind, string> = { artifact: "Artifact", public: "Public link", shared: "Shared with you" };

/** The title a row shows; a link opened before its title was known says what it is. */
export function recentTitle(e: RecentEntry): string {
  return e.title || (e.kind === "artifact" ? "Untitled" : `${KIND_LABEL[e.kind]} on ${e.where}`);
}

/** The line under the title: "Public link · cadenza.example.com", "Plan · version 2 · Home". */
export function recentLine(e: RecentEntry): string {
  return [e.kind === "artifact" ? e.what || KIND_LABEL.artifact : KIND_LABEL[e.kind], e.where].filter(Boolean).join(" · ");
}

/** When it was last opened, as rows say it: "opened 3h ago", "opened just now", "opened Dec 3". */
export function recentWhen(e: RecentEntry, now: number): string {
  const ago = shortAgo(e.openedAt, now);
  if (ago === "now") return "opened just now";
  return /^\d+[mhd]$/.test(ago) ? `opened ${ago} ago` : `opened ${ago}`;
}

/** What a screen reader hears for an entry. */
export function recentLabel(e: RecentEntry, now: number, isNew: boolean): string {
  return [recentTitle(e), recentLine(e), recentWhen(e, now), isNew ? "changed since you opened it" : ""].filter(Boolean).join(", ");
}

/** Entries whose title or place holds the search text. */
export function recentMatching(list: readonly RecentEntry[], q: string): RecentEntry[] {
  const t = q.trim().toLowerCase();
  if (!t) return [...list];
  return list.filter((e) => recentTitle(e).toLowerCase().includes(t) || e.where.toLowerCase().includes(t));
}

/** The canonical address of a shared row's link, to find its entry. */
function sharedKey(item: Pick<LibraryItem, "shared_url">): string | undefined {
  return item.shared_url ? (parseLink(item.shared_url)?.url ?? item.shared_url) : undefined;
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

/** The loaded library row an entry stands for: the artifact on its source, or the shared row with its link. */
export function recentItem(e: RecentEntry, items: readonly LibraryItem[]): LibraryItem | undefined {
  if (e.kind === "artifact") return items.find((i) => i.id === e.id && i.author !== "shared");
  return items.find((i) => i.author === "shared" && sharedKey(i) === e.url);
}
