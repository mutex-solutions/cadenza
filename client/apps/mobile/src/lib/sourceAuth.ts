import { needsRefresh, refreshTokens } from "@cadenza/app-state";
import { ApiError, type RequestSession, PlainError } from "@cadenza/app-transport";
import { homeFetch } from "./homeFetch";
import { OVER } from "./signInOver";
import type { SourceToken } from "./sourceStore";

export interface SourceAuthDeps {
  origin: string;
  /** Where the server is by now: what an open page still sends goes there too. The origin when not given. */
  at?(): string;
  /** Told with every answer whether the server sends the app to another address. */
  heard?(away: boolean): void;
  /** The token now; changes when it is refreshed. */
  get(): SourceToken | null;
  /** Whether the person is still the one this is for, whatever sign-in they have by now; always when not given. */
  mine?(): boolean;
  /** Saves a refreshed token (the refresh token changes on every use). */
  save(t: SourceToken): Promise<void>;
  fetch: typeof fetch;
  now(): number;
}

/** What each refreshed token came from: a sign-in is its first token and all that followed it. */
const cameFrom = new WeakMap<SourceToken, SourceToken>();

export const bearerOf = (t: SourceToken) => (t.kind === "app" ? t.access : t.token);

/** Whether a bearer token is of the sign-in `now` is of. */
export function isOf(bearer: string, now: SourceToken | null): boolean {
  for (let t = now ?? undefined; t; t = cameFrom.get(t)) if (bearerOf(t) === bearer) return true;
  return false;
}

/**
 * The bearer token and fetch for one source's API client. A browser
 * sign-in's access token is short-lived: it is refreshed just before it
 * expires, once even when several calls need it at the same moment.
 * A request belongs to the sign-in whose token it was made with: once that one
 * is over it is not sent, and what the server says of it signs nobody out. Once somebody else is signed in, nothing is
 * sent at all: what still runs for the last person never goes on as the next one.
 */
export function sourceAuth(d: SourceAuthDeps): {
  token: () => string | null;
  fetch: RequestSession["fetch"];
  session: () => RequestSession;
} {
  const mine = d.mine ?? (() => true);
  const home = homeFetch(d.fetch, undefined, d.heard);
  let pending: { of: SourceToken; done: Promise<void> } | null = null;
  const at = () => d.at?.() ?? d.origin;
  const there = (input: string) => (input.startsWith(d.origin) ? at() + input.slice(d.origin.length) : input);

  async function refresh(t: SourceToken & { kind: "app" }): Promise<void> {
    const next: SourceToken = { kind: "app", ...(await refreshTokens(home, at(), t.refresh)) };
    // Signed out meanwhile, or somebody else is signed in: theirs is not written over.
    if (d.get() !== t) return;
    cameFrom.set(next, t);
    await d.save(next);
  }

  async function fresh(): Promise<void> {
    const t = d.get();
    if (t?.kind !== "app" || !needsRefresh(t, d.now())) return;
    if (pending?.of !== t) {
      const mine = {
        of: t,
        done: refresh(t).finally(() => {
          if (pending === mine) pending = null;
        }),
      };
      pending = mine;
    }
    await pending.done;
  }

  function token(): string | null {
    const t = mine() ? d.get() : null;
    return t && bearerOf(t);
  }

  const send: RequestSession["fetch"] = async (input, init, last) => {
    const headers = init?.headers as Record<string, string> | undefined;
    const bearer = headers?.Authorization?.replace("Bearer ", "");
    if (!mine()) throw new PlainError(OVER);
    if (!bearer) return d.fetch(input, last ? { ...init, ...last() } : init);
    const still = () => {
      if (!mine() || !isOf(bearer, d.get())) throw new PlainError(OVER);
    };
    still();
    try {
      await fresh();
    } catch (err) {
      still();
      // Keep the tokens on a network or server failure: the request fails
      // without a 401, and the next call retries the refresh. A refresh the
      // server refused with 401 still reaches the client's onUnauthorized.
      if (err instanceof ApiError && err.status > 0) return responseOf(err);
      throw err;
    }
    still();
    const res = await home(there(String(input)), { ...init, ...last?.(), headers: { ...headers, Authorization: `Bearer ${token()}` } });
    if (res.status === 401) still();
    return res;
  };

  return {
    token,
    fetch: send,
    /** For one request, asked as it is made: its answer counts only while the sign-in it was made under is there. */
    session: () => {
      const bearer = token();
      return { fetch: send, still: () => mine() && (bearer ? isOf(bearer, d.get()) : !d.get()) };
    },
  };
}

/** Turns a failed token refresh's HTTP error into the response the client would have seen. */
function responseOf(err: ApiError): Response {
  const error = { kind: err.kind, message: err.message, ...(err.fix ? { fix: err.fix } : {}) };
  return new Response(JSON.stringify({ error }), {
    status: err.status,
    headers: { "Content-Type": "application/json" },
  });
}
