// The wire name stays unchanged in requests and addresses; screens show its words.
import { titleFits } from "@cadenza/app-transport";
import type { CatalogEntry } from "@cadenza/app-transport/api";
import { cameFromPath } from "../../app/router.tsx";
export const builtIn = (e: CatalogEntry) => e.source === "builtin";
/** Where a back arrow leads: the templates screen you came from, else home. What was pasted is done with. */
export function backTo(home: string): string {
  const from = cameFromPath();
  return from?.startsWith("/templates") && from !== "/templates/paste" ? from : home;
}
export const itemPath = (e: CatalogEntry, form = false) => `/templates/${form ? "new" : "item"}/${e.kind}/${encodeURIComponent(e.name)}`;
/** A text taken apart at its numbers, as in "2 things: (1) this; (2) that". One pass, however long the gaps in it are. */
function numbered(text: string): string[] {
  const parts: string[] = [];
  let from = 0;
  for (const m of text.matchAll(/\(\d+\)\s+/g)) {
    // A number stands at the start or after a space of its own.
    if (m.index && (m.index === from || text[m.index - 1]?.trim())) continue;
    parts.push(text.slice(from, m.index).trimEnd().replace(/[:;]$/, ""));
    from = m.index + m[0].length;
  }
  return [...parts, text.slice(from)];
}
/** What is wrong with a paste, one thing each with what to do. The server says them in one line, numbered when several. */
export function problemsOf(line: string): { what: string; fix?: string }[] {
  const at = line.lastIndexOf(" (fix: ");
  const [said, fixes] = at > 0 && line.endsWith(")") ? [line.slice(0, at), line.slice(at + 7, -1)] : [line, ""];
  const [, ...whats] = numbered(said);
  const [, ...hows] = numbered(fixes);
  if (!whats.length) return [{ what: said, ...(fixes && { fix: fixes }) }];
  return whats.map((what, i) => ({ what, ...(hows[i] && { fix: hows[i] }) }));
}
/** The name to save for what somebody typed: "Báo giá tuần" is "bao-gia-tuan". */
export const wireName = (typed: string): string =>
  typed
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[đĐ]/g, "d")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
/** The name a title gives, which starts with a letter and has up to 40 characters; "" when it has no letters for one. */
export function nameOf(title: string): string {
  const all = wireName(title).replace(/^[^a-z]+/, "");
  const name =
    all.length > 40
      ? all
          .slice(0, 41)
          .replace(/-[^-]*$/, "")
          .slice(0, 40)
      : all;
  return name.length < 2 ? "" : name;
}
/** Marks nobody sees that turn the direction of words or break a line: they come along with copied text. */
// eslint-disable-next-line no-control-regex -- control characters are what it looks for
const UNSEEN = /[\u0000-\u001f\u007f-\u009f\u061c\u200e\u200f\u2028-\u202e\u2066-\u2069]+/g;
export const plainTitle = (typed: string): string => typed.replace(UNSEEN, " ");
export const MAX_TITLE = 80;
export const titleTooLong = (title: string): boolean => !titleFits(title.trim(), MAX_TITLE);
