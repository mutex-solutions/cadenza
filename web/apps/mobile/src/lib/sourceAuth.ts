import { needsRefresh, refreshTokens } from "@cadenza/core";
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
    pending ??= refreshTokens(d.fetch, d.origin, t.refresh, d.now())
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
      // A failed refresh leaves the old token: the call then fails with 401
      // and the client's onUnauthorized shows this source as signed out.
      await fresh().catch(() => undefined);
      return d.fetch(input, withBearer(init, token()));
    }) as typeof fetch,
  };
}

/** The request with the current token, when it carried one (the client set it before a refresh). */
function withBearer(init: RequestInit | undefined, token: string | null): RequestInit | undefined {
  const headers = init?.headers as Record<string, string> | undefined;
  if (!headers?.Authorization || !token) return init;
  return { ...init, headers: { ...headers, Authorization: `Bearer ${token}` } };
}
