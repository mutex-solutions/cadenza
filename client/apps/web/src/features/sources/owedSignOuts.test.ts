import { describe, expect, it, vi } from "vitest";
import type { TokenShelf } from "@cadenza/app-state/web";
import { finishSignIn } from "./finish.ts";
import { SourceRegistry } from "./registry.ts";
import { hasUnsaved } from "../../app/unsentWords.ts";
import { words } from "../../app/unsentStore.ts";

const A = "https://a.example";
const LOGOUT = `${A}/api/v1/auth/logout`;
const OWED = "cadenza.source-signouts";
const DAY = 24 * 60 * 60 * 1000;

/** A browser signed in to one source, whose answers to a sign-out and to a refresh a test can change. */
async function browser() {
  const at = { away: false, logout: 204, refresh: 200, now: 1_000_000 };
  const calls: string[] = [];
  const valid = new Set<string>();
  let n = 0;
  const fetch = (async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = String(input);
    const bearer = new Headers(init.headers).get("Authorization") ?? "";
    if (at.away) throw new TypeError("Failed to fetch");
    if (url === LOGOUT) {
      calls.push(`logout ${bearer}`);
      return new Response(null, { status: valid.has(bearer) ? at.logout : 401 });
    }
    if (url.endsWith("/auth/app/token")) {
      const body = JSON.parse(String(init.body)) as { refresh_token?: string };
      if (body.refresh_token) calls.push(`refresh ${body.refresh_token}`);
      if (at.refresh !== 200) return Response.json({ error: { kind: "x", message: "no" } }, { status: at.refresh });
      n++;
      valid.add(`Bearer a${n}`);
      return Response.json({ access_token: `a${n}`, refresh_token: `r${n}`, expires: 9e12 });
    }
    if (url.includes("/api/v1/library"))
      return Response.json({ items: [], counts: { total: 0, needs_you: 0, starred: 0, clients: [], agents: [], authors: [] } });
    if (url.endsWith("/api/v1/version")) return Response.json({ api: 1, mode: "public", web_sources: false });
    return Response.json({ events: [], last: 0 });
  }) as typeof globalThis.fetch;
  const data = new Map<string, string>();
  const shelf: TokenShelf = {
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
    removeItem: (k) => void data.delete(k),
  };
  const crypto = {
    random: (len: number) => Uint8Array.from({ length: len }, (_, i) => i + 1),
    sha256: async (d: Uint8Array) => new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", Uint8Array.from(d))),
  };
  const opened: string[] = [];
  const locks = new Map<string, Promise<void>>();
  /** As navigator.locks does it: one at a time by name, for every tab. */
  const exclusive = (id: string, run: () => Promise<void>) => {
    const next = (locks.get(id) ?? Promise.resolve()).then(run);
    locks.set(
      id,
      next.catch(() => undefined),
    );
    return next;
  };
  /** The page opened (again) by an account; a second one is another tab. */
  const open = (account = "o_1") => {
    const r = new SourceRegistry({
      shelf,
      fetch,
      exclusive,
      assign: (u) => void opened.push(u),
      origin: "https://home.example",
      crypto,
      pollMs: 60_000,
      now: () => at.now,
    });
    r.setAccount(account);
    r.setEnabled(true);
    return r;
  };
  const r = open();
  r.add(A);
  await r.signIn("a.example");
  const back = new URL(new URL(opened[0] ?? "").searchParams.get("app_redirect") ?? "");
  back.searchParams.set("code", "code-a");
  await finishSignIn(r, back.href, "Cadenza web", "o_1");
  r.start();
  return { at, calls, data, open, r };
}

const settled = (data: Map<string, string>) => vi.waitFor(() => expect(data.has(OWED)).toBe(false));

describe("signing out of a source", () => {
  it("ends the sign-in at once and leaves nothing behind when the source answers", async () => {
    const { calls, data, r } = await browser();
    await r.signOut("a.example");
    expect(calls).toEqual(["logout Bearer a1"]);
    expect([...data.keys()].filter((k) => k.includes("token") || k === OWED)).toEqual([]);
    r.stop();
  });

  it("while it is away ends the sign-in on the next visit of the same account", async () => {
    const { at, calls, data, open, r } = await browser();
    at.away = true;
    await r.signOut("a.example");
    r.stop();
    expect(r.getState().sources[0]?.status).toBe("signed-out");
    expect(data.has("cadenza.source-token.a.example")).toBe(false);

    at.away = false;
    const later = open();
    later.start();
    await settled(data);
    later.stop();
    expect(calls).toEqual(["refresh r1", "logout Bearer a2"]);
  });

  it("while it is away leaves nothing of the sign-in once another account signs in", async () => {
    const { at, calls, data, open, r } = await browser();
    at.away = true;
    r.resetSession();
    await new Promise((ok) => setTimeout(ok, 0));
    expect(data.get(OWED)).toContain('"r1"');

    at.away = false;
    const later = open("o_2");
    expect(data.has(OWED)).toBe(false);
    later.start();
    await new Promise((ok) => setTimeout(ok, 0));
    later.stop();
    expect(calls).toEqual([]);
  });

  it("on its way when another account signs in is not kept again", async () => {
    const { at, data, open, r } = await browser();
    at.logout = 503;
    const out = r.signOut("a.example");
    open("o_2");
    await out;
    r.retrySignOuts();
    await new Promise((ok) => setTimeout(ok, 0));
    r.stop();
    expect(data.has(OWED)).toBe(false);
  });

  it("deletes what was written for it at once, without waiting for the source's answer", async () => {
    const { r } = await browser();
    words.keep("a.example", "draft", "s1", "not saved yet");
    expect(hasUnsaved()).toBe(true);
    const done = r.signOut("a.example");
    expect(hasUnsaved()).toBe(false);
    await done;
    r.stop();
  });

  it("while it is away ends the sign-in when the browser is back online, also of a removed source", async () => {
    const { at, calls, data, r } = await browser();
    at.away = true;
    await r.remove("a.example");
    at.away = false;
    r.retrySignOuts();
    await settled(data);
    r.stop();
    expect(calls).toEqual(["refresh r1", "logout Bearer a2"]);
  });

  it("by leaving the home account is owed to a source that is away too", async () => {
    const { at, calls, data, open, r } = await browser();
    at.away = true;
    r.resetSession();
    expect(data.has("cadenza.source-token.a.example")).toBe(false);
    await new Promise((ok) => setTimeout(ok, 0));
    at.away = false;
    const later = open();
    later.start();
    await settled(data);
    later.stop();
    expect(calls).toEqual(["refresh r1", "logout Bearer a2"]);
  });

  it("is tried again after a failure or too many attempts, with the newest refresh token", async () => {
    const { at, calls, data, r } = await browser();
    at.logout = 503;
    await r.signOut("a.example");
    r.retrySignOuts();
    await vi.waitFor(() => expect(data.get(OWED)).toContain('"r2"'));
    at.refresh = 429;
    r.retrySignOuts();
    await vi.waitFor(() => expect(calls.at(-1)).toBe("refresh r2"));
    [at.logout, at.refresh] = [204, 200];
    r.retrySignOuts();
    await settled(data);
    r.stop();
    expect(calls).toEqual(["logout Bearer a1", "refresh r1", "logout Bearer a2", "refresh r2", "refresh r2", "logout Bearer a3"]);
  });

  it.each(["logout", "refresh"] as const)("stays owed while a proxy answers its %s with 404, and is sent again", async (call) => {
    const { at, data, r } = await browser();
    at.away = true;
    await r.signOut("a.example");
    at.away = false;
    at[call] = 404;
    r.retrySignOuts();
    await new Promise((ok) => setTimeout(ok, 0));
    expect(data.has(OWED)).toBe(true);
    at[call] = call === "logout" ? 204 : 200;
    r.retrySignOuts();
    await settled(data);
    r.stop();
  });

  it("is dropped after 30 days of nothing but 404, without another call", async () => {
    const { at, calls, data, r } = await browser();
    at.logout = 404;
    await r.signOut("a.example");
    at.refresh = 404;
    at.now += 29 * DAY;
    r.retrySignOuts();
    await vi.waitFor(() => expect(calls).toEqual(["logout Bearer a1", "refresh r1"]));
    await new Promise((ok) => setTimeout(ok, 0));
    expect(data.has(OWED)).toBe(true);
    at.now += DAY + 1;
    r.retrySignOuts();
    await settled(data);
    r.stop();
    expect(calls).toHaveLength(2);
  });

  it("is over when the source refuses the refresh token", async () => {
    const { at, data, r } = await browser();
    at.away = true;
    await r.signOut("a.example");
    [at.away, at.refresh] = [false, 401];
    r.retrySignOuts();
    await settled(data);
    r.stop();
  });

  it("uses a refresh token once when two tabs try at the same time", async () => {
    const { at, calls, data, open, r } = await browser();
    at.away = true;
    await r.signOut("a.example");
    at.away = false;
    const tab = open();
    r.retrySignOuts();
    tab.retrySignOuts();
    await settled(data);
    await new Promise((ok) => setTimeout(ok, 0));
    r.stop();
    expect(calls).toEqual(["refresh r1", "logout Bearer a2"]);
  });

  it("is dropped without a call after 30 days, and when web sources turn off", async () => {
    const first = await browser();
    first.at.away = true;
    await first.r.signOut("a.example");
    first.at.away = false;
    first.at.now += 30 * DAY + 1;
    first.r.retrySignOuts();
    await settled(first.data);
    expect(first.calls).toEqual([]);

    const second = await browser();
    second.at.away = true;
    await second.r.signOut("a.example");
    expect(second.data.has(OWED)).toBe(true);
    second.r.setEnabled(false);
    expect(second.data.has(OWED)).toBe(false);
  });

  it("ignores a damaged list", async () => {
    const { calls, data, r } = await browser();
    for (const bad of ["{broken", "{}", "[null]", '[{"url":"https://a.example"}]']) {
      data.set(OWED, bad);
      r.retrySignOuts();
    }
    r.stop();
    expect(calls).toEqual([]);
  });
});
