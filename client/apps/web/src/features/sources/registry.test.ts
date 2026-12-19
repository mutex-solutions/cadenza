import { describe, expect, it, vi } from "vitest";
import { NO_FILTERS, type TokenShelf } from "@cadenza/app-state";
import { SourceRegistry, sourceFilters, statusOf, CALLBACK_PATH } from "./registry.ts";

interface Sent {
  url: string;
  auth: string | null;
  body: unknown;
}

const A = "https://a.example";
const B = "https://b.example";
const HOME = "https://home.example";

/** Two fake servers. Each mints tokens named after itself and answers the library with its needs. */
function servers(opts: { down?: Set<string>; needs?: Record<string, number> } = {}) {
  const sent: Sent[] = [];
  let n = 0;
  const fn = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = new URL(String(input));
    const auth = new Headers(init.headers).get("Authorization");
    const body = typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
    sent.push({ url: url.href, auth, body });
    if (opts.down?.has(url.origin)) throw new TypeError("Failed to fetch");
    const host = url.hostname.split(".")[0] ?? "";
    const json = (v: unknown, status = 200) => new Response(JSON.stringify(v), { status });
    switch (url.pathname) {
      case "/v1/auth/app/token":
        n++;
        return json({ access_token: `${host}-access-${n}`, refresh_token: `${host}-refresh-${n}`, expires: 9e12 });
      case "/v1/library":
        if (auth !== `Bearer ${host}-access-${n}` && !auth?.startsWith(`Bearer ${host}-`)) {
          return json({ error: { kind: "unauthorized", message: "Sign in" } }, 401);
        }
        return json({ items: [], counts: { total: 3, needs_you: opts.needs?.[host] ?? 0, starred: 0, machines: [] } });
      case "/v1/version":
        return json({ mode: "public", web_sources: false });
      case "/v1/events":
        return json({ events: [], last: 0 });
      default:
        return json({});
    }
  };
  return { fetch: fn as typeof fetch, sent };
}

function shelf(): TokenShelf & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v), removeItem: (k) => void data.delete(k) };
}

const crypto = {
  random: (n: number) => Uint8Array.from({ length: n }, (_, i) => i + 1),
  sha256: async (d: Uint8Array) => new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", Uint8Array.from(d))),
};

function registry(net = servers(), s = shelf()) {
  const opened: string[] = [];
  const r = new SourceRegistry({
    shelf: s,
    fetch: net.fetch,
    assign: (url) => opened.push(url),
    origin: HOME,
    crypto,
    pollMs: 60_000,
  });
  return { r, opened, net, shelf: s };
}

/** Signs in to a source the way the callback page does. */
async function signIn(r: SourceRegistry, opened: string[], id: string) {
  await r.signIn(id);
  const u = new URL(opened[opened.length - 1] ?? "");
  const back = new URL(u.searchParams.get("app_redirect") ?? "");
  back.searchParams.set("code", `code-${id}`);
  return r.finishSignIn(back.href, "Cadenza web");
}

describe("SourceRegistry", () => {
  it("adds a server, refuses itself and duplicates, and keeps nothing when web sources are off", () => {
    const { r } = registry();
    expect(r.add(A)).toEqual({ ok: false, error: "This server doesn't let its web app add other servers." });
    r.setEnabled(true);
    expect(r.add(A).ok).toBe(true);
    expect(r.add(A)).toEqual({ ok: false, error: "That source is already in your list." });
    expect(r.add(HOME)).toEqual({ ok: false, error: "That's this server." });
    expect(r.getState().sources.map((v) => [v.source.id, v.status])).toEqual([["a.example", "signed-out"]]);
  });

  it("signs in with PKCE through this app's callback page and keeps only the refresh token", async () => {
    const { r, opened, net, shelf: s } = registry();
    r.setEnabled(true);
    r.add(A);
    const id = await signIn(r, opened, "a.example");
    expect(id).toBe("a.example");
    const u = new URL(opened[0] ?? "");
    expect(u.origin + u.pathname).toBe(`${A}/signin`);
    expect(u.searchParams.get("app_redirect")?.startsWith(HOME + CALLBACK_PATH + "?state=")).toBe(true);
    const redeem = net.sent.find((c) => c.url === `${A}/v1/auth/app/token`);
    expect(redeem?.body).toMatchObject({ grant: "authorization_code", code: "code-a.example", device_name: "Cadenza web" });
    expect((redeem?.body as { verifier: string }).verifier).toHaveLength(43);
    expect(s.data.get("cadenza.source-token.a.example")).toBe("a-refresh-1");
    expect(s.data.has("cadenza.source-pending")).toBe(false);
    expect([...s.data.values()].some((v) => v.includes("access"))).toBe(false);
  });

  it("refuses a sign-in that comes back with another state", async () => {
    const { r, opened } = registry();
    r.setEnabled(true);
    r.add(A);
    await r.signIn("a.example");
    const back = new URL(new URL(opened[0] ?? "").searchParams.get("app_redirect") ?? "");
    back.searchParams.set("state", "forged");
    back.searchParams.set("code", "c");
    await expect(r.finishSignIn(back.href, "x")).rejects.toThrow("didn't come from this app");
  });

  it("never sends one source's token to another, and one source down leaves the others working", async () => {
    const down = new Set<string>();
    const net = servers({ down, needs: { a: 1, b: 2 } });
    const { r, opened } = registry(net);
    r.setEnabled(true);
    r.add(A);
    r.add(B);
    await signIn(r, opened, "a.example");
    await signIn(r, opened, "b.example");
    r.start();
    await Promise.all([r.scope("a.example")?.library.reload(), r.scope("b.example")?.library.reload()]);
    for (const c of net.sent) {
      if (!c.auth) continue;
      const host = new URL(c.url).hostname.split(".")[0];
      expect(c.auth.startsWith(`Bearer ${host}-`)).toBe(true);
    }
    expect(r.getState().sources.map((v) => [v.source.id, v.status, v.needs])).toEqual([
      ["a.example", "ok", 1],
      ["b.example", "ok", 2],
    ]);
    down.add(A);
    await r.scope("a.example")?.library.reload();
    await r.scope("b.example")?.library.reload();
    expect(r.getState().sources.map((v) => [v.source.id, v.status])).toEqual([
      ["a.example", "offline"],
      ["b.example", "ok"],
    ]);
    expect(r.getState().sources[0]?.lastOk).toBeTypeOf("number");
    r.stop();
  });

  it("signs out and removes one source on its own, and forgets every token when web sources turn off", async () => {
    const { r, opened, shelf: s } = registry();
    r.setEnabled(true);
    r.add(A);
    r.add(B);
    await signIn(r, opened, "a.example");
    await signIn(r, opened, "b.example");
    r.start();
    await r.signOut("a.example");
    expect(r.scope("a.example")).toBeUndefined();
    expect(r.scope("b.example")).toBeDefined();
    expect(s.data.has("cadenza.source-token.a.example")).toBe(false);
    expect(r.getState().sources.map((v) => v.status)).toEqual(["signed-out", expect.any(String)]);
    await r.remove("a.example");
    expect(r.getState().sources.map((v) => v.source.id)).toEqual(["b.example"]);
    r.setEnabled(false);
    expect([...s.data.keys()].filter((k) => k.startsWith("cadenza.source-token"))).toEqual([]);
    expect(r.getState()).toMatchObject({ enabled: false, sources: [] });
    r.stop();
  });

  it("tells when more needs you on a source", async () => {
    const needs = { a: 1 };
    const net = servers({ needs });
    const seen: string[] = [];
    const s = shelf();
    const r = new SourceRegistry({
      shelf: s,
      fetch: net.fetch,
      assign: vi.fn(),
      origin: HOME,
      crypto,
      pollMs: 60_000,
      onNeedsYou: (name, n) => seen.push(`${name}:${n}`),
    });
    r.setEnabled(true);
    r.add(A);
    s.setItem("cadenza.source-token.a.example", "a-refresh-0");
    r.start();
    await r.scope("a.example")?.library.reload();
    needs.a = 3;
    await r.scope("a.example")?.library.reload();
    expect(seen).toEqual(["A:3"]);
    r.stop();
  });

  it("gives other sources the search and chips, never this server's machine or session", () => {
    expect(sourceFilters({ ...NO_FILTERS, q: "plan", need: true, machine: "vm0", session: "s1" })).toEqual({
      ...NO_FILTERS,
      q: "plan",
      need: true,
    });
  });

  it("reads a status from a library", () => {
    const base = { filters: NO_FILTERS, groupBy: "machine" as const, items: [], ready: true, loading: false, loadingMore: false };
    expect(statusOf(false, base)).toBe("signed-out");
    expect(statusOf(true, base)).toBe("ok");
    expect(statusOf(true, { ...base, ready: false })).toBe("loading");
  });
});
