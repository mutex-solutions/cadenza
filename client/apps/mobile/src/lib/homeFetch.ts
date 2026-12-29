// What carries a key goes to its source only, also when the source's answer names another address.
import { PlainError } from "@cadenza/app-transport";

/** A server's answer named another address, `to`, where nothing was sent. */
export class SentAway extends PlainError {
  constructor(readonly to: URL) {
    super("This server sent the app to another address. Check the address and try again.");
  }
}

/** How often one request may be sent on. */
const MAX_HOPS = 5;

/** The same address, or the same name with https in place of http, as a proxy asks for. */
const sameHome = (from: URL, to: URL): boolean =>
  to.origin === from.origin ||
  (from.protocol === "http:" && to.protocol === "https:" && to.hostname === from.hostname && !from.port && !to.port);

/** The same address only: for what signs in, which starts again at a server's https address (signInClient.ts). */
export const sameAddress = (from: URL, to: URL): boolean => to.origin === from.origin;

/** As browsers do it: 307 and 308 ask for the same again, the others for a plain reading. */
function sentOn(init: RequestInit, status: number): RequestInit {
  if (status === 307 || status === 308 || !init.method || /^(GET|HEAD)$/i.test(init.method)) return init;
  return { ...init, method: "GET", body: undefined };
}

/**
 * Sends requests that carry a key. An answer that names another address is followed only within the source; any other
 * is a SentAway, which a source's client words like a source that can't be reached. stays: what counts as within it.
 * heard: told with every answer whether it came from where it was asked, or named another address.
 */
export const homeFetch =
  (
    doFetch: typeof fetch = (input, init) => globalThis.fetch(input, init),
    stays = sameHome,
    heard?: (away: boolean) => void,
  ): typeof fetch =>
  async (input, init = {}) => {
    let at = String(input);
    let request: RequestInit = init;
    for (let hops = 0; hops <= MAX_HOPS; hops++) {
      const res = await doFetch(at, { ...request, redirect: "manual" });
      const location = res.status >= 300 && res.status < 400 ? res.headers.get("location") : null;
      if (!location) {
        heard?.(hops > 0 && new URL(at).origin !== new URL(String(input)).origin);
        return res;
      }
      const next = new URL(location, at);
      if (!stays(new URL(at), next)) {
        heard?.(true);
        throw new SentAway(next);
      }
      request = sentOn(request, res.status);
      at = next.href;
    }
    throw new TypeError("the source sent this on too often");
  };
