// What a screen that opened something notes for Recently viewed. Apart from recent.ts, which the library's rows need.
import { type RecentOpen } from "./recent.ts";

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
