// What the Recently viewed list says about its entries. The web app loads it with that list, after its first screen.
import { sourceWords, type NamedSource } from "../sources/sourceWords.ts";
import { shortAgo } from "../library/wording.ts";
import type { RecentEntry, RecentKind } from "./recent.ts";

const KIND_LABEL: Record<RecentKind, string> = { artifact: "Artifact", public: "Public page", shared: "Shared with you" };

/** Resolve duplicate names at display time: a source may have moved since the artifact was opened. */
export function recentSource(e: RecentEntry, sources: readonly NamedSource[]): RecentEntry {
  if (e.kind !== "artifact") return e;
  const source = sources.find((s) => s.id === (e.source ?? ""));
  if (!source) return e;
  const where = sourceWords(sources, source);
  return where === source.name ? e : { ...e, where };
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
