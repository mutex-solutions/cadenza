// The filter line across several sources, where each source gets its own query; filters.ts has the one-source rules.
import type { LibraryQuery } from "@cadenza/app-transport/api";
import { cutSearch, type Also, type Who } from "./filters.ts";
import { alsoOn, chooseWho, isAlso, toggleAlso, WHO_OPTIONS } from "./filterOptions.ts";
import { nothingFound } from "./filterWords.ts";
import { agentLabel } from "../format.ts";

/** A source, or one machine on it. */
export type Where = { source: string; machine?: string };
/** Everything the filter line and search box hold. */
export interface LibraryFilter {
  q: string;
  need: boolean;
  star: boolean;
  who: Who;
  /** One agent's work, in place of the other choices under Who; "" for none. */
  agent: string;
  where: Where | null;
  also: Also[];
}

/** Names of sources and machines, for labels. */
export interface FilterNames {
  source(id: string): string;
  machine(sourceId: string, machineId: string): string;
}

/** One active filter shown in the result line, with × to remove it. */
export interface SourceFilterTag {
  key: string;
  label: string;
}

/** Nothing filtered. */
export const EMPTY_FILTER: LibraryFilter = { q: "", need: false, star: false, who: "all", agent: "", where: null, also: [] };

/** The number on Filter ▾: Who, Where and each Also that is set. */
export function filterCount(f: LibraryFilter): number {
  return (f.who !== "all" || f.agent ? 1 : 0) + (f.where ? 1 : 0) + f.also.length;
}

/** True when the list shows less than everything. */
export function isFiltering(f: LibraryFilter): boolean {
  return f.q.trim() !== "" || f.need || f.star || filterCount(f) > 0;
}

/** The server query for one source, or null when Where leaves that source out. */
export function toLibraryQuery(f: LibraryFilter, sourceId: string): LibraryQuery | null {
  if (f.where && f.where.source !== sourceId) return null;
  const q: LibraryQuery = {};
  const text = cutSearch(f.q);
  if (text) q.q = text;
  if (f.need) q.need = true;
  if (f.star) q.star = true;
  if (f.who !== "all") q.who = f.who;
  if (f.agent) q.agent = f.agent;
  if (f.where?.machine) q.machine = f.where.machine;
  if (f.also.length) q.also = f.also.join(",");
  return q;
}

function parseWhere(value: string): Where | null {
  if (value.startsWith("src:")) return { source: value.slice(4) };
  // A source id is a host and may carry a port ("10.0.2.2:18480"); a machine id never has a colon.
  const m = /^m:(.+):([^:]+)$/.exec(value);
  if (m?.[1] && m[2]) return { source: m[1], machine: m[2] };
  return null;
}

/** Applies a choice in the Filter sheet. Where values: "all", "src:<source>", "m:<source>:<machine>". */
export function pick(f: LibraryFilter, key: "who" | "agent" | "where" | "also", value: string): LibraryFilter {
  if (key === "who") {
    const who = WHO_OPTIONS.find((o) => o.id === value)?.id ?? "all";
    // Yours has no machine: keep the source, drop the machine.
    const where = who === "yours" && f.where?.machine ? { source: f.where.source } : f.where;
    return { ...chooseWho(f, who), where };
  }
  if (key === "agent") return chooseWho(f, "all", value);
  if (key === "where") return { ...f, where: parseWhere(value) };
  return isAlso(value) ? toggleAlso(f, value) : f;
}

function whereLabel(w: Where, names: FilterNames): string {
  return w.machine ? names.machine(w.source, w.machine) : names.source(w.source);
}

/** The active filters, in the order the result line shows them. */
export function sourceFilterTags(f: LibraryFilter, names: FilterNames): SourceFilterTag[] {
  const tags: SourceFilterTag[] = [];
  if (f.star) tags.push({ key: "star", label: "Starred" });
  if (f.need) tags.push({ key: "need", label: "Needs you" });
  if (f.who !== "all") tags.push({ key: "who", label: WHO_OPTIONS.find((o) => o.id === f.who)?.label ?? f.who });
  if (f.agent) tags.push({ key: "who", label: agentLabel(f.agent) });
  if (f.where) tags.push({ key: "where", label: whereLabel(f.where, names) });
  for (const o of alsoOn(f)) tags.push({ key: `also:${o.id}`, label: o.label });
  return tags;
}

/** Clears the filter behind a tag's ×. */
export function removeSourceTag(f: LibraryFilter, key: string): LibraryFilter {
  switch (key) {
    case "star":
      return { ...f, star: false };
    case "need":
      return { ...f, need: false };
    case "who":
      return { ...f, who: "all", agent: "" };
    case "where":
      return { ...f, where: null };
    default:
      return key.startsWith("also:") ? { ...f, also: f.also.filter((a) => `also:${a}` !== key) } : f;
  }
}

/** What is shown while filtering: "2 of 12", or `3 of 12 match “check”`. */
export function resultLine(f: LibraryFilter, shown: number, total: number): string | null {
  if (!isFiltering(f)) return null;
  const q = f.q.trim();
  return q ? `${shown} of ${total} match “${q}”` : `${shown} of ${total}`;
}

/** What an empty library says while a filter is on: it names one agent alone or one place alone. */
export const sourceEmptyText = (f: LibraryFilter, names: FilterNames): string =>
  nothingFound(sourceFilterTags(f, names), !!f.agent || !!f.where);
