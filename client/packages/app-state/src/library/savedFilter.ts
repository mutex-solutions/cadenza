// The library's filters applied on the device, to the rows it keeps, for when the server can't be reached.
// They follow the server's rules.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import type { Also } from "./filters.ts";
import { indexWords, queryWords, searchName } from "./searchWords.ts";
import type { LibraryFilter } from "./sourceFilter.ts";

/** Every word starts a word of the title, or is part of the machine's, the agent's or the repo's name. */
function matchesSearch(it: LibraryItem, words: readonly string[]): boolean {
  if (!words.length) return true;
  const title = indexWords(it.title);
  const places = [it.machine, it.agent, agentLabel(it.agent), it.repo ?? ""].map(searchName);
  return words.every((w) => title.some((t) => t.startsWith(w)) || places.some((p) => p.includes(w)));
}

const ALSO: Record<Also, (it: LibraryItem) => boolean> = {
  public: (it) => it.public === true,
  readable: (it) => !!it.access && (it.access.grants > 0 || it.access.mode === "machine" || it.access.mode === "all"),
  approved: (it) => it.status === "approved",
  archived: (it) => it.status === "archived",
};

/** The saved rows of one source that the filter keeps; which source it is, the caller has checked. */
export function filterSaved(items: readonly LibraryItem[], f: LibraryFilter): LibraryItem[] {
  const words = queryWords(f.q);
  return items.filter(
    (it) =>
      (!f.need || it.needs_you === true) &&
      (!f.star || it.starred === true) &&
      (f.who === "all" || it.groups.author === f.who) &&
      (!f.where?.machine || it.machine_id === f.where.machine) &&
      f.also.every((a) => ALSO[a](it)) &&
      matchesSearch(it, words),
  );
}
