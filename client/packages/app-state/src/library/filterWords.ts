// What the library says while it is filtered. Apart from the rows' words (wording.ts): the web app loads this after its rows.
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { type LibraryFilters } from "./filters.ts";
import { ALSO_OPTIONS, WHO_OPTIONS } from "./filterOptions.ts";

/** One filter in the result line, with the key that removes it. */
export interface FilterTag {
  key: "need" | "star" | "who" | "machine" | "session" | `also:${string}`;
  label: string;
}

/** The filters in force, as tags for the result line ("· Needs you ×"). */
export function filterTags(f: LibraryFilters, machineName: (id: string) => string): FilterTag[] {
  const tags: FilterTag[] = [];
  if (f.star) tags.push({ key: "star", label: "Starred" });
  if (f.need) tags.push({ key: "need", label: "Needs you" });
  if (f.who !== "all") tags.push({ key: "who", label: WHO_OPTIONS.find((w) => w.id === f.who)?.label ?? f.who });
  if (f.machine) tags.push({ key: "machine", label: machineName(f.machine) });
  if (f.session) tags.push({ key: "session", label: "One session" });
  for (const a of f.also) tags.push({ key: `also:${a}`, label: ALSO_OPTIONS.find((o) => o.id === a)?.label ?? a });
  return tags;
}

/** The filters without the one a tag stands for. */
export function removeTag(f: LibraryFilters, key: FilterTag["key"]): LibraryFilters {
  if (key === "star") return { ...f, star: false };
  if (key === "need") return { ...f, need: false };
  if (key === "who") return { ...f, who: "all" };
  if (key === "machine") return { ...f, machine: "" };
  if (key === "session") return { ...f, session: "" };
  return { ...f, also: f.also.filter((a) => `also:${a}` !== key) };
}

/** The count part of the result line: `2 of 12`, `3 of 12 match "check"`. */
export function resultCount(counts: Pick<LibraryCounts, "matching" | "total">, q: string): string {
  const text = q.trim();
  return `${counts.matching} of ${counts.total}${text ? ` match “${text}”` : ""}`;
}

/** What an empty list says while filtering: "Nothing starred from agents on vm0 needs you". */
export function emptyText(f: LibraryFilters, machineName: (id: string) => string): string {
  if (f.q.trim()) return `Nothing matches “${f.q.trim()}”`;
  const who = { all: "", yours: "of yours", agents: "from agents", shared: "shared with you" }[f.who];
  const also = f.also.map(
    (a) => ({ public: "public", readable: "readable by other agents", approved: "approved", archived: "archived" })[a],
  );
  let t = ["Nothing", f.star ? "starred" : "", also.join(", "), who].filter(Boolean).join(" ");
  if (f.machine) t += ` on ${machineName(f.machine)}`;
  if (f.need) t += " needs you";
  return t;
}
