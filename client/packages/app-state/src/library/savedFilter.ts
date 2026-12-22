// The library's filters applied on the device, to the rows it keeps, for when the server can't be reached.
// They follow the server's rules.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel, repoName } from "../format.ts";
import type { Also } from "./filters.ts";
import type { LibraryFilter } from "./sourceFilter.ts";

const words = (text: string): string[] => text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];

/** Every word starts a word of the title, or is part of the machine's, the agent's or the repo's name. */
function matchesSearch(it: LibraryItem, q: string): boolean {
  const title = words(it.title);
  const places = [it.machine, it.agent, agentLabel(it.agent), repoName(it.repo ?? "")].map((p) => p.toLowerCase());
  return words(q).every((w) => title.some((t) => t.startsWith(w)) || places.some((p) => p.includes(w)));
}

const ALSO: Record<Also, (it: LibraryItem) => boolean> = {
  public: (it) => it.public === true,
  readable: (it) => !!it.access && (it.access.grants > 0 || it.access.mode === "machine" || it.access.mode === "all"),
  approved: (it) => it.status === "approved",
  archived: (it) => it.status === "archived",
};

/** The saved rows of one source that the filter keeps; which source it is, the caller has checked. */
export function filterSaved(items: readonly LibraryItem[], f: LibraryFilter): LibraryItem[] {
  return items.filter(
    (it) =>
      (!f.need || it.needs_you === true) &&
      (!f.star || it.starred === true) &&
      (f.who === "all" || it.groups.author === f.who) &&
      (!f.where?.machine || it.machine_id === f.where.machine) &&
      f.also.every((a) => ALSO[a](it)) &&
      matchesSearch(it, f.q),
  );
}
