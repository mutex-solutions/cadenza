// The starred rows a first page left out, so Starred at the top of the library is whole from the start.
import type { Client } from "@cadenza/app-transport";
import type { LibraryItem, LibraryPage, LibraryQuery } from "@cadenza/app-transport/api";
import { askLibrary } from "./askLibrary.ts";

/** The most rows the server sends at once. */
export const MAX_LIMIT = 200;

/** Whether the page lacks starred rows; a search and the starred filter have no Starred group. */
function lacksStarred(page: LibraryPage, query: LibraryQuery): boolean {
  if (!page.next || query.q || query.star) return false;
  return (page.counts?.starred ?? 0) > page.items.filter((i) => i.starred).length;
}

/** The starred rows this query matches, or none when the page already has them all. */
export async function starredBeyond(client: Client, query: LibraryQuery, page: LibraryPage): Promise<LibraryItem[]> {
  if (!lacksStarred(page, query)) return [];
  return (await askLibrary(client, { ...query, star: true, limit: MAX_LIMIT })).items;
}

/** The rows of Starred: those loaded, then the ones further down, each once. */
export function starredRows(items: LibraryItem[], beyond: LibraryItem[] = []): LibraryItem[] {
  const have = new Set(items.map((i) => i.id));
  return [...items, ...beyond.filter((i) => !have.has(i.id))].filter((i) => i.starred);
}
