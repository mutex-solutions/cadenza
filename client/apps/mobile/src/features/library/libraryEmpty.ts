import {
  sourceWords,
  isFiltering,
  sourceEmptyText,
  type FilterNames,
  type LibraryFilter,
  type LibraryRow,
  type SourceLibrary,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { ReceivedShare } from "./useShareRequests";

/** What an empty library says: one message, never "can't reach" and "nothing here" together. */
export interface EmptyMessage {
  title: string;
  body?: string;
  tone?: "offline";
}

/** The empty message: offline when no source can be reached, else the filter's "Nothing found." or "Nothing here yet." */
export function emptyMessage(libs: SourceLibrary[], filter: LibraryFilter, names: FilterNames): EmptyMessage {
  const signedIn = libs.filter((l) => l.signedIn);
  if (signedIn.length > 0 && signedIn.every((l) => !l.reachable)) {
    const list = libs.map((l) => l.source);
    const one = signedIn.length === 1 && signedIn[0] ? sourceWords(list, signedIn[0].source) : "your sources";
    return { title: `Can't reach ${one}.`, body: "Check your connection. The library updates as soon as it's back.", tone: "offline" };
  }
  if (filter.q.trim()) return { title: `Nothing matches “${filter.q.trim()}”.`, body: S.libraryLater.searchTip };
  if (isFiltering(filter)) return { title: `${sourceEmptyText(filter, names)}.`, body: S.libraryLater.emptyHint };
  return { title: "Nothing here yet.", body: "Agents add artifacts with cadenza post." };
}

/**
 * The sources to sign in to when you are signed out of every one, else none. While one of the configured sources has
 * not loaded, nobody can say that.
 */
export function signedOutOfAll(allLibs: SourceLibrary[], configured: number): SourceLibrary["source"][] {
  if (allLibs.length < configured || allLibs.some((l) => l.signedIn)) return [];
  return allLibs.map((l) => l.source);
}

/** The public pages to list: only where Shared with you is the one filter, and those a search or its source leaves. */
export function listedPages(pages: ReceivedShare[], filter: LibraryFilter): ReceivedShare[] {
  if (filter.who !== "shared" || filter.need || filter.star || filter.also.length || filter.where?.machine) return [];
  const words = filter.q.toLowerCase().split(/\s+/).filter(Boolean);
  return pages.filter(
    (p) => (!filter.where || filter.where.source === p.sourceId) && words.every((w) => (p.item.title ?? "").toLowerCase().includes(w)),
  );
}

/** The rows to list: a search or filter that matches nothing shows the empty message alone, not empty source
 * bands; a server too old for the filter keeps its band to say so. */
export function listedRows(rows: LibraryRow[], filter: LibraryFilter): LibraryRow[] {
  return isFiltering(filter) && !rows.some((r) => r.kind === "item" || r.kind === "newer") ? [] : rows;
}

/** Needs you is on and the last one was answered: said above the rows that stay as Done. Only when every source could tell. */
export function nothingNeedsYou(libs: readonly SourceLibrary[], filter: LibraryFilter): boolean {
  const live = libs.filter((l) => l.signedIn);
  return filter.need && live.length > 0 && live.every((l) => l.reachable && l.counts?.needs_you === 0);
}
