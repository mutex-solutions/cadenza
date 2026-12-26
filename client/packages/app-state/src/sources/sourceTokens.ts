// How the web app stays signed in to the other servers it shows. Refresh tokens are kept on this device, access
// tokens only in memory, and a source's token is only ever sent to that source's own origin.
import { ApiError, type RequestSession } from "@cadenza/app-transport";
import { needsRefresh, refreshTokens, type Tokens } from "../signin/appSignIn.ts";

/** Where the refresh tokens are kept: localStorage on the web, a Map in tests. */
export interface TokenShelf {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface SourceTokensOptions {
  shelf: TokenShelf;
  /** The plain fetch, without any token. */
  fetch: typeof fetch;
  now?: () => number;
  /** Serialize rotation across tabs sharing a single-use refresh token. */
  exclusive?: (id: string, run: () => Promise<void>) => Promise<void>;
}

const KEY_PREFIX = "cadenza.source-token.";
/** A random id of each sign-in, which its refreshes keep: tabs share it, and requests belong to one. */
const SIGN_IN_PREFIX = "cadenza.source-sign-in.";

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

/** Every source's tokens, and what sends each request to a source. */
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

  /** Calls fn with a source's id when it signs in or out there. */
  onChange(fn: (id: string) => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  private changed(id: string): void {
    for (const f of this.listeners) f(id);
  }

  /** The source's refresh token, or null when signed out. */
  refreshToken(id: string): string | null {
    try {
      return this.shelf.getItem(KEY_PREFIX + id);
    } catch {
      return null;
    }
  }

  /** True while this device has a refresh token for the source. */
  signedIn(id: string): boolean {
    return !!this.refreshToken(id);
  }

  /** The sign-in a source has now; undefined when signed out. */
  private signIn(id: string): string | undefined {
    if (!this.signedIn(id)) return undefined;
    // One from before sign-ins had an id has none.
    return this.shelf.getItem(SIGN_IN_PREFIX + id) ?? "";
  }

  /** Keeps a source's tokens after a sign-in: what was asked under an earlier one is not sent any more. */
  set(id: string, t: Tokens): void {
    const was = this.signedIn(id);
    // The token goes first: another tab must never see the new id beside the token of the sign-in before.
    this.shelf.removeItem(KEY_PREFIX + id);
    this.shelf.setItem(SIGN_IN_PREFIX + id, Math.random().toString(36));
    this.keep(id, t, was);
  }

  private keep(id: string, t: Tokens, was = true): void {
    this.shelf.setItem(KEY_PREFIX + id, t.refresh);
    this.access.set(id, { token: t.access, expiresAt: t.expiresAt, refresh: t.refresh });
    if (!was) this.changed(id);
  }

  /** Forgets a source's tokens (sign out, remove, or a refused refresh). */
  clear(id: string): void {
    const was = this.signedIn(id) || this.access.has(id);
    this.access.delete(id);
    try {
      this.shelf.removeItem(KEY_PREFIX + id);
      this.shelf.removeItem(SIGN_IN_PREFIX + id);
    } catch {
      /* storage blocked: nothing kept */
    }
    if (was) this.changed(id);
  }

  /**
   * Forgets every source's tokens, e.g. when the home account signs out.
   * Also sweeps the shelf's token keys when it can list them, so a source missing from `ids` never keeps one.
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

  /** The source's access token now, or null. */
  token(id: string): string | null {
    const a = this.access.get(id);
    // Another tab signed out, in again, or rotated the shared refresh token: this access token is someone else's past.
    if (a && a.refresh !== this.refreshToken(id)) {
      this.access.delete(id);
      return null;
    }
    return a?.token ?? null;
  }

  /** Refreshes the access token of the sign-in `asked` when it is missing or about to expire. */
  private async fresh(id: string, origin: string, asked: string): Promise<void> {
    const refresh = this.refreshToken(id);
    if (!refresh || this.signIn(id) !== asked) return;
    const a = this.token(id) ? this.access.get(id) : undefined;
    if (a && !needsRefresh({ access: a.token, refresh, expiresAt: a.expiresAt }, this.now())) return;
    const key = `${id} ${asked}`;
    let p = this.pending.get(key);
    if (!p) {
      p = this.exclusive(id, async () => {
        // While we waited another tab may have rotated the token, or somebody else signed in.
        const current = this.refreshToken(id);
        if (!current || this.signIn(id) !== asked) return;
        try {
          const next = await refreshTokens(this.fetchFn, origin, current);
          if (this.refreshToken(id) === current) this.keep(id, next);
        } catch (err) {
          // A lost connection isn't a sign-out, but a refused grant is.
          if (err instanceof ApiError && [400, 401, 403].includes(err.status) && this.refreshToken(id) === current) this.clear(id);
          throw err;
        }
      }).finally(() => this.pending.delete(key));
      this.pending.set(key, p);
    }
    await p;
  }

  /**
   * Sends one request to a source as the sign-in there is now, or not at all. Ask for it as the request is made: every
   * request of the source's client goes through here, so none can take the token of whoever signs in meanwhile.
   */
  session(id: string, apiUrl: string): RequestSession {
    const origin = originOf(apiUrl);
    const asked = this.signIn(id);
    const still = () => this.signIn(id) === asked;
    const over = () => new Error("You signed out, so nothing more is sent.");
    const send = async (input: RequestInfo | URL, init?: RequestInit) => {
      const headers = new Headers(init?.headers);
      headers.delete("Authorization");
      const go = () => this.fetchFn(input, { ...init, headers, credentials: "omit" });
      // Another origin never gets this source's token, and what was asked signed out goes without one.
      if (asked === undefined || !origin || originOf(requestUrl(input)) !== origin) return go();
      try {
        await this.fresh(id, origin, asked);
      } catch (err) {
        if (!still() && this.signedIn(id)) throw over();
        // A refused refresh reads as the 401 it was; a network failure fails the call.
        if (err instanceof ApiError && err.status > 0) return responseOf(err);
        throw err;
      }
      const token = still() ? this.token(id) : null;
      if (!token) throw over();
      headers.set("Authorization", `Bearer ${token}`);
      return go();
    };
    return { fetch: send as typeof fetch, still };
  }
}

/** The response the client would have seen for a failed refresh. */
function responseOf(err: ApiError): Response {
  const error = { kind: err.kind, message: err.message, ...(err.fix ? { fix: err.fix } : {}) };
  return new Response(JSON.stringify({ error }), { status: err.status, headers: { "Content-Type": "application/json" } });
}
