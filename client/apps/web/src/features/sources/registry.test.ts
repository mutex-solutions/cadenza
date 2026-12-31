import { describe, expect, it, onTestFinished, vi } from "vitest";
import { NO_FILTERS } from "@cadenza/app-state";
import { type TokenShelf } from "@cadenza/app-state/web";
import { Toaster } from "@cadenza/ui-web";
import { SourceRegistry } from "./registry.ts";
import { CALLBACK_PATH } from "./sourcesStart.ts";
import { signInBlock, sourceFilters, statusOf } from "./sourceModel.ts";
import { finishSignIn } from "./finish.ts";
import { forgottenMark, keepUnsentNote, unsentNotes } from "../../app/keptNotes.ts";
import { words } from "../../app/unsentStore.ts";

interface Sent {
  url: string;
  auth: string | null;
  body: unknown;
  redirect?: RequestRedirect;
}

const A = "https://a.example";
const B = "https://b.example";
const HOME = "https://home.example";

/** Two fake servers. Each mints tokens named after itself and answers the library with its needs. The first request to lost gets no answer. */
function servers(opts: { down?: Set<string>; needs?: Record<string, number>; me?: string; events?: object[]; lost?: string } = {}) {
  const sent: Sent[] = [];
  let n = 0;
  let polls = 0;
  const fn = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = new URL(String(input));
    const auth = new Headers(init.headers).get("Authorization");
    const body = typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
    sent.push({ url: url.href, auth, body, redirect: init.redirect });
    const once = url.pathname === opts.lost && sent.filter((c) => new URL(c.url).pathname === opts.lost).length === 1;
    if (once || opts.down?.has(url.origin)) throw new TypeError("Failed to fetch");
    const host = url.hostname.split(".")[0] ?? "";
    const json = (v: unknown, status = 200) => new Response(JSON.stringify(v), { status });
    switch (url.pathname) {
      case "/api/v1/auth/app/token":
        n++;
        return json({ access_token: `${host}-access-${n}`, refresh_token: `${host}-refresh-${n}`, expires: 9e12 });
      case "/api/v1/library":
        if (auth !== `Bearer ${host}-access-${n}` && !auth?.startsWith(`Bearer ${host}-`)) {
          return json({ error: { kind: "unauthorized", message: "Sign in" } }, 401);
        }
        return json({
          items: [],
          counts: { total: 3, needs_you: opts.needs?.[host] ?? 0, starred: 0, clients: [], agents: [], authors: [] },
        });
      case "/api/v1/version":
        if (host === "web") return new Response("<html>a website</html>", { status: 200 });
        return json({ api: 1, mode: "public", web_sources: false });
      case "/api/v1/me":
        return opts.me ? json({ owner_id: opts.me }) : json({}, 404);
      case "/api/v1/threads":
        return json({ threads: [] });
      case "/api/v1/events":
        // The first answer only says where the feed is: what comes after it is news.
        return json(polls++ ? { events: opts.events ?? [], last: 1 } : { events: [], last: 0 });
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
  r.setAccount("o_1");
  return { r, opened, net, shelf: s };
}

/** Signs in to a source the way the callback page does. */
async function signIn(r: SourceRegistry, opened: string[], id: string) {
  await r.signIn(id);
  const u = new URL(opened[opened.length - 1] ?? "");
  const back = new URL(u.searchParams.get("app_redirect") ?? "");
  back.searchParams.set("code", `code-${id}`);
  return finishSignIn(r, back.href, "Cadenza web", "o_1");
}

/** Starts a sign-in and returns the address the source sends the browser back to. */
async function started(r: SourceRegistry, opened: string[], id: string) {
  await r.signIn(id);
  const back = new URL(new URL(opened[opened.length - 1] ?? "").searchParams.get("app_redirect") ?? "");
  back.searchParams.set("code", `code-${id}`);
  return back.href;
}

describe("SourceRegistry: a server whose library got no answer the first time", () => {
  it("is asked for it again, once, as its changes can be followed", async () => {
    const { r, opened, net } = registry(servers({ lost: "/api/v1/library" }));
    r.setEnabled(true);
    r.add(A);
    await signIn(r, opened, "a.example");
    await r.start();
    const library = () => r.scope("a.example")?.library.getState();
    await vi.waitFor(() => expect(library()?.counts?.total).toBe(3));
    expect(library()?.error).toBeUndefined();
    expect(net.sent.filter((c) => c.url.startsWith(`${A}/api/v1/library`))).toHaveLength(2);
    r.stop();
  });
});

describe("SourceRegistry: sign-ins belong to one home account", () => {
  it("won't redeem a sign-in started by another home account, nor keep the old account's list", async () => {
    const { r, opened, net, shelf: s } = registry();
    r.setEnabled(true);
    r.add(A);
    const back = await started(r, opened, "a.example");
    await expect(finishSignIn(r, back, "x", "o_2")).rejects.toThrow(/someone else/);
    expect(net.sent.some((c) => c.url.endsWith("/api/v1/auth/app/token"))).toBe(false);
    expect(s.data.has("cadenza.source-token.a.example")).toBe(false);
    expect(s.data.has("cadenza.sources")).toBe(false);
    expect(r.getState().sources).toEqual([]);
  });

  it("won't redeem while web sources are off, and a sign-in is used once", async () => {
    const { r, opened, net } = registry();
    r.setEnabled(true);
    r.add(A);
    const back = await started(r, opened, "a.example");
    r.setEnabled(false);
    await expect(finishSignIn(r, back, "x", "o_1")).rejects.toThrow();
    r.setEnabled(true);
    await expect(finishSignIn(r, back, "x", "o_1")).rejects.toThrow(/expired/);
    expect(net.sent.some((c) => c.url.endsWith("/api/v1/auth/app/token"))).toBe(false);
  });

  it("drops a sign-in older than ten minutes", async () => {
    let now = 1_000_000;
    const s = shelf();
    const net = servers();
    const opened: string[] = [];
    const r = new SourceRegistry({
      shelf: s,
      fetch: net.fetch,
      assign: (u) => opened.push(u),
      origin: HOME,
      crypto,
      pollMs: 60_000,
      now: () => now,
    });
    r.setAccount("o_1");
    r.setEnabled(true);
    r.add(A);
    const back = await started(r, opened, "a.example");
    now += 11 * 60_000;
    await expect(finishSignIn(r, back, "x", "o_1")).rejects.toThrow(/expired/);
  });

  it("signing out of home forgets every source token, even one missing from the list, and tells the sources", async () => {
    const data = new Map<string, string>();
    const store = {
      data,
      get length() {
        return data.size;
      },
      key: (i: number) => [...data.keys()][i] ?? null,
      getItem: (k: string) => data.get(k) ?? null,
      setItem: (k: string, v: string) => void data.set(k, v),
      removeItem: (k: string) => void data.delete(k),
    };
    const { r, opened, net } = registry(servers(), store);
    r.setEnabled(true);
    r.add(A);
    await signIn(r, opened, "a.example");
    r.start();
    data.set("cadenza.source-token.orphan.example", "r");
    await r.scope("a.example")?.library.reload();
    r.resetSession();
    expect([...data.keys()].filter((k) => k.startsWith("cadenza.source-token."))).toEqual([]);
    const out = net.sent.find((c) => c.url === `${A}/api/v1/auth/logout`);
    expect(out?.auth?.startsWith("Bearer a-access-")).toBe(true);
    // The same account keeps its list; another one starts empty.
    r.setAccount("o_1");
    expect(r.getState().sources.map((v) => v.source.id)).toEqual(["a.example"]);
    r.setAccount("o_2");
    expect(r.getState().sources).toEqual([]);
  });

  it("loads no plain-http or path address from storage, and a re-added server starts signed out", () => {
    const s = shelf();
    s.data.set(
      "cadenza.sources",
      JSON.stringify([
        { id: "plain.example", url: "http://plain.example", name: "Plain", addedAt: 1 },
        { id: "a.example", url: A, name: "A", addedAt: 1 },
      ]),
    );
    const { r } = registry(servers(), s);
    r.setEnabled(true);
    expect(r.getState().sources.map((v) => v.source.id)).toEqual(["a.example"]);
    s.data.set("cadenza.source-token.b.example", "stale");
    expect(r.add(B).ok).toBe(true);
    expect(s.data.has("cadenza.source-token.b.example")).toBe(false);
  });
});

describe("SourceRegistry: a search goes only to the sources shown", () => {
  it("with one source picked, the others never get the search; All sends it to every one", async () => {
    const net = servers();
    const { r, opened } = registry(net);
    r.setEnabled(true);
    r.add(A);
    r.add(B);
    await signIn(r, opened, "a.example");
    await signIn(r, opened, "b.example");
    r.start();
    onTestFinished(() => r.stop());
    r.setOnly("a.example");
    r.follow({ ...NO_FILTERS, q: "secret" }, "client");
    const searched = (origin: string) => net.sent.some((c) => c.url.startsWith(`${origin}/api/v1/library`) && c.url.includes("secret"));
    await vi.waitFor(() => expect(searched(A)).toBe(true));
    expect(searched(B)).toBe(false);
    r.setOnly(null);
    await vi.waitFor(() => expect(searched(B)).toBe(true));
  });
});

describe("SourceRegistry: how many match a search", () => {
  it("does not count the last page of an offline source as matches for a new agent", async () => {
    const net = servers();
    const answer = net.fetch;
    net.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).includes("agent=codex")) throw new TypeError("offline");
      if (!String(input).includes("/api/v1/library")) return answer(input, init);
      return Response.json({ items: [], counts: { total: 2, matching: 2, needs_you: 0, starred: 0, agents: ["codex"] } });
    }) as typeof fetch;
    const { r, opened } = registry(net);
    r.setEnabled(true);
    r.add(A);
    await signIn(r, opened, "a.example");
    r.start();
    onTestFinished(() => r.stop());
    const source = () => r.getState().sources[0];
    await vi.waitFor(() => expect(source()?.matching).toBe(2));
    r.follow({ ...NO_FILTERS, agent: "codex" }, "client");
    await vi.waitFor(() => expect(source()?.status).toBe("offline"));
    expect(source()?.matching).toBe(0);
  });

  it("says none until the source has answered this search", async () => {
    const net = servers();
    const slow: (() => void)[] = [];
    const answer = net.fetch;
    net.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).includes("q=second")) await new Promise<void>((go) => slow.push(go));
      const res = await answer(input, init);
      if (!String(input).includes("/api/v1/library")) return res;
      return new Response(
        JSON.stringify({ items: [], counts: { total: 9, matching: 4, needs_you: 0, starred: 0, clients: [], agents: [], authors: [] } }),
      );
    }) as typeof fetch;
    const { r, opened } = registry(net);
    r.setEnabled(true);
    r.add(A);
    await signIn(r, opened, "a.example");
    r.start();
    onTestFinished(() => r.stop());
    const matching = () => r.getState().sources[0]?.matching;
    r.follow({ ...NO_FILTERS, q: "first" }, "client");
    await vi.waitFor(() => expect(matching()).toBe(4));
    r.follow({ ...NO_FILTERS, q: "second" }, "client");
    await vi.waitFor(() => expect(slow.length).toBeGreaterThan(0));
    expect(matching()).toBe(0);
    slow.forEach((go) => go());
    await vi.waitFor(() => expect(matching()).toBe(4));
  });
});

describe("SourceRegistry", () => {
  it("calls this server Home, and Cadenza Hosted on the hosted service, until it is renamed", () => {
    expect(registry().r.getState().homeName).toBe("Home");
    const hosted = (s = shelf()) =>
      new SourceRegistry({ shelf: s, fetch: servers().fetch, assign: () => {}, origin: "https://cadenza.mutex.solutions", crypto });
    const r = hosted();
    expect(r.getState().homeName).toBe("Cadenza Hosted");
    r.setAccount("o_1");
    expect(r.getState().homeName).toBe("Cadenza Hosted");
    const kept = shelf();
    expect(hosted(kept).rename("home", "Studio")).toBeUndefined();
    expect(hosted(kept).getState().homeName).toBe("Studio");
    // Another account signing in starts from the default name again.
    const next = hosted(kept);
    next.setAccount("o_1");
    next.setAccount("o_2");
    expect(next.getState().homeName).toBe("Cadenza Hosted");
  });
  it("adds a server, refuses itself and duplicates, and keeps nothing when web sources are off", () => {
    const { r } = registry();
    expect(r.add(A)).toEqual({ ok: false, error: "This server doesn't let its web app add other servers." });
    r.setEnabled(true);
    expect(r.add(A).ok).toBe(true);
    expect(r.add(A)).toEqual({ ok: false, error: "That source is already in your list." });
    expect(r.add(HOME)).toEqual({ ok: false, error: "That's this server." });
    expect(r.getState().sources.map((v) => [v.source.id, v.status])).toEqual([["a.example", "signed-out"]]);
  });

  it("refuses Cadenza Hosted as a source when this server has it turned off", async () => {
    const { r } = registry();
    r.setEnabled(true, "team", true);
    const off = "This server has Cadenza Hosted turned off.";
    expect(await r.check("cadenza.mutex.solutions")).toEqual({ error: off });
    expect(r.add("https://cadenza.mutex.solutions")).toEqual({ ok: false, error: off });
    expect(r.add(A).ok).toBe(true);
    r.setEnabled(true, "team", false);
    expect(r.add("https://cadenza.mutex.solutions").ok).toBe(true);
  });

  it("asks an address whether it is a Cadenza server before adding it, so a typo never leaves the tab", async () => {
    const { r } = registry(servers({ down: new Set(["https://hello"]) }));
    r.setEnabled(true);
    expect(await r.check("hello")).toEqual({ error: "Can't reach hello. Check the address and that the server is running." });
    expect(await r.check("web.example")).toEqual({ error: "web.example isn't a Cadenza server." });
    expect(await r.check(HOME)).toEqual({ error: "That's this server." });
    expect(await r.check(A)).toEqual({ mode: "public" });
    expect(r.getState().sources).toEqual([]);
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
    const redeem = net.sent.find((c) => c.url === `${A}/api/v1/auth/app/token`);
    expect(redeem?.body).toMatchObject({ grant: "authorization_code", code: "code-a.example", device_name: "Cadenza web" });
    expect((redeem?.body as { verifier: string }).verifier).toHaveLength(43);
    expect(redeem?.redirect).toBe("error");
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
    await expect(finishSignIn(r, back.href, "x", "o_1")).rejects.toThrow("didn't come from this app");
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

  it("words outlast a list that went with the home server: added again, the source has them for the same person only", async () => {
    localStorage.clear();
    const opts: Parameters<typeof servers>[0] = { me: "ana" };
    const { r, opened } = registry(servers(opts));
    r.setEnabled(true);
    const again = async (me: string) => {
      opts.me = me;
      r.forgetDevice();
      r.setAccount("o_1");
      r.add(A);
      await signIn(r, opened, "a.example");
      return words.read("a.example", "answer", "q1");
    };
    await again("ana");
    words.keep("a.example", "answer", "q1", "Ana's note");
    expect(await again("ana")).toBe("Ana's note");
    expect(await again("ben")).toBeNull();
  });

  it("keeps words not sent for the person who comes back to a source, until they sign out or someone else signs in", async () => {
    localStorage.clear();
    const opts: Parameters<typeof servers>[0] = { me: "ana" };
    const net = servers(opts);
    const { r, opened } = registry(net);
    r.setEnabled(true);
    r.add(A);
    r.add(B);
    const write = () => {
      for (const id of ["a.example", "b.example"]) words.keep(id, "answer", "q1", "Ana's note");
    };
    const kept = (id: string) => words.read(id, "answer", "q1");
    const back = () => signIn(r, opened, "a.example");
    await back();
    write();
    r.tokens.clear("a.example"); // the sign-in ran out
    await back();
    expect(net.sent.filter((c) => c.url === `${A}/api/v1/me`).at(-1)).toMatchObject({
      auth: expect.stringMatching(/^Bearer a-access-/),
      redirect: "error",
    });
    expect(kept("a.example")).toBe("Ana's note");
    opts.me = "ben";
    await back();
    expect(kept("a.example")).toBeNull();
    write();
    opts.me = undefined; // the source doesn't say who
    await back();
    expect(kept("a.example")).toBeNull();
    write();
    await r.signOut("a.example");
    expect(kept("a.example")).toBeNull();
    expect(kept("b.example")).toBe("Ana's note");
    r.setEnabled(false);
    expect(kept("b.example")).toBeNull();
    r.stop();
  });

  it("tells when more needs you on a source", async () => {
    const needs = { a: 1 };
    const net = servers({ needs });
    const toaster = new Toaster();
    const says = vi.spyOn(toaster, "show");
    const s = shelf();
    const r = new SourceRegistry({
      shelf: s,
      fetch: net.fetch,
      assign: vi.fn(),
      origin: HOME,
      crypto,
      pollMs: 60_000,
      toaster,
    });
    r.setEnabled(true);
    r.add(A);
    s.setItem("cadenza.source-token.a.example", "a-refresh-0");
    r.start();
    await r.scope("a.example")?.library.reload();
    needs.a = 3;
    await r.scope("a.example")?.library.reload();
    expect(says.mock.calls).toEqual([["3 need you on A"]]);
    r.stop();
  });

  it("passes a source's changes on, with the client that talks to it", async () => {
    const heard: { client: unknown; kind: string; id: string }[] = [];
    const s = shelf();
    const net = servers({ events: [{ seq: 1, kind: "copy.shared", ref: "c1", at: 1 }] });
    const r = new SourceRegistry({
      shelf: s,
      fetch: net.fetch,
      assign: () => undefined,
      origin: HOME,
      crypto,
      pollMs: 20,
      onEvent: (client, e, id) => heard.push({ client, kind: e.kind, id }),
    });
    r.setEnabled(true);
    r.add(A);
    s.setItem("cadenza.source-token.a.example", "a-refresh-0");
    r.start();
    await vi.waitFor(() => expect(heard[0]).toEqual({ client: r.scope("a.example")?.client, kind: "copy.shared", id: "a.example" }));
    r.stop();
  });

  it("takes the new mark off what you read on another device of a source, unless it changed since, and tells no screen", async () => {
    const heard: string[] = [];
    const net = servers();
    const row = (id: string, updated_at: number) => ({ id, updated_at, unread: true, groups: { client: "yours", author: "yours" } });
    let events: object[] = [];
    const asked: string[] = [];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      const { pathname } = new URL(String(input));
      if (pathname !== "/api/v1/events") asked.push(pathname);
      if (pathname === "/api/v1/library") return Response.json({ items: [row("t_1", 5), row("t_2", 6)] });
      if (pathname === "/api/v1/events" && events.length) return Response.json({ events, last: 2 });
      return net.fetch(input, init);
    };
    const s = shelf();
    const r = new SourceRegistry({
      shelf: s,
      fetch,
      assign: () => undefined,
      origin: HOME,
      crypto,
      pollMs: 20,
      onEvent: (_client, e) => heard.push(e.kind),
    });
    r.setEnabled(true);
    r.add(A);
    s.setItem("cadenza.source-token.a.example", "a-refresh-0");
    r.start();
    const scope = await vi.waitFor(() => r.scope("a.example") ?? expect.fail("not connected"));
    const unread = () => scope.library.getState().items.map((i) => !!i.unread);
    await vi.waitFor(() => expect(unread()).toEqual([true, true]));
    asked.length = 0;
    events = [5, 5].map((at, i) => ({ seq: i + 1, kind: "device.changed", ref: `t_${i + 1}`, at }));
    await vi.waitFor(() => expect(unread()).toEqual([false, true]));
    expect(heard).toEqual([]);
    expect(asked).toEqual([]);
    r.stop();
  });

  it("shows a note written here on another source without the New button", async () => {
    const net = servers();
    let items: object[] = [{ id: "t1", updated_at: 1, groups: { client: "yours", author: "yours" } }];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      const { pathname } = new URL(String(input));
      if (pathname === "/api/v1/library") return Response.json({ items });
      if (pathname.endsWith("/publish")) return Response.json({ artifact_id: "note", post_id: "p1", version: 1 });
      return net.fetch(input, init);
    };
    const s = shelf();
    const { r } = registry({ ...net, fetch }, s);
    r.setEnabled(true);
    r.add(A);
    s.setItem("cadenza.source-token.a.example", "a-refresh-0");
    r.start();
    const scope = await vi.waitFor(() => r.scope("a.example") ?? expect.fail("not connected"));
    await vi.waitFor(() => expect(scope.library.getState().ready).toBe(true));
    items = [{ id: "note", updated_at: 2, groups: { client: "yours", author: "yours" } }, ...items];
    await scope.client.call("draft-publish", { params: { id: "d1" }, query: { keep: true } });
    await vi.waitFor(() => expect(scope.library.getState().items.map((i) => i.id)).toEqual(["note", "t1"]));
    expect(scope.library.getState().view.waiting).toEqual([]);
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
    const base = { ready: true };
    expect(statusOf(false, base)).toBe("signed-out");
    expect(statusOf(true, base)).toBe("ok");
    expect(statusOf(true, { ...base, ready: false })).toBe("loading");
  });
});

describe("a page opened by plain http on the network", () => {
  const LAN = "http://192.168.1.20:8080";
  const said =
    "A page opened by plain http:// can't sign in to another source. Open Cadenza by its https:// address, or at http://localhost on the computer it runs on.";

  it("can sign in elsewhere only from https or this computer", () => {
    for (const ok of ["https://cadenza.example", "http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080", "not an address"]) {
      expect(signInBlock(ok)).toBe("");
    }
    for (const blocked of [LAN, "http://172.17.0.1:18803", "http://nas.local"]) expect(signInBlock(blocked)).toBe(said);
  });

  function onLan(s = shelf()) {
    const opened: string[] = [];
    const errors: string[] = [];
    const net = servers();
    const r = new SourceRegistry({
      shelf: s,
      fetch: net.fetch,
      assign: (url) => opened.push(url),
      origin: LAN,
      crypto,
      onSignInError: (m) => errors.push(m),
    });
    r.setAccount("o_1");
    r.setEnabled(true);
    return { r, opened, errors, net, shelf: s };
  }

  it("says what to do instead of adding a source it could never sign in to", async () => {
    const { r, net } = onLan();
    expect(r.noSignIn).toBe(said);
    expect(await r.check(A)).toEqual({ error: said });
    expect(net.sent).toEqual([]);
    expect(r.add(A)).toEqual({ ok: false, error: said });
    expect(r.getState().sources).toEqual([]);
  });

  it("says so when a source kept here is asked to sign in, and goes nowhere", async () => {
    const s = shelf();
    s.setItem("cadenza.sources", JSON.stringify([{ id: "a.example", name: "A", url: A, addedAt: 1 }]));
    const { r, opened, errors } = onLan(s);
    await r.signIn("a.example");
    expect(errors).toEqual([said]);
    expect(opened).toEqual([]);
    expect(r.takePending()).toBeNull();
  });

  it("signs in as before from https", async () => {
    const { r, opened } = registry();
    r.setEnabled(true);
    expect(r.noSignIn).toBe("");
    r.add(A);
    await r.signIn("a.example");
    expect(opened).toHaveLength(1);
  });
});

describe("canvas text kept here for a source that never got it", () => {
  const note = (scope: string) => ({ scope, note: "a:t_1", kept: { text: "unsent" }, at: 1 });
  const signedIn = async () => {
    localStorage.clear();
    const opts: Parameters<typeof servers>[0] = { me: "o_ana" };
    const made = registry(servers(opts));
    made.r.setEnabled(true);
    made.r.add(A);
    await signIn(made.r, made.opened, "a.example");
    made.r.start();
    keepUnsentNote("e1", note("a.example"));
    keepUnsentNote("e2", note("b.example"));
    return { ...made, opts };
  };

  it.each(["signOut", "remove"] as const)("goes on %s, and an editor still open there stops; other sources' stays", async (how) => {
    const { r } = await signedIn();
    const [here, there] = [forgottenMark("a.example"), forgottenMark("b.example")];
    await r[how]("a.example");
    r.stop();
    expect(unsentNotes("a.example")).toEqual([]);
    expect(forgottenMark("a.example")).not.toBe(here);
    expect(unsentNotes("b.example")).toHaveLength(1);
    expect(forgottenMark("b.example")).toBe(there);
  });

  it("waits for the same person to sign in again, and goes when it is somebody else", async () => {
    const { r, opened, opts } = await signedIn();
    await signIn(r, opened, "a.example");
    expect(unsentNotes("a.example")).toHaveLength(1);
    opts.me = "o_ben";
    await signIn(r, opened, "a.example");
    r.stop();
    expect(unsentNotes("a.example")).toEqual([]);
    expect(unsentNotes("b.example")).toHaveLength(1);
  });

  it("goes when the source can't say who signed in: it may be anyone", async () => {
    const { r, opened, opts } = await signedIn();
    opts.me = undefined;
    await signIn(r, opened, "a.example");
    r.stop();
    expect(unsentNotes("a.example")).toEqual([]);
  });
});
