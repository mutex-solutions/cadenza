import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import {
  APP_REDIRECT,
  base64url,
  createPkce,
  exchangeCode,
  needsRefresh,
  readSignInReturn,
  refreshTokens,
  signInUrl,
  type CryptoDeps,
} from "./appSignIn.ts";

const crypto: CryptoDeps = {
  random: (n) => Uint8Array.from({ length: n }, (_, i) => i),
  sha256: async (d) => new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", Uint8Array.from(d))),
};

describe("base64url", () => {
  it.each([
    [[], ""],
    [[0xfb], "-w"],
    [[0xfb, 0xff], "-_8"],
    [[0xfb, 0xff, 0xbf], "-_-_"],
    [[104, 105], "aGk"],
  ])("%j → %s", (bytes, want) => {
    expect(base64url(Uint8Array.from(bytes))).toBe(want);
  });
});

describe("createPkce", () => {
  it("makes an RFC 7636 S256 pair and a state", async () => {
    const p = await createPkce(crypto);
    expect(p.verifier).toHaveLength(43);
    expect(p.challenge).toBe(base64url(await crypto.sha256(new TextEncoder().encode(p.verifier))));
    // RFC 7636 appendix B's example pair
    const rfc = await crypto.sha256(new TextEncoder().encode("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"));
    expect(base64url(rfc)).toBe("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM");
    expect(p.state).toHaveLength(22);
  });
});

describe("signInUrl", () => {
  it("opens the server's sign-in page with the challenge and a redirect carrying the state", () => {
    const u = new URL(signInUrl("https://home.lan/", { verifier: "v", challenge: "c", state: "s" }));
    expect(u.origin + u.pathname).toBe("https://home.lan/signin");
    expect(Object.fromEntries(u.searchParams)).toEqual({ app_challenge: "c", app_redirect: `${APP_REDIRECT}?state=s` });
  });
});

describe("readSignInReturn", () => {
  it.each([
    ["cadenza://signin?code=c1&state=s1", { ok: true, code: "c1" }],
    ["cadenza://signin?code=c1&state=other", { ok: false, error: "That sign-in didn't come from this app. Try again." }],
    ["cadenza://signin?error=access_denied", { ok: false, error: "Sign-in was cancelled." }],
    ["cadenza://signin?error=x&error_description=Call+555+0100", { ok: false, error: "Sign-in was cancelled." }],
    ["cadenza://signin?state=s1", { ok: false, error: "Sign-in was cancelled." }],
    ["not a url", { ok: false, error: "Sign-in was cancelled." }],
  ])("%s", (url, want) => {
    expect(readSignInReturn(url, "s1")).toEqual(want);
  });
});

describe("tokens", () => {
  const ok = { body: { access_token: "a2", refresh_token: "r2", expires: 601_000 } };
  it("exchanges a code with the verifier", async () => {
    const f = fakeFetch({ "POST /api/v1/auth/app/token": () => ok });
    expect(await exchangeCode(f.fetch, "https://home.lan", "c1", "v1", "Pixel 9 (Cadenza app)")).toEqual({
      access: "a2",
      refresh: "r2",
      expiresAt: 601_000,
    });
    expect(f.calls[0]?.body).toEqual({ grant: "authorization_code", code: "c1", verifier: "v1", device_name: "Pixel 9 (Cadenza app)" });
  });
  it("refreshes", async () => {
    const f = fakeFetch({ "POST /api/v1/auth/app/token": () => ok });
    await refreshTokens(f.fetch, "https://home.lan", "r1");
    expect(f.calls[0]?.body).toEqual({ grant: "refresh_token", refresh_token: "r1" });
  });
  it("throws the server's error", async () => {
    const f = fakeFetch({
      "POST /api/v1/auth/app/token": () => ({ status: 401, body: { error: { kind: "unauthorized", message: "Signed out" } } }),
    });
    const err = await refreshTokens(f.fetch, "https://home.lan", "old").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).unauthorized).toBe(true);
  });
  it.each([
    [0, false],
    [539_999, false],
    [540_000, true],
    [700_000, true],
  ])("needs a refresh at %d: %s", (now, want) => {
    expect(needsRefresh({ access: "a", refresh: "r", expiresAt: 600_000 }, now)).toBe(want);
  });
});

describe("a sign-in server that never answers", () => {
  it("fails the refresh after 30 s, so the calls waiting for it go on", async () => {
    vi.useFakeTimers();
    try {
      let error: unknown;
      refreshTokens(() => new Promise(() => undefined), "https://home.lan", "r1").catch((e: unknown) => (error = e));
      await vi.advanceTimersByTimeAsync(30_000);
      expect((error as ApiError).offline).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });
});
