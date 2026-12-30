// The library's filters applied on the device, to the rows it keeps, for when the server can't be reached.
// They follow the server's rules.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { isUsual, rowFacts } from "./facts.ts";
import { cutSearch, type Also } from "./filters.ts";
import { publicSign } from "./rowkind.ts";
import { hasWord, indexWords, queryWords, searchName } from "./searchWords.ts";
import type { LibraryFilter } from "./sourceFilter.ts";

/** The title has every word, or is part of the machine's, the agent's or the repo's name. */
function matchesSearch(it: LibraryItem, words: readonly string[]): boolean {
  if (!words.length) return true;
  const title = indexWords(it.title);
  const places = [it.machine, it.agent, agentLabel(it.agent), it.repo ?? ""].map(searchName);
  return words.every((w) => hasWord(title, w) || places.some((p) => p.includes(w)));
}

/** The owner let agents in beyond the level: with a grant, or by a choice of who can read it. */
function readable(it: LibraryItem): boolean {
  const a = it.access;
  return !!a && (a.grants > 0 || ((a.mode === "machine" || a.mode === "all") && !isUsual(it)));
}

const ALSO: Record<Also, (it: LibraryItem) => boolean> = {
  // The sign on the row says it too.
  only_you: (it) => rowFacts(it, { now: Date.now() }).see?.icon === "me",
  public: (it) => publicSign(it).open,
  readable,
  approved: (it) => it.status === "approved",
  archived: (it) => it.status === "archived",
};

/** The saved rows of one source that the filter keeps; which source it is, the caller has checked. */
export function filterSaved(items: readonly LibraryItem[], f: LibraryFilter): LibraryItem[] {
  const words = queryWords(cutSearch(f.q));
  return items.filter(
    (it) =>
      (!f.need || it.needs_you === true) &&
      (!f.star || it.starred === true) &&
      (f.who === "all" || it.groups.author === f.who) &&
      (!f.agent || (it.groups.author === "agents" && it.agent === f.agent)) &&
      (!f.where?.machine || it.machine_id === f.where.machine) &&
      f.also.every((a) => ALSO[a](it)) &&
      matchesSearch(it, words),
  );
}
