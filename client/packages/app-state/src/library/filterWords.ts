// What the library says while it is filtered. Apart from the rows' words (wording.ts): the web app loads this after its rows.
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { type LibraryFilters } from "./filters.ts";
import { agentLabel } from "../format.ts";
import { alsoOn, WHO_OPTIONS } from "./filterOptions.ts";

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
  if (f.agent) tags.push({ key: "who", label: agentLabel(f.agent) });
  if (f.machine) tags.push({ key: "machine", label: machineName(f.machine) });
  if (f.session) tags.push({ key: "session", label: "One session" });
  for (const o of alsoOn(f)) tags.push({ key: `also:${o.id}`, label: o.label });
  return tags;
}

/** The filters without the one a tag stands for. */
export function removeTag(f: LibraryFilters, key: FilterTag["key"]): LibraryFilters {
  if (key === "star") return { ...f, star: false };
  if (key === "need") return { ...f, need: false };
  if (key === "who") return { ...f, who: "all", agent: "" };
  if (key === "machine") return { ...f, machine: "" };
  if (key === "session") return { ...f, session: "" };
  return { ...f, also: f.also.filter((a) => `also:${a}` !== key) };
}

/** The count part of the result line: `2 of 12`, `3 of 12 match "check"`. */
export function resultCount(counts: Pick<LibraryCounts, "matching" | "total">, q: string): string {
  const text = q.trim();
  return `${counts.matching} of ${counts.total}${text ? ` match “${text}”` : ""}`;
}

/** What an empty list says while a filter is on: it names one agent alone or one place alone, never a combination. */
export const nothingFound = (tags: readonly { label: string }[], named: boolean): string =>
  named && tags.length === 1 && tags[0] ? `Nothing from ${tags[0].label}` : "Nothing found";

/** What an empty list says while searching or filtering. */
export function emptyText(f: LibraryFilters, machineName: (id: string) => string): string {
  if (f.q.trim()) return `Nothing matches “${f.q.trim()}”`;
  return nothingFound(filterTags(f, machineName), !!f.agent || !!f.machine);
}
