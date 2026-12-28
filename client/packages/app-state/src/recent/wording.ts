// What library and Recently viewed rows say about openings and changes.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { isOriginal } from "../sharing/theirRow.ts";
import { versionOf } from "../library/rowkind.ts";
import { sharedKey, type RecentEntry } from "./recent.ts";

/** What the dot of something new says; of anything else it says that it was updated. */
export const NEW = "new";

/** What a screen reader hears for the library row's dot, or nothing when there is no dot. */
export function rowNewLabel(item: LibraryItem, entries: readonly RecentEntry[], source: string): string {
  if (item.status === "archived") return "";
  const shared = item.author === "shared" && !!item.shared_url;
  // The server doesn't track unread state for shared copies.
  if (!shared && item.unread !== true) return "";
  const items = [item];
  const opened = entries.find((e) => (e.kind !== "artifact" || e.source === source) && recentItem(e, items));
  if (opened && opened.openedAt < item.updated_at) return "updated since you opened it";
  // Unread doesn't tell us whether it was opened elsewhere or before local history was kept.
  if (shared && opened) return "";
  return versionOf(item) > 1 ? "updated" : NEW;
}

/** The loaded library row an entry stands for: the artifact on its source, or the shared row with its link. */
export function recentItem(e: RecentEntry, items: readonly LibraryItem[]): LibraryItem | undefined {
  if (e.kind === "artifact") return items.find((i) => i.id === e.id && (i.author !== "shared" || isOriginal(i)));
  return items.find((i) => i.author === "shared" && sharedKey(i) === e.url);
}
