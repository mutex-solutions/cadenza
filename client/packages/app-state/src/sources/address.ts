// Which server an address names. Apart from the list of servers (sources.ts), as the web app's first load needs only this.

/** The hosted service's host: its web app, API, links and passkeys. */
export const HOSTED_LINK_HOST = "cadenza.mutex.solutions";
/** The hosted service's web address: what the app shows, stores and matches links against. */
export const HOSTED_URL = `https://${HOSTED_LINK_HOST}`;

/** The stable id for a server address: its host (and port), lowercase. */
export function sourceId(url: string): string {
  let host: string;
  try {
    host = new URL(url).host.toLowerCase();
  } catch {
    return url.trim().toLowerCase();
  }
  return host;
}

/** Whether an address is the hosted service itself, on any port. */
export function isHostedAddress(url: string): boolean {
  try {
    return new URL(url).hostname.toLowerCase() === HOSTED_LINK_HOST;
  } catch {
    return false;
  }
}
