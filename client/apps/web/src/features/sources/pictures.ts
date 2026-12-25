// Pictures and video of the servers added in this browser. The page's security policy lets them load only from the
// addresses a cookie names (webapp.AddedServers on the server), since only this browser knows the list. A server
// may keep its files elsewhere (object storage), which shows in the links it gives, so that address goes there too.
import { reloadUnlessTyped } from "../../app/staleChunks.ts";
import type { SourceRegistry } from "./registry.ts";

/** The ports of a host share cookies, so each server on this computer has its own name. */
const COOKIE = location.port ? `cadenza_sources_${location.port}` : "cadenza_sources";
/** The longest browsers keep a cookie. */
const MAX_AGE = 400 * 24 * 3600;
/** File addresses kept for one server: its storage, and room for a move. */
const MAX_FILES = 3;

/** Each added server's address, then where its files are: "address+files|address". */
function read(): string[][] {
  const pair = document.cookie.split(/;\s*/).find((c) => c.startsWith(`${COOKIE}=`));
  const value = pair?.slice(COOKIE.length + 1) ?? "";
  return value
    .split("|")
    .filter(Boolean)
    .map((s) => s.split("+"));
}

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
  document.cookie = `${COOKIE}=${value}; path=/; samesite=lax; max-age=${value ? MAX_AGE : 0}${secure}`;
}

function originOf(url: string): string {
  try {
    const { origin } = new URL(url);
    return origin === "null" ? "" : origin;
  } catch {
    return "";
  }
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
export function followSources(r: Pick<SourceRegistry, "getState" | "scope">): void {
  const { enabled, homeMode, sources } = r.getState();
  if (!enabled && !homeMode) return; // this server has not said yet
  const had = read();
  write(sources.map(({ source }) => had.find((s) => s[0] === source.url) ?? [source.url]));
  for (const { source } of sources) {
    const thumb = r
      .scope(source.id)
      ?.library.getState()
      .items.find((i) => i.thumb_url)?.thumb_url;
    if (thumb) sawFile(source.url, thumb);
  }
}

/**
 * Loads the page again when its policy blocked a picture from an address the cookie has named since: a policy holds
 * for as long as its page. It happens once for each new address, as the next page's policy has it. A person who typed
 * something is asked to reload instead.
 */
export function watchBlockedPictures(reload: () => void = reloadUnlessTyped): void {
  const inForce = new Set(read().flat());
  document.addEventListener("securitypolicyviolation", (e) => {
    if (!/^(img|media)-src/.test(e.effectiveDirective)) return;
    const origin = originOf(e.blockedURI);
    if (!inForce.has(origin) && read().flat().includes(origin)) reload();
  });
}
