// Which library rows just arrived, for the "1 new artifact" pill on the web and the phone.
import type { LibraryItem } from "@cadenza/app-transport/api";

/** The ids in `items` that are newer than everything seen before. Older ids (the next page loading) are not arrivals. */
export function arrivals(seen: ReadonlySet<string>, newest: number, items: readonly Pick<LibraryItem, "id" | "updated_at">[]): string[] {
  return items.filter((it) => !seen.has(it.id) && it.updated_at > newest).map((it) => it.id);
}
