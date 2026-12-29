import { describe, expect, it } from "vitest";
import { endOwedSignOuts, oweSignOut, unreached } from "./owedSignOuts";
import type { SecureStoreLike } from "./session";
import { createSourceStore, type SourceToken } from "./sourceStore";
import { ApiError } from "@cadenza/app-transport";

const URL_A = "https://a.example.com";
const DAY = 24 * 60 * 60 * 1000;
const PASSWORD: SourceToken = { kind: "password", token: "tok-a" };

function memStore(): SecureStoreLike & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  };
}

/** A server that answers each call with what answer gives, or is out of reach when it throws; calls are noted. */
function server(answer: (path: string, bearer: string) => Response) {
  const calls: string[] = [];
  const fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input).replace(URL_A, "");
    const bearer = ((init?.headers ?? {}) as Record<string, string>).Authorization ?? "";
    calls.push(`${path} ${bearer}`.trim());
    return answer(path, bearer);
  }) as typeof globalThis.fetch;
  return { fetch, calls };
}

const offline = (): Response => {
  throw new TypeError("no network");
};

describe("a sign-out the server did not hear of", () => {
  it("is ended with its own token once the server answers, and then forgotten", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    expect(await store.owedSignOuts()).toEqual([{ url: URL_A, token: PASSWORD, since: 1000 }]);

    const away = server(offline);
    await endOwedSignOuts(store, { fetch: away.fetch, now: () => 2000 });
    expect(away.calls).toEqual(["/api/v1/auth/logout Bearer tok-a"]);
    expect(await store.owedSignOuts()).toHaveLength(1);

    // A new store reads it from the phone: it outlives the app.
    const later = createSourceStore(mem);
    const back = server(() => new Response(null, { status: 204 }));
    await endOwedSignOuts(later, { fetch: back.fetch, now: () => 3000 });
    expect(back.calls).toEqual(["/api/v1/auth/logout Bearer tok-a"]);
    expect(await later.owedSignOuts()).toEqual([]);
    expect([...mem.data.keys()]).toEqual([]);

    await endOwedSignOuts(later, { fetch: back.fetch, now: () => 4000 });
    expect(back.calls).toHaveLength(1);
  });

  it("is forgotten when the server says the sign-in is over, and kept while the server fails", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    await endOwedSignOuts(store, { fetch: server(() => new Response("{}", { status: 503 })).fetch, now: () => 2000 });
    expect(await store.owedSignOuts()).toHaveLength(1);
    await endOwedSignOuts(store, { fetch: server(() => new Response("{}", { status: 401 })).fetch, now: () => 2000 });
    expect(await store.owedSignOuts()).toEqual([]);
  });

  it("is dropped without a call after 30 days, when no sign-in is left to end", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    const s = server(offline);
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 1000 + 30 * DAY });
    expect(await store.owedSignOuts()).toHaveLength(1);
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 1001 + 30 * DAY });
    expect(s.calls).toHaveLength(1);
    expect(await store.owedSignOuts()).toEqual([]);
  });

  it("of a phone approved in Local mode is still tried after 30 days: that sign-in lasts a year", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, { kind: "password", token: "tok", deviceId: "td_1" }, 0);
    const s = server(offline);
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 365 * DAY });
    expect(s.calls).toHaveLength(1);
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 365 * DAY + 1 });
    expect(s.calls).toHaveLength(1);
    expect(await store.owedSignOuts()).toEqual([]);
  });

  it("is kept when the server only says to try again later", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, { kind: "app", access: "old", refresh: "r1", expiresAt: 0 }, 0);
    const s = server(() => Response.json({ error: { kind: "rate_limited", message: "too many attempts" } }, { status: 429 }));
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 1000 });
    expect(await store.owedSignOuts()).toHaveLength(1);
  });

  it("keeps a token that was renewed on the way when the sign-out still did not arrive", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, { kind: "app", access: "old", refresh: "r1", expiresAt: 0 }, 1000);
    const s = server((path) => {
      if (path !== "/api/v1/auth/logout") return Response.json({ access_token: "new", refresh_token: "r2", expires: 900_000 });
      return offline();
    });
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 5000 });
    expect(s.calls.at(-1)).toBe("/api/v1/auth/logout Bearer new");
    expect((await store.owedSignOuts())[0]?.token).toMatchObject({ kind: "app", access: "new", refresh: "r2" });
  });

  it("keeps one owed while others were being ended", async () => {
    const store = createSourceStore(memStore());
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    const other: SourceToken = { kind: "password", token: "tok-b" };
    let owing: Promise<void> | undefined;
    const s = server(() => {
      owing = oweSignOut(store, URL_A, other, 1500);
      return new Response(null, { status: 204 });
    });
    await endOwedSignOuts(store, { fetch: s.fetch, now: () => 2000 });
    await owing;
    expect(await store.owedSignOuts()).toEqual([{ url: URL_A, token: other, since: 1500 }]);
  });

  it("is ended with its own token also when another came at the same moment", async () => {
    const store = createSourceStore(memStore());
    const other: SourceToken = { kind: "password", token: "tok-b" };
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    await oweSignOut(store, URL_A, other, 1000);
    await endOwedSignOuts(store, { fetch: server(offline).fetch, now: () => 2000 });
    expect((await store.owedSignOuts()).map((o) => o.token)).toEqual([PASSWORD, other]);
    // One goes through, the other not yet.
    const half = server((_, bearer) => (bearer === "Bearer tok-a" ? new Response(null, { status: 204 }) : offline()));
    await endOwedSignOuts(store, { fetch: half.fetch, now: () => 3000 });
    expect((await store.owedSignOuts()).map((o) => o.token)).toEqual([other]);
    const back = server(() => new Response(null, { status: 204 }));
    await endOwedSignOuts(store, { fetch: back.fetch, now: () => 4000 });
    expect(back.calls).toEqual(["/api/v1/auth/logout Bearer tok-b"]);
    expect(await store.owedSignOuts()).toEqual([]);
  });

  it("ignores a damaged list", async () => {
    const mem = memStore();
    const store = createSourceStore(mem);
    await oweSignOut(store, URL_A, PASSWORD, 1000);
    const key = [...mem.data.keys()][0] ?? "";
    for (const bad of ["{broken", "{}", '[{"url":"https://a.example.com","since":1}]', "[null]"]) {
      mem.data.set(key, bad);
      expect(await store.owedSignOuts()).toEqual([]);
    }
  });
});

it("tells a call that never reached the server from one the server answered", () => {
  expect(unreached(new TypeError("no network"))).toBe(true);
  expect(unreached(new ApiError("internal", "offline", 0))).toBe(true);
  expect(unreached(new ApiError("internal", "bad gateway", 502))).toBe(true);
  expect(unreached(new ApiError("rate_limited", "too many attempts", 429))).toBe(true);
  expect(unreached(new ApiError("unauthorized", "signed out", 401))).toBe(false);
});
