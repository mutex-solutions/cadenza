// How the phone app signs in to a source: the browser's sign-in page returns a one-time code, which the app
// redeems with its PKCE verifier for an access token and a refresh token that rotates on every use.
import { clockError, errorFromResponse, hearServer, withTimeLimit } from "@cadenza/app-transport";

/** Where the browser returns to after signing in; the server adds the code. */
export const APP_REDIRECT = "cadenza://signin";
/** The server's sign-in page, opened in the browser; it hands off to the app. */
const SIGNIN_PATH = "/signin";
/** Redeems a code or a refresh token for tokens (POST, JSON). */
const TOKEN_PATH = "/api/v1/auth/app/token";

const REFRESH_MARGIN_MS = 60_000;

/** One sign-in attempt's secrets: the verifier stays in the app, the challenge goes to the server. */
export interface Pkce {
  verifier: string;
  challenge: string;
  state: string;
}

/** Randomness and hashing, from the platform (expo-crypto, Web Crypto). */
export interface CryptoDeps {
  random(bytes: number): Uint8Array;
  sha256(data: Uint8Array): Promise<Uint8Array>;
}

/** A source's tokens. */
export interface Tokens {
  access: string;
  refresh: string;
  /** When the access token expires (ms), by this device's clock, right or wrong. */
  expiresAt: number;
  /** For how long it was given (ms); missing in a sign-in kept by an older app. */
  lasts?: number;
}

const B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";

/**
 * base64url without padding (RFC 7636 appendix A).
 * @internal Exported for its tests.
 */
export function base64url(bytes: Uint8Array): string {
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const n = ((bytes[i] ?? 0) << 16) | ((bytes[i + 1] ?? 0) << 8) | (bytes[i + 2] ?? 0);
    const chars = Math.min(4, Math.ceil(((bytes.length - i) * 8) / 6));
    for (let j = 0; j < chars; j++) out += B64[(n >> (18 - 6 * j)) & 63];
  }
  return out;
}

/** Makes a verifier (32 random bytes), its S256 challenge and a state value. */
export async function createPkce(c: CryptoDeps): Promise<Pkce> {
  const verifier = base64url(c.random(32));
  const challenge = base64url(await c.sha256(new TextEncoder().encode(verifier)));
  return { verifier, challenge, state: base64url(c.random(16)) };
}

/** The page the browser opens on a source. */
export function signInUrl(origin: string, p: Pkce, redirect: string = APP_REDIRECT): string {
  // The server keeps the redirect's query and adds the code, so state rides along.
  const back = `${redirect}?${new URLSearchParams({ state: p.state }).toString()}`;
  const q = new URLSearchParams({ app_challenge: p.challenge, app_redirect: back });
  return `${origin.replace(/\/+$/, "")}${SIGNIN_PATH}?${q.toString()}`;
}

/** The code from a sign-in return, or why there is none. */
export type SignInReturn = { ok: true; code: string } | { ok: false; error: string };

/** Checks the link the browser came back with. */
export function readSignInReturn(url: string, expectedState: string): SignInReturn {
  let q: URLSearchParams;
  try {
    q = new URL(url).searchParams;
  } catch {
    return { ok: false, error: "Sign-in was cancelled." };
  }
  // Any page can open this link: its own words are never shown.
  if (q.get("error")) return { ok: false, error: "Sign-in was cancelled." };
  if (!expectedState || q.get("state") !== expectedState) {
    return { ok: false, error: "That sign-in didn't come from this app. Try again." };
  }
  const code = q.get("code");
  return code ? { ok: true, code } : { ok: false, error: "Sign-in was cancelled." };
}

interface TokenBody {
  access_token: string;
  refresh_token: string;
  /** When the access token expires, in Unix milliseconds. */
  expires: number;
  /** For how many seconds, from a server since 0.3.23. */
  expires_in?: number;
}

/** When a token just received runs out by this device's clock. An older server says it by its own, which it also tells. */
export function tokenLife(t: Pick<TokenBody, "expires" | "expires_in">, server: string): Pick<Tokens, "expiresAt" | "lasts"> {
  if (t.expires_in === undefined) return { expiresAt: t.expires - clockError(server) };
  const lasts = t.expires_in * 1000;
  return { expiresAt: Date.now() + lasts, lasts };
}

/** How long the server has to answer. Every call of a source waits for a refresh, so one that hangs would stop them all. */
const TOKEN_LIMIT_MS = 30_000;

function postToken(fetchFn: typeof fetch, origin: string, body: object): Promise<Tokens> {
  const server = origin.replace(/\/+$/, "");
  return withTimeLimit(TOKEN_LIMIT_MS, async (signal) => {
    const res = await fetchFn(`${server}${TOKEN_PATH}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(body),
      credentials: "omit",
      signal,
    });
    hearServer(server, res);
    if (!res.ok) throw await errorFromResponse(res);
    const t = (await res.json()) as TokenBody;
    return { access: t.access_token, refresh: t.refresh_token, ...tokenLife(t, server) };
  });
}

/** Redeems a sign-in code with the verifier, naming this device for the owner's device list. */
export function exchangeCode(fetchFn: typeof fetch, origin: string, code: string, verifier: string, deviceName: string): Promise<Tokens> {
  return postToken(fetchFn, origin, { grant: "authorization_code", code, verifier, device_name: deviceName });
}

/** Trades the refresh token for new tokens; the old refresh token stops working. */
export function refreshTokens(fetchFn: typeof fetch, origin: string, refresh: string): Promise<Tokens> {
  return postToken(fetchFn, origin, { grant: "refresh_token", refresh_token: refresh });
}

/** True within a minute of the access token's expiry, and when it seems to last longer than it was given for: then the clock was set back. */
export function needsRefresh(t: Tokens, now: number): boolean {
  return now >= t.expiresAt - REFRESH_MARGIN_MS || t.expiresAt - now > (t.lasts ?? Infinity);
}
