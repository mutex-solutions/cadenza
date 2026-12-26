import type { LibraryQuery } from "@cadenza/app-transport/api";

/** Who the artifact is from (Filter → Who). */
export type Who = "all" | "yours" | "agents" | "shared";
/** Filter → Also: public copy, agents can read beyond the level, approved by you, archived (only archived ones). */
export type Also = "public" | "readable" | "approved" | "archived";
/** Group by. */
export type GroupBy = "client" | "author" | "none";

/** The filter line and the search box. */
export interface LibraryFilters {
  q: string;
  need: boolean;
  star: boolean;
  who: Who;
  /** A machine id (Where), or "" for all. */
  machine: string;
  /** One agent session, set by clicking a session in a path; "" for all. */
  session: string;
  also: Also[];
}

export const NO_FILTERS: LibraryFilters = { q: "", need: false, star: false, who: "all", machine: "", session: "", also: [] };

export const WHO_OPTIONS: readonly { id: Who; label: string }[] = [
  { id: "all", label: "All" },
  { id: "yours", label: "Yours" },
  { id: "agents", label: "From agents" },
  { id: "shared", label: "Shared with you" },
];

export const ALSO_OPTIONS: readonly { id: Also; label: string; hint: string }[] = [
  { id: "public", label: "Public", hint: "Has a public copy" },
  { id: "readable", label: "Agents can read", hint: "Other agents or CLIs can read it" },
  { id: "approved", label: "Approved", hint: "You approved it" },
  { id: "archived", label: "Archived", hint: "What you or an agent archived" },
];

export const GROUP_OPTIONS: readonly { id: GroupBy; label: string; hint: string }[] = [
  { id: "client", label: "Client", hint: "Each CLI, phone and browser" },
  { id: "author", label: "Author", hint: "Yours, from agents, shared with you" },
  { id: "none", label: "None", hint: "One list, newest first" },
];

/** The letters of a search that are sent: more of them never fit the server's 1,024 bytes, and it looks for eight words only. */
const MAX_SEARCH = 256;

/** The letters of a search a box keeps; an emoji is one. */
export const clipSearch = (q: string): string => (q.length > MAX_SEARCH ? Array.from(q).slice(0, MAX_SEARCH).join("") : q);

/** A search as it is sent. */
export const cutSearch = (q: string): string => clipSearch(q).trim();

/** The server query for these filters; empty values are left out. */
export function toQuery(f: LibraryFilters, cursor?: string, limit?: number): LibraryQuery {
  const q: LibraryQuery = {};
  if (cursor) q.cursor = cursor;
  if (limit) q.limit = limit;
  const text = cutSearch(f.q);
  if (text) q.q = text;
  if (f.need) q.need = true;
  if (f.star) q.star = true;
  if (f.who !== "all") q.who = f.who;
  if (f.machine) q.machine = f.machine;
  if (f.session) q.session = f.session;
  if (f.also.length) q.also = [...f.also].sort().join(",");
  return q;
}

/** How many choices in the Filter menu are set (the number on the Filter button). */
export function menuFilterCount(f: LibraryFilters): number {
  return (f.who !== "all" ? 1 : 0) + (f.machine ? 1 : 0) + f.also.length;
}

/** True when anything narrows the list: search, a chip or the Filter menu. */
export function isFiltered(f: LibraryFilters): boolean {
  return f.q.trim() !== "" || f.need || f.star || !!f.session || menuFilterCount(f) > 0;
}

/** Whether the list shows boxes of five rows; a search, a filter and Group by None show every match. */
export function hasBoxes(f: LibraryFilters, by: GroupBy): boolean {
  return by !== "none" && !isFiltered(f);
}

/** Turns one Also choice on or off. */
export function toggleAlso(f: LibraryFilters, a: Also): LibraryFilters {
  return { ...f, also: f.also.includes(a) ? f.also.filter((x) => x !== a) : [...f.also, a] };
}
