/** What a library row says of somebody else's artifact. Apart from originals.ts, as every row of the library loads it. */
import type { LibraryItem, Person } from "@cadenza/app-transport/api";

/** A person as others see them: their name, or @handle on its server. */
export function personLabel(p: Person): string {
  return p.name || (p.handle ? `@${p.handle}` : `Someone on ${p.server}`);
}

/** Whose it is, as a library row or the server's list of people names them. */
export type Owner = Pick<Person, "handle" | "name"> & { server?: string };

/** What the owner is called. */
export const nameOf = (p: Owner): string => personLabel({ id: "", server: "this server", ...p });

/** "can edit" or "can view"; a word this app doesn't know counts as the least. */
export const may = (role?: string): string => (role === "edit" ? "can edit" : "can view");

/** A library row that is somebody else's artifact itself, not a copy: it opens by its id, like your own. */
export function isOriginal<T extends Pick<LibraryItem, "role" | "from">>(it: T): it is T & Required<Pick<LibraryItem, "role" | "from">> {
  return !!it.role && !!it.from;
}
