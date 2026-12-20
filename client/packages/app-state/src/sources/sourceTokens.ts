// How the web app stays signed in to the other servers it shows (MP-2): each
// source has its own PKCE sign-in (signin/appSignIn.ts). The refresh token is
// kept on this device so a reload stays signed in; the 15-minute access token
// lives only in memory. Every refresh rotates the refresh token, and a
// source's token is only ever sent to that source's own origin.
import { ApiError } from "@cadenza/app-transport";
import { needsRefresh, refreshTokens, type Tokens } from "../signin/appSignIn.ts";

/** Where the refresh tokens are kept: localStorage on the web, a Map in tests. */
export interface TokenShelf {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

/** Options for SourceTokens. */
export interface SourceTokensOptions {
  shelf: TokenShelf;
  /** The plain fetch, without any token. */
  fetch: typeof fetch;
  now?: () => number;
  /** Serialize rotation across tabs sharing a single-use refresh token. */
  exclusive?: (id: string, run: () => Promise<void>) => Promise<void>;
}

const KEY_PREFIX = "cadenza.source-token.";

function originOf(url: string): string {
  try {
    return new URL(url).origin;
  } catch {
    return "";
  }
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") return input;
  if (input instanceof URL) return input.href;
  return input.url;
}

/** SourceTokens holds every source's tokens and makes each source's fetch. */
export class SourceTokens {
  private readonly shelf: TokenShelf;
  private readonly fetchFn: typeof fetch;
  private readonly exclusive: NonNullable<SourceTokensOptions["exclusive"]>;
  private readonly now: () => number;
  /** The access tokens, in memory only, each with the refresh token it came with. */
  private readonly access = new Map<string, { token: string; expiresAt: number; refresh: string }>();
  /** A refresh running for a source, so calls at the same moment share it. */
  private readonly pending = new Map<string, Promise<void>>();
  private readonly listeners = new Set<(id: string) => void>();

  constructor(o: SourceTokensOptions) {
    this.shelf = o.shelf;
    this.fetchFn = (input, init) => o.fetch(input, { ...init, redirect: "error" });
    this.exclusive = o.exclusive ?? ((_, run) => run());
    this.now = o.now ?? Date.now;
  }

  /** onChange calls fn with a source's id when it signs in or out there. */
  onChange(fn: (id: string) => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  private changed(id: string): void {
    for (const f of this.listeners) f(id);
  }

  private refreshToken(id: string): string | null {
    try {
      return this.shelf.getItem(KEY_PREFIX + id);
    } catch {
      return null;
    }
  }

  /** signedIn is true while this device has a refresh token for the source. */
  signedIn(id: string): boolean {
    return !!this.refreshToken(id);
  }

  /** set keeps a source's new tokens after a sign-in or a refresh. */
  set(id: string, t: Tokens): void {
    const was = this.signedIn(id);
    this.shelf.setItem(KEY_PREFIX + id, t.refresh);
    this.access.set(id, { token: t.access, expiresAt: t.expiresAt, refresh: t.refresh });
    if (!was) this.changed(id);
  }

  /** clear forgets a source's tokens (sign out, remove, or a refused refresh). */
  clear(id: string): void {
    const was = this.signedIn(id) || this.access.has(id);
    this.access.delete(id);
    try {
      this.shelf.removeItem(KEY_PREFIX + id);
    } catch {
      /* storage blocked: nothing kept */
    }
    if (was) this.changed(id);
  }

  /**
   * clearAll forgets every source's tokens, e.g. when the server turns web
   * sources off or the home account signs out: the ids given, the ones held in
   * memory, and every token key on the shelf when it can list its keys (Web
   * Storage), so a token for a source missing from the list never survives.
   */
  clearAll(ids: readonly string[]): void {
    const all = new Set([...ids, ...this.access.keys()]);
    const shelf = this.shelf as TokenShelf & { length?: number; key?: (i: number) => string | null };
    try {
      if (typeof shelf.length === "number" && typeof shelf.key === "function") {
        for (let i = 0; i < shelf.length; i++) {
          const k = shelf.key(i);
          if (k?.startsWith(KEY_PREFIX)) all.add(k.slice(KEY_PREFIX.length));
        }
      }
    } catch {
      /* storage blocked: nothing kept */
    }
    for (const id of all) this.clear(id);
  }

  /** token is the source's access token now, or null. */
  token(id: string): string | null {
    const a = this.access.get(id);
    // Another tab signed out, in again, or rotated the shared refresh token: this access token is someone else's past.
    if (a && a.refresh !== this.refreshToken(id)) {
      this.access.delete(id);
      return null;
    }
    return a?.token ?? null;
  }

  /** fresh refreshes the source's access token when it is missing or about to expire. */
  private async fresh(id: string, origin: string): Promise<void> {
    const refresh = this.refreshToken(id);
    if (!refresh) return;
    const a = this.token(id) ? this.access.get(id) : undefined;
    if (a && !needsRefresh({ access: a.token, refresh, expiresAt: a.expiresAt }, this.now())) return;
    let p = this.pending.get(id);
    if (!p) {
      p = this.exclusive(id, async () => {
        // Another tab may already have rotated the token while we waited.
        const current = this.refreshToken(id);
        if (!current) return;
        try {
          const next = await refreshTokens(this.fetchFn, origin, current);
          if (this.refreshToken(id) === current) this.set(id, next);
        } catch (err) {
          // A lost connection isn't a sign-out, but a refused grant is.
          if (err instanceof ApiError && [400, 401, 403].includes(err.status) && this.refreshToken(id) === current) this.clear(id);
          throw err;
        }
      }).finally(() => this.pending.delete(id));
      this.pending.set(id, p);
    }
    await p;
  }

  /**
   * fetchFor is the fetch for one source's API client: it refreshes the
   * token when needed and adds it only to requests for that source's origin.
   */
  fetchFor(id: string, apiUrl: string): typeof fetch {
    const origin = originOf(apiUrl);
    return (async (input: RequestInfo | URL, init?: RequestInit) => {
      const same = originOf(requestUrl(input)) === origin && origin !== "";
      if (!same) {
        // Another origin never gets this source's token, even one a caller set.
        const headers = new Headers(init?.headers);
        headers.delete("Authorization");
        return this.fetchFn(input, { ...init, headers, credentials: "omit" });
      }
      try {
        await this.fresh(id, origin);
      } catch (err) {
        // A refused refresh reads as the 401 it was; a network failure fails the call.
        if (err instanceof ApiError && err.status > 0) return responseOf(err);
        throw err;
      }
      const headers = new Headers(init?.headers);
      const t = this.signedIn(id) ? this.token(id) : null;
      if (t) headers.set("Authorization", `Bearer ${t}`);
      else headers.delete("Authorization");
      return this.fetchFn(input, { ...init, headers, credentials: "omit" });
    }) as typeof fetch;
  }
}

/** The response the client would have seen for a failed refresh. */
function responseOf(err: ApiError): Response {
  const error = { kind: err.kind, message: err.message, ...(err.fix ? { fix: err.fix } : {}) };
  return new Response(JSON.stringify({ error }), { status: err.status, headers: { "Content-Type": "application/json" } });
}
