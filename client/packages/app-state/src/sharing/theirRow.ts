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

/** On a row of somebody else's artifact: "From Long · can edit". */
export function fromLabel(it: { from: Owner; role?: string }): string {
  return `From ${nameOf(it.from)} · ${may(it.role)}`;
}

/** What a library row says about other people: whose it is, who sent the copy, or how many can open your own and were invited to it. */
export function peopleLine(it: Pick<LibraryItem, "role" | "from" | "shared_with" | "invited">): string {
  if (isOriginal(it)) return fromLabel(it);
  if (it.from) return `Copy from ${nameOf(it.from)}`;
  return [it.shared_with && `Shared with ${it.shared_with}`, it.invited && `${it.invited} invited`].filter(Boolean).join(" · ");
}

/** Such a line in two: the name, which may be long, and what stays whole after it ("· can edit", "· version 3"). */
export function lineParts(line: string): [name: string, rest: string] {
  const [, name, rest] = /^(.*) (· (?:can edit|can view|version \d+))$/.exec(line) ?? [];
  return name && rest ? [name, rest] : [line, ""];
}

/** Such a line for a place where it may wrap: a long name takes the lines it needs, the dot stays with the name. */
export function wrapLine(line: string): string {
  return line.replaceAll(" · ", "\u00a0· ").replace(/· can (edit|view)$/, "· can\u00a0$1");
}
