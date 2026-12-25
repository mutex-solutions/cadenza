import {
  isFiltering,
  sourceEmptyText,
  type FilterNames,
  type LibraryFilter,
  type LibraryRow,
  type SourceLibrary,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";

/** What an empty library says: one message, never "can't reach" and "nothing here" together. */
export interface EmptyMessage {
  title: string;
  body?: string;
  tone?: "offline";
}

/** The empty message: offline when no source can be reached, else the filter's "Nothing …" or "Nothing here yet." */
export function emptyMessage(libs: SourceLibrary[], filter: LibraryFilter, names: FilterNames): EmptyMessage {
  const signedIn = libs.filter((l) => l.signedIn);
  if (signedIn.length > 0 && signedIn.every((l) => !l.reachable)) {
    const one = signedIn.length === 1 && signedIn[0] ? signedIn[0].source.name : "your sources";
    return { title: `Can't reach ${one}.`, body: "Check your connection. The library updates as soon as it's back.", tone: "offline" };
  }
  if (filter.q.trim()) return { title: `Nothing matches “${filter.q.trim()}”.`, body: S.library.searchLooksAt };
  if (isFiltering(filter)) return { title: `${sourceEmptyText(filter, names)}.`, body: "Remove a filter above, or clear them all." };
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

/** The rows to list: a search or filter that matches nothing shows the empty message alone, not empty source bands. */
export function listedRows(rows: LibraryRow[], filter: LibraryFilter): LibraryRow[] {
  return isFiltering(filter) && !rows.some((r) => r.kind === "item") ? [] : rows;
}

/** Needs you is on and the last one was answered: said above the rows that stay as Done. Only when every source could tell. */
export function nothingNeedsYou(libs: readonly SourceLibrary[], filter: LibraryFilter): boolean {
  const live = libs.filter((l) => l.signedIn);
  return filter.need && live.length > 0 && live.every((l) => l.reachable && l.counts?.needs_you === 0);
}
