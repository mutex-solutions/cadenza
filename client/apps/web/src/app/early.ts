// The answers public/start.js asked for as the page opened, before the app had loaded: the app's first request for the
// same address takes one, instead of asking after everything before it. start.js runs after /config.js, which names the
// API. It asks for the list only in a browser somebody signed in with, and not with a search in the address, which is
// another list; an answer that failed or a browser that blocks storage leaves the app asking by itself.
import { csrfFromCookies } from "@cadenza/app-transport";
import { read, SIGNED_IN } from "./kept.ts";

interface Early {
  /** The sign-in they were asked under. */
  signedIn: string | null;
  cookies: string;
  /** When, on the page's clock. */
  at: number;
  answers: Record<string, Promise<Response>>;
}

declare global {
  interface Window {
    cadenzaEarly?: Early;
  }
}

/** An answer older than this is asked for again: the app may have waited for the server, or for a person. */
const FRESH_MS = 20_000;

/** Whether an answer may be used now; a server that accepts a session without a CSRF value gives the browser one. */
function usable(early: Early, accepted: boolean): boolean {
  const [was, now] = [csrfFromCookies(early.cookies), csrfFromCookies(document.cookie)];
  return performance.now() - early.at < FRESH_MS && early.signedIn === read(SIGNED_IN) && (was === now || (!was && accepted));
}

/** A fetch that gives each early answer once, while the sign-in it was asked under is the one there is. */
export function withEarly(plain: typeof fetch): typeof fetch {
  const early = globalThis.window?.cadenzaEarly;
  if (!early) return plain;
  return async (input, init) => {
    const url = String(input);
    const answer = (init?.method ?? "GET") === "GET" ? early.answers[url] : undefined;
    if (!answer) return plain(input, init);
    delete early.answers[url];
    const res = await answer;
    return usable(early, res.ok) ? res : plain(input, init);
  };
}
