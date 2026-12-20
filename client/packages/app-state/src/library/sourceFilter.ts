// The filter line across several sources (R91, plan §5.1), as the phone app
// shows it: Where picks a source or one machine on it, and each source gets
// its own server query. The single-source rules are in filters.ts.
import type { LibraryQuery } from "@cadenza/app-transport/api";
import { ALSO_OPTIONS, WHO_OPTIONS, type Also, type Who } from "./filters.ts";

/** A source, or one machine on it. */
export type Where = { source: string; machine?: string };
/** Everything the filter line and search box hold. */
export interface LibraryFilter {
  q: string;
  need: boolean;
  star: boolean;
  who: Who;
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
export const EMPTY_FILTER: LibraryFilter = { q: "", need: false, star: false, who: "all", where: null, also: [] };

const WHO_EMPTY: Record<Who, string> = { all: "", yours: "of yours", agents: "from agents", shared: "shared with you" };
const ALSO_EMPTY: Record<Also, string> = {
  public: "public",
  readable: "readable by other agents",
  approved: "approved",
  archived: "archived",
};

/** filterCount is the number on Filter ▾: Who, Where and each Also that is set. */
export function filterCount(f: LibraryFilter): number {
  return (f.who !== "all" ? 1 : 0) + (f.where ? 1 : 0) + f.also.length;
}

/** isFiltering is true when the list shows less than everything. */
export function isFiltering(f: LibraryFilter): boolean {
  return f.q.trim() !== "" || f.need || f.star || filterCount(f) > 0;
}

/** toLibraryQuery is the server query for one source, or null when Where leaves that source out. */
export function toLibraryQuery(f: LibraryFilter, sourceId: string): LibraryQuery | null {
  if (f.where && f.where.source !== sourceId) return null;
  const q: LibraryQuery = {};
  const text = f.q.trim();
  if (text) q.q = text;
  if (f.need) q.need = true;
  if (f.star) q.star = true;
  if (f.who !== "all") q.who = f.who;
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

/** pick applies a choice in the Filter sheet. Where values: "all", "src:<source>", "m:<source>:<machine>". */
export function pick(f: LibraryFilter, key: "who" | "where" | "also", value: string): LibraryFilter {
  if (key === "who") {
    const who = WHO_OPTIONS.find((o) => o.id === value)?.id ?? "all";
    // Yours has no machine: keep the source, drop the machine.
    const where = who === "yours" && f.where?.machine ? { source: f.where.source } : f.where;
    return { ...f, who, where };
  }
  if (key === "where") return { ...f, where: parseWhere(value) };
  const also = ALSO_OPTIONS.find((o) => o.id === value)?.id;
  if (!also) return f;
  return { ...f, also: f.also.includes(also) ? f.also.filter((a) => a !== also) : [...f.also, also] };
}

function whereLabel(w: Where, names: FilterNames): string {
  return w.machine ? names.machine(w.source, w.machine) : names.source(w.source);
}

/** filterTags are the active filters, in the order the result line shows them. */
export function sourceFilterTags(f: LibraryFilter, names: FilterNames): SourceFilterTag[] {
  const tags: SourceFilterTag[] = [];
  if (f.star) tags.push({ key: "star", label: "Starred" });
  if (f.need) tags.push({ key: "need", label: "Needs you" });
  if (f.who !== "all") tags.push({ key: "who", label: WHO_OPTIONS.find((o) => o.id === f.who)?.label ?? f.who });
  if (f.where) tags.push({ key: "where", label: whereLabel(f.where, names) });
  for (const a of f.also) tags.push({ key: `also:${a}`, label: ALSO_OPTIONS.find((o) => o.id === a)?.label ?? a });
  return tags;
}

/** removeTag clears the filter behind a tag's ×. */
export function removeSourceTag(f: LibraryFilter, key: string): LibraryFilter {
  switch (key) {
    case "star":
      return { ...f, star: false };
    case "need":
      return { ...f, need: false };
    case "who":
      return { ...f, who: "all" };
    case "where":
      return { ...f, where: null };
    default:
      return key.startsWith("also:") ? { ...f, also: f.also.filter((a) => `also:${a}` !== key) } : f;
  }
}

/** resultLine says what is shown while filtering: "2 of 12", or `3 of 12 match “check”`. */
export function resultLine(f: LibraryFilter, shown: number, total: number): string | null {
  if (!isFiltering(f)) return null;
  const q = f.q.trim();
  return q ? `${shown} of ${total} match “${q}”` : `${shown} of ${total}`;
}

/** emptyText names the active filters when nothing matches, e.g. "Nothing starred from agents on vm0 needs you". */
export function sourceEmptyText(f: LibraryFilter, names: FilterNames): string {
  const words = ["Nothing", f.star ? "starred" : "", f.also.map((a) => ALSO_EMPTY[a]).join(", "), WHO_EMPTY[f.who]];
  let t = words.filter(Boolean).join(" ");
  if (f.where) t += ` on ${whereLabel(f.where, names)}`;
  if (f.need) t += " needs you";
  return t;
}
