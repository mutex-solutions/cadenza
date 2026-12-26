import type { LibraryItem } from "@cadenza/app-transport/api";

/** What a screen reader hears when artifacts start to need you: the newest one's title and how many more. */
export function needsYouNews(started: LibraryItem[]): string {
  const [first, ...more] = [...started].sort((a, b) => b.updated_at - a.updated_at);
  if (!first) return "";
  return more.length ? `New: ${first.title} and ${more.length} more need you` : `New: ${first.title} needs you`;
}
