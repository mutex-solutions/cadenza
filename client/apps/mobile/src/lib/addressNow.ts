// Where a server is that sends the app to another address.
import { checkServerUrl } from "@cadenza/app-state";
import { homeFetch } from "./homeFetch";

const VERSION = "/api/v1/version";

/** Any address but one that gives up https. */
const anywhere = (from: URL, to: URL): boolean => to.protocol === "https:" || (from.protocol === "http:" && to.protocol === "http:");

const isServer = (v: unknown): boolean =>
  typeof v === "object" &&
  !!v &&
  typeof (v as { server?: unknown }).server === "string" &&
  typeof (v as { api?: unknown }).api === "number";

/**
 * The address a Cadenza server answers at when it is asked at url, without a key. Undefined when none answers, as on a
 * Wi-Fi whose sign-in page answers for everybody. An old address that names only the first page of the new one, as
 * some proxies do, is asked for the server beside that page.
 */
export async function addressNow(
  url: string,
  doFetch: typeof fetch = (input, init) => globalThis.fetch(input, init),
): Promise<string | undefined> {
  let at = url + VERSION;
  const ask = homeFetch((input, init) => {
    at = String(input);
    return doFetch(input, init);
  }, anywhere);
  try {
    let res = await ask(at);
    if (!new URL(at).pathname.endsWith(VERSION)) {
      const page = new URL(at);
      res = await ask(page.origin + page.pathname.replace(/\/+$/, "") + VERSION);
    }
    const { origin, pathname } = new URL(at);
    if (!res.ok || !pathname.endsWith(VERSION) || !isServer(await res.json())) return undefined;
    const check = checkServerUrl(origin + pathname.slice(0, -VERSION.length));
    return check.ok ? check.url : undefined;
  } catch {
    return undefined;
  }
}

/** Whether to is the same host by https, where from had none: its certificate says it is that host. */
export function isItsHttps(from: string, to: string): boolean {
  const [a, b] = [new URL(from), new URL(to)];
  return a.protocol === "http:" && b.protocol === "https:" && a.hostname === b.hostname;
}
