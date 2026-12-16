import { needsRefresh, refreshTokens } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { SourceToken } from "./sourceStore";

export interface SourceAuthDeps {
  origin: string;
  /** The token now; changes when it is refreshed. */
  get(): SourceToken | null;
  /** Saves a refreshed token (the refresh token changes on every use, R51). */
  save(t: SourceToken): Promise<void>;
  fetch: typeof fetch;
  now(): number;
}

/**
 * The bearer token and fetch for one source's API client. A browser
 * sign-in's access token is short-lived: it is refreshed just before it
 * expires, once even when several calls need it at the same moment.
 */
export function sourceAuth(d: SourceAuthDeps): { token: () => string | null; fetch: typeof fetch } {
  let pending: Promise<void> | null = null;

  async function fresh(): Promise<void> {
    const t = d.get();
    if (t?.kind !== "app" || !needsRefresh(t, d.now())) return;
    pending ??= refreshTokens(d.fetch, d.origin, t.refresh)
      .then((next) => d.save({ kind: "app", ...next }))
      .finally(() => {
        pending = null;
      });
    await pending;
  }

  function token(): string | null {
    const t = d.get();
    if (!t) return null;
    return t.kind === "app" ? t.access : t.token;
  }

  return {
    token,
    fetch: (async (input: RequestInfo | URL, init?: RequestInit) => {
      try {
        await fresh();
      } catch (err) {
        // Keep the tokens on a network or server failure: the request fails
        // without a 401, and the next call retries the refresh. A refresh the
        // server refused with 401 still reaches the client's onUnauthorized.
        if (err instanceof ApiError && err.status > 0) return responseOf(err);
        throw err;
      }
      return d.fetch(input, withBearer(init, token()));
    }) as typeof fetch,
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

/** The request with the current token, when it carried one (the client set it before a refresh). */
function withBearer(init: RequestInit | undefined, token: string | null): RequestInit | undefined {
  const headers = init?.headers as Record<string, string> | undefined;
  if (!headers?.Authorization || !token) return init;
  return { ...init, headers: { ...headers, Authorization: `Bearer ${token}` } };
}
