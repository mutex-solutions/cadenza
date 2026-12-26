// What library and Recently viewed rows say about openings and changes.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { shortAgo } from "../library/wording.ts";
import { sharedKey, type RecentEntry, type RecentKind } from "./recent.ts";

const KIND_LABEL: Record<RecentKind, string> = { artifact: "Artifact", public: "Public page", shared: "Shared with you" };
const CHANGED_SINCE_OPENED = "changed since you opened it";
const NEW_ACTIVITY = "new activity";

/** What a screen reader hears for the library row's dot, or nothing when there is no dot. */
export function rowNewLabel(item: LibraryItem, entries: readonly RecentEntry[], source: string): string {
  if (item.status === "archived") return "";
  const shared = item.author === "shared" && !!item.shared_url;
  // The server doesn't track unread state for shared copies.
  if (!shared && item.unread !== true) return "";
  const items = [item];
  const opened = entries.find((e) => (e.kind !== "artifact" || e.source === source) && recentItem(e, items));
  if (opened && opened.openedAt < item.updated_at) return CHANGED_SINCE_OPENED;
  // Unread doesn't tell us whether it was opened elsewhere or before local history was kept.
  return shared && opened ? "" : NEW_ACTIVITY;
}

/** The title a row shows; a link opened before its title was known says what it is. */
export function recentTitle(e: RecentEntry): string {
  return e.title || (e.kind === "artifact" ? "Untitled" : `${KIND_LABEL[e.kind]} on ${e.where}`);
}

/** The line under the title: "Public page · cadenza.example.com", "Plan · version 2 · Home". */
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
export function recentLabel(e: RecentEntry, now: number, newLabel: string): string {
  return [recentTitle(e), recentLine(e), recentWhen(e, now), newLabel].filter(Boolean).join(", ");
}

/** Entries whose title or place holds the search text. */
export function recentMatching(list: readonly RecentEntry[], q: string): RecentEntry[] {
  const t = q.trim().toLowerCase();
  if (!t) return [...list];
  return list.filter((e) => recentTitle(e).toLowerCase().includes(t) || e.where.toLowerCase().includes(t));
}

/** The loaded library row an entry stands for: the artifact on its source, or the shared row with its link. */
export function recentItem(e: RecentEntry, items: readonly LibraryItem[]): LibraryItem | undefined {
  if (e.kind === "artifact") return items.find((i) => i.id === e.id && i.author !== "shared");
  return items.find((i) => i.author === "shared" && sharedKey(i) === e.url);
}
