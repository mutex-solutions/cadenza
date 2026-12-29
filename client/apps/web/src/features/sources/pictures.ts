// Pictures and video of the servers added in this browser. The page's security policy lets them load only from the
// addresses a cookie names (webapp.AddedServers on the server), since only this browser knows the list. A server
// may keep its files elsewhere (object storage), which shows in the links it gives, so that address goes there too.
import { fileFrom } from "@cadenza/app-state";
import { cookieName, originOf, read } from "./blockedPictures.ts";
import type { SourceScope, SourcesState } from "./sourceModel.ts";

/** The longest browsers keep a cookie. */
const MAX_AGE = 400 * 24 * 3600;
/** File addresses kept for one server: its storage, and room for a move. */
const MAX_FILES = 3;

function write(list: string[][]): void {
  const value = list.map((s) => s.join("+")).join("|");
  if (
    value ===
    read()
      .map((s) => s.join("+"))
      .join("|")
  )
    return;
  // Lax: the page a sign-in comes back to is asked for from another site.
  const secure = location.protocol === "https:" ? "; secure" : "";
  document.cookie = `${cookieName()}=${value}; path=/; samesite=lax; max-age=${value ? MAX_AGE : 0}${secure}`;
}

/** Notes where a link to a file of the server at address points. */
export function sawFile(address: string, link: string): void {
  const origin = originOf(link);
  const list = read();
  const server = list.find((s) => s[0] === address);
  if (!origin || !server || server.includes(origin) || server.length > MAX_FILES) return;
  server.push(origin);
  write(list);
}

/** Keeps the cookie in step with the servers in the list, which is empty when this server allows no other sources. */
export function followSources(r: { getState: () => SourcesState; scope: (id: string) => SourceScope | undefined }): void {
  const { enabled, homeMode, sources } = r.getState();
  if (!enabled && !homeMode) return; // this server has not said yet
  const had = read();
  write(sources.map(({ source }) => had.find((s) => s[0] === source.url) ?? [source.url]));
  for (const { source } of sources) {
    const scope = r.scope(source.id);
    const thumb = scope?.library.getState().items.find((i) => i.thumb_url)?.thumb_url;
    if (scope && thumb) void fileFrom(scope.client, thumb, { from: source.url }).then((ok) => ok && sawFile(source.url, thumb));
  }
}
