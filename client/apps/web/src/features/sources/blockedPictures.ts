// The addresses pictures of added servers may come from (pictures.ts), and what to do when the page's policy is older than
// them. In the first load, as a picture can be blocked from the start.
import { reloadUnlessTyped } from "../../app/staleChunks.ts";

/** The ports of a host share cookies, so each server on this computer has its own name. */
export const cookieName = () => (location.port ? `cadenza_sources_${location.port}` : "cadenza_sources");

/** Each added server's address, then where its files are: "address+files|address". */
export function read(): string[][] {
  const pair = document.cookie.split(/;\s*/).find((c) => c.startsWith(`${cookieName()}=`));
  const value = pair?.slice(cookieName().length + 1) ?? "";
  return value
    .split("|")
    .filter(Boolean)
    .map((s) => s.split("+"));
}

export function originOf(url: string): string {
  try {
    const { origin } = new URL(url);
    return origin === "null" ? "" : origin;
  } catch {
    return "";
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
