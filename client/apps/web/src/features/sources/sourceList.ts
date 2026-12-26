// The list of other servers this browser keeps, and which addresses may be in it.
import { checkServerUrl, parseSources, sourceId, type Source } from "@cadenza/app-state";
import { LOOPBACK } from "./sourceModel.ts";
import { LIST_KEY, read, type Kept } from "./sourcesKept.ts";

export const homeIds = (d: Kept) => ["home", sourceId(d.origin), sourceId(d.homeApi || d.origin)];

/**
 * A source address this web app talks to: a server root over https (http only on this computer), never this
 * server itself, with no query, fragment or user.
 */
export function allowedUrl(url: string, home: readonly string[]): boolean {
  const checked = checkServerUrl(url);
  const u = new URL(checked.ok ? url : "x:");
  return (
    checked.ok &&
    checked.url === url &&
    !home.includes(sourceId(url)) &&
    u.pathname === "/" &&
    (u.protocol === "https:" || LOOPBACK.includes(u.hostname))
  );
}

export function readList(d: Kept): Source[] {
  const home = homeIds(d);
  return parseSources(read(d.shelf, LIST_KEY)).filter((s) => s.id === sourceId(s.url) && allowedUrl(s.url, home));
}
