import { isFiltering, sourceEmptyText, type FilterNames, type LibraryFilter, type SourceLibrary } from "@cadenza/app-state";

/** What an empty library says: one message, never "can't reach" and "nothing here" together (UP-16). */
export interface EmptyMessage {
  title: string;
  body?: string;
  tone?: "offline";
}

/**
 * The library's empty message: offline when no signed-in source can be
 * reached, the filter's "Nothing …" while filtering, else the mock's
 * "Nothing here yet."
 */
export function emptyMessage(libs: SourceLibrary[], filter: LibraryFilter, names: FilterNames): EmptyMessage {
  const signedIn = libs.filter((l) => l.signedIn);
  if (signedIn.length > 0 && signedIn.every((l) => !l.reachable)) {
    const one = signedIn.length === 1 && signedIn[0] ? signedIn[0].source.name : "your sources";
    return { title: `Can't reach ${one}.`, body: "Check your connection. The library updates as soon as it's back.", tone: "offline" };
  }
  if (filter.q.trim())
    return { title: `Nothing matches “${filter.q.trim()}”.`, body: "Search looks at titles, agents, machines and repos." };
  if (isFiltering(filter)) return { title: `${sourceEmptyText(filter, names)}.`, body: "Remove a filter above, or clear them all." };
  return { title: "Nothing here yet.", body: "Agents add artifacts with cadenza post." };
}
