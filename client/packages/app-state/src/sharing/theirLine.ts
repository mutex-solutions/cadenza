import { may, nameOf, type Owner } from "./theirRow.ts";

/** On a row of somebody else's artifact: "From Long · can edit". */
export function fromLabel(it: { from: Owner; role?: string }): string {
  return `From ${nameOf(it.from)} · ${may(it.role)}`;
}

/** A line of facts for a place where it may wrap: a long name takes the lines it needs, the dot stays with the name. */
export function wrapLine(line: string): string {
  return line.replaceAll(" · ", "\u00a0· ").replace(/· can (edit|view)$/, "· can\u00a0$1");
}
