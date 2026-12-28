// The boxes of the library: one agent session, or one other group. Each shows its five newest rows, then more in place.
import type { LibraryItem, LibraryQuery } from "@cadenza/app-transport/api";
import type { GroupBy } from "./filters.ts";

/** How many rows a box shows, and how many each "Show 5 more" adds. */
export const BOX_ROWS = 5;

export function groupKey(it: LibraryItem, by: GroupBy): string {
  // By date a row's place is its view's to say (spots.ts): here all of them are one list.
  if (by === "date") return "";
  return by === "author" ? it.groups.author : it.groups.client;
}

/** The box a row sits in: "s:<session>" for agent work by client, else its group's key. */
export function boxKey(it: LibraryItem, by: GroupBy): string {
  const key = groupKey(it, by);
  return key.startsWith("m:") && it.session_id ? `s:${it.session_id}` : key;
}

/** The key of a CLI's "Older sessions" line. */
export function olderKey(group: string): string {
  return `old:${group}`;
}

/** The server query that lists a box alone (and maybe rows beside it). */
export function boxQuery(key: string): LibraryQuery {
  if (key.startsWith("s:")) return { session: key.slice(2) };
  return { who: key === "agents" || key === "shared" ? key : "yours" };
}
