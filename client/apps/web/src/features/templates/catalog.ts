// The wire name stays unchanged in requests and addresses; screens show its words.
import type { CatalogEntry } from "@cadenza/app-transport/api";
import { cameFromPath } from "../../app/router.tsx";
export const builtIn = (e: CatalogEntry) => e.source === "builtin";
/** Where a back arrow leads: the templates screen you came from, else home. What was pasted is done with. */
export function backTo(home: string): string {
  const from = cameFromPath();
  return from?.startsWith("/templates") && from !== "/templates/paste" ? from : home;
}
export const itemPath = (e: CatalogEntry, form = false) => `/templates/${form ? "new" : "item"}/${e.kind}/${encodeURIComponent(e.name)}`;
/** What is wrong with a paste, one thing each with what to do. The server says them in one line, numbered when several. */
export function problemsOf(line: string): { what: string; fix?: string }[] {
  const at = line.lastIndexOf(" (fix: ");
  const [said, fixes] = at > 0 && line.endsWith(")") ? [line.slice(0, at), line.slice(at + 7, -1)] : [line, ""];
  const parts = (text: string) => text.split(/(?:^|[:;]?\s+)\(\d+\)\s+/);
  const [, ...whats] = parts(said);
  const [, ...hows] = parts(fixes);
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
