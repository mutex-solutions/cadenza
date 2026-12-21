// What Recently viewed rows say; recent.ts has the list's rules.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { shortAgo } from "../library/wording.ts";
import { sharedKey, type RecentEntry, type RecentKind } from "./recent.ts";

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

/** The loaded library row an entry stands for: the artifact on its source, or the shared row with its link. */
export function recentItem(e: RecentEntry, items: readonly LibraryItem[]): LibraryItem | undefined {
  if (e.kind === "artifact") return items.find((i) => i.id === e.id && i.author !== "shared");
  return items.find((i) => i.author === "shared" && sharedKey(i) === e.url);
}
