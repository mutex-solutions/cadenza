import type { LibraryQuery } from "@cadenza/app-transport/api";

/** Who the artifact is from (Filter → Who). */
export type Who = "all" | "yours" | "agents" | "shared";
/** Filter → Access and Also: nobody else opens it, public page, agents can read beyond the level, approved by you, archived (only archived ones). */
export type Also = "only_you" | "public" | "readable" | "approved" | "archived";
/** Group by, as you choose it. */
export type Grouping = "date" | "client" | "author";
/** How the rows stand: "none" is one list, newest first, as by date while anything narrows the list. */
export type GroupBy = Grouping | "none";

/** The filter line and the search box. */
export interface LibraryFilters {
  q: string;
  need: boolean;
  star: boolean;
  who: Who;
  /** One agent's work ("codex"), in place of the other choices under Who; "" for none. */
  agent: string;
  /** A machine id (Where), or "" for all. */
  machine: string;
  /** One agent session, set by clicking a session in a path; "" for all. */
  session: string;
  also: Also[];
}

export const NO_FILTERS: LibraryFilters = { q: "", need: false, star: false, who: "all", agent: "", machine: "", session: "", also: [] };

export const GROUP_OPTIONS: readonly { id: Grouping; label: string; hint: string }[] = [
  { id: "date", label: "Date", hint: "Newest first, by day and month" },
  { id: "client", label: "Client", hint: "Each CLI, phone and browser" },
  { id: "author", label: "Author", hint: "Yours, from agents, shared with you" },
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
  if (f.agent) q.agent = f.agent;
  if (f.machine) q.machine = f.machine;
  if (f.session) q.session = f.session;
  if (f.also.length) q.also = [...f.also].sort().join(",");
  return q;
}

/** How many choices in the Filter menu are set (the number on the Filter button). */
export function menuFilterCount(f: LibraryFilters): number {
  return (f.who !== "all" || f.agent ? 1 : 0) + (f.machine ? 1 : 0) + f.also.length;
}

/** True when anything narrows the list: search, a chip or the Filter menu. */
export function isFiltered(f: LibraryFilters): boolean {
  return f.q.trim() !== "" || f.need || f.star || !!f.session || menuFilterCount(f) > 0;
}

/** Whether the list shows boxes of five rows; a search and a filter show every match. */
export function hasBoxes(f: LibraryFilters, by: GroupBy): boolean {
  return by !== "none" && !isFiltered(f);
}
