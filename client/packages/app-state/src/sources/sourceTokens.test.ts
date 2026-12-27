import { describe, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { SourceTokens } from "./sourceTokens.ts";
import type { TokenShelf } from "./tokenShelf.ts";

interface Sent {
  url: string;
  auth: string | null;
  body: unknown;
  credentials?: RequestCredentials;
}

/** A fake network: the token endpoint rotates refresh tokens, other calls answer {}. */
function net(opts: { refuse?: boolean } = {}) {
  const sent: Sent[] = [];
  let n = 0;
  const fn = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = String(input);
    const body = typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
    sent.push({ url, auth: new Headers(init.headers).get("Authorization"), body, credentials: init.credentials });
    if (url.endsWith("/api/v1/auth/app/token")) {
      if (opts.refuse) return new Response(JSON.stringify({ error: { kind: "unauthorized", message: "Signed out" } }), { status: 401 });
      n++;
      return new Response(JSON.stringify({ access_token: `a${n}`, refresh_token: `r${n}`, expires: 1_000_000 + n * 900_000 }));
    }
    return new Response("{}");
  };
  return { fetch: fn as typeof fetch, sent };
}

function shelf(): TokenShelf & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
    removeItem: (k) => void data.delete(k),
  };
}

/** What a source's client does with each request. */
const fetchOf =
  (t: SourceTokens, id: string, url: string): typeof fetch =>
  (input, init) =>
    t.session(id, url).fetch(input, init);

const A = "https://a.example";
const B = "https://b.example:8443";

describe("SourceTokens", () => {
  it("keeps the refresh token on the shelf and the access token in memory only", () => {
    const s = shelf();
    const t = new SourceTokens({ shelf: s, fetch: net().fetch });
    t.set("a.example", { access: "acc", refresh: "ref", expiresAt: 5 });
    expect(s.data.get("cadenza.source-token.a.example")).toBe("ref");
    expect([...s.data.values()]).not.toContain("acc");
    expect(t.token("a.example")).toBe("acc");
    expect(t.signedIn("a.example")).toBe(true);
    // a reload: only the refresh token survives
    const again = new SourceTokens({ shelf: s, fetch: net().fetch });
    expect(again.signedIn("a.example")).toBe(true);
    expect(again.token("a.example")).toBeNull();
  });

  it("refreshes a missing or expiring access token first, and rotates the refresh token", async () => {
    const s = shelf();
    const n = net();
    let now = 0;
    const t = new SourceTokens({ shelf: s, fetch: n.fetch, now: () => now });
    s.setItem("cadenza.source-token.a.example", "r0");
    const f = fetchOf(t, "a.example", A);
    await f(`${A}/api/v1/library`);
    expect(n.sent[0]?.body).toEqual({ grant: "refresh_token", refresh_token: "r0" });
    expect(n.sent[1]?.auth).toBe("Bearer a1");
    expect(s.data.get("cadenza.source-token.a.example")).toBe("r1");
    // still fresh: no refresh
    await f(`${A}/api/v1/me`);
    expect(n.sent).toHaveLength(3);
    // a minute before expiry: refresh with the new refresh token, never the old one
    now = 1_900_000 - 30_000;
    await f(`${A}/api/v1/me`);
    expect(n.sent[3]?.body).toEqual({ grant: "refresh_token", refresh_token: "r1" });
    expect(n.sent[4]?.auth).toBe("Bearer a2");
    expect(s.data.get("cadenza.source-token.a.example")).toBe("r2");
  });

  it("refreshes once when several calls need it at the same moment", async () => {
    const s = shelf();
    const n = net();
    const t = new SourceTokens({ shelf: s, fetch: n.fetch, now: () => 0 });
    s.setItem("cadenza.source-token.a.example", "r0");
    const f = fetchOf(t, "a.example", A);
    await Promise.all([f(`${A}/api/v1/library`), f(`${A}/api/v1/machines`), f(`${A}/api/v1/me`)]);
    expect(n.sent.filter((c) => c.url.endsWith("/token"))).toHaveLength(1);
    expect(n.sent.filter((c) => !c.url.endsWith("/token")).every((c) => c.auth === "Bearer a1")).toBe(true);
  });

  it("never sends one source's token to another origin", async () => {
    const s = shelf();
    const n = net();
    const t = new SourceTokens({ shelf: s, fetch: n.fetch, now: () => 0 });
    t.set("a.example", { access: "tokA", refresh: "refA", expiresAt: 9e12 });
    t.set("b.example:8443", { access: "tokB", refresh: "refB", expiresAt: 9e12 });
    const fa = fetchOf(t, "a.example", A);
    await fa(`${A}/api/v1/library`);
    await fa(`${B}/api/v1/library`, { headers: { Authorization: "Bearer tokA" } });
    await fa("https://a.example.evil.test/api/v1/library");
    await fetchOf(t, "b.example:8443", B)(`${B}/api/v1/library`);
    expect(n.sent.map((c) => [c.url, c.auth])).toEqual([
      [`${A}/api/v1/library`, "Bearer tokA"],
      [`${B}/api/v1/library`, null],
      ["https://a.example.evil.test/api/v1/library", null],
      [`${B}/api/v1/library`, "Bearer tokB"],
    ]);
    // no request ever carries cookies
    expect(n.sent.every((c) => c.credentials === "omit")).toBe(true);
  });

  it("replaces a token the caller set with the source's own", async () => {
    const n = net();
    const t = new SourceTokens({ shelf: shelf(), fetch: n.fetch, now: () => 0 });
    t.set("a.example", { access: "tokA", refresh: "refA", expiresAt: 9e12 });
    await fetchOf(t, "b.example:8443", B)(`${B}/api/v1/library`, { headers: { Authorization: "Bearer tokA" } });
    expect(n.sent[0]?.auth).toBeNull();
  });

  it("forgets a source on sign-out and when the server refuses its refresh token", async () => {
    const s = shelf();
    const changes: string[] = [];
    const t = new SourceTokens({ shelf: s, fetch: net({ refuse: true }).fetch, now: () => 0 });
    t.onChange((id) => changes.push(id));
    t.set("a.example", { access: "x", refresh: "y", expiresAt: 0 });
    t.set("b.example:8443", { access: "x", refresh: "y", expiresAt: 9e12 });
    const res = await fetchOf(t, "a.example", A)(`${A}/api/v1/library`);
    expect(res.status).toBe(401);
    expect(t.signedIn("a.example")).toBe(false);
    expect(t.signedIn("b.example:8443")).toBe(true);
    t.clear("b.example:8443");
    expect(s.data.size).toBe(0);
    expect(t.token("b.example:8443")).toBeNull();
    expect(changes).toEqual(["a.example", "b.example:8443", "a.example", "b.example:8443"]);
  });

  it("clearAll forgets every listed source", () => {
    const s = shelf();
    const t = new SourceTokens({ shelf: s, fetch: net().fetch });
    t.set("a", { access: "1", refresh: "2", expiresAt: 3 });
    t.set("b", { access: "1", refresh: "2", expiresAt: 3 });
    t.clearAll(["a", "b"]);
    expect(s.data.size).toBe(0);
  });

  it("clearAll also sweeps token keys for sources it wasn't told about", () => {
    const data = new Map<string, string>([
      ["cadenza.source-token.orphan.example", "r"],
      ["cadenza.sources", "[]"],
    ]);
    const store = {
      get length() {
        return data.size;
      },
      key: (i: number) => [...data.keys()][i] ?? null,
      getItem: (k: string) => data.get(k) ?? null,
      setItem: (k: string, v: string) => void data.set(k, v),
      removeItem: (k: string) => void data.delete(k),
    };
    const t = new SourceTokens({ shelf: store, fetch: net().fetch });
    t.clearAll([]);
    expect([...data.keys()]).toEqual(["cadenza.sources"]);
  });

  it("drops an access token once another tab changes the refresh token it came with", () => {
    const s = shelf();
    const t = new SourceTokens({ shelf: s, fetch: net().fetch });
    t.set("a", { access: "old-access", refresh: "r1", expiresAt: 9e12 });
    expect(t.token("a")).toBe("old-access");
    s.setItem("cadenza.source-token.a", "r2");
    expect(t.token("a")).toBeNull();
  });
});

describe("another sign-in while a request is on its way", () => {
  const first = { access: "first", refresh: "r-first", expiresAt: 0 };
  const next = { access: "next", refresh: "r-next", expiresAt: 9_000_000 };

  /** A network that waits before it answers `at`; status: what it answers there. */
  function waiting(at: string, status: number) {
    let go = () => {};
    const sent: (string | null)[] = [];
    const fetchFn = (async (input: RequestInfo | URL, init: RequestInit = {}) => {
      const token = String(input).endsWith("/token");
      if (!token) sent.push(new Headers(init.headers).get("Authorization"));
      if (String(input).endsWith(at)) await new Promise<void>((r) => (go = r));
      const body = token ? { access_token: "fresh", refresh_token: "r-fresh", expires: 9_000_000 } : {};
      return new Response(JSON.stringify(body), { status: String(input).endsWith(at) ? status : 200 });
    }) as typeof fetch;
    const s = shelf();
    const t = new SourceTokens({ shelf: s, fetch: fetchFn, now: () => 0 });
    return { t, s, sent, go: () => go() };
  }

  it.each([200, 401])("sends nothing after a refresh answered %i, and keeps the next one's token", async (status) => {
    const w = waiting("/token", status);
    w.t.set("a.example", first);
    const asked = fetchOf(w.t, "a.example", A)(`${A}/api/v1/drafts`);
    await Promise.resolve();
    w.t.clear("a.example");
    w.t.set("a.example", next);
    w.go();
    await expect(asked).rejects.toThrow("signed out");
    expect(w.sent).toEqual([]);
    expect(w.t.token("a.example")).toBe("next");
  });

  it("a late 401 is not the next one's", async () => {
    const w = waiting("/me", 401);
    w.t.set("a.example", { ...first, expiresAt: 9_000_000 });
    const session = w.t.session("a.example", A);
    const asked = session.fetch(`${A}/api/v1/me`);
    await new Promise((r) => setTimeout(r, 0));
    expect(w.sent).toEqual(["Bearer first"]);
    w.t.set("a.example", next);
    w.go();
    expect((await asked).status).toBe(401);
    // So the client signs nobody out for it.
    expect(session.still()).toBe(false);
  });

  it.each(["a cached token", "none cached"])("a request made just before it goes out as nobody else, with %s", async (how) => {
    const n = net();
    const s = shelf();
    const tab = () => new SourceTokens({ shelf: s, fetch: n.fetch, now: () => 0 });
    tab().set("a.example", { ...first, expiresAt: 9_000_000 });
    const mine = tab();
    if (how === "a cached token") mine.set("a.example", { ...first, expiresAt: 9_000_000 });
    const client = createClient({ baseUrl: A, token: () => mine.token("a.example"), session: () => mine.session("a.example", A) });
    const asked = client.call("draft-save", { body: { title: "T", body: "private", files: [] } });
    // The client has not come to its fetch yet.
    tab().set("a.example", next);
    await expect(asked).rejects.toThrow();
    expect(n.sent).toEqual([]);
  });

  it("chooses what goes in last once the token was refreshed", async () => {
    const n = net();
    const s = shelf();
    new SourceTokens({ shelf: s, fetch: n.fetch, now: () => 0 }).set("a.example", first);
    const t = new SourceTokens({ shelf: s, fetch: n.fetch, now: () => 0 });
    const client = createClient({ baseUrl: A, token: () => t.token("a.example"), session: () => t.session("a.example", A) });
    const body = { provider: "webpush", token: "t", name: "Before" };
    await client.call("device-register", { body, last: () => (n.sent.length > 0 ? { name: "After" } : {}) });
    expect(n.sent.map((c) => c.url.slice(A.length))).toEqual(["/api/v1/auth/app/token", "/api/v1/devices"]);
    expect(n.sent[1]!.body).toEqual({ ...body, name: "After" });
  });

  it("a request made signed out never takes the token of who signs in next", async () => {
    const n = net();
    const t = new SourceTokens({ shelf: shelf(), fetch: n.fetch, now: () => 0 });
    const { fetch } = t.session("a.example", A);
    t.set("a.example", next);
    await fetch(`${A}/api/v1/version`);
    expect(n.sent.map((c) => c.auth)).toEqual([null]);
  });

  it("a refusal that is still being read signs out nobody else", async () => {
    let read = () => {};
    const slow = { ok: false, status: 401, headers: new Headers(), json: () => new Promise((r) => (read = () => r({}))) };
    const t = new SourceTokens({ shelf: shelf(), fetch: (async () => slow) as unknown as typeof fetch, now: () => 0 });
    t.set("a.example", { ...first, expiresAt: 9_000_000 });
    const client = createClient({
      baseUrl: A,
      token: () => t.token("a.example"),
      session: () => t.session("a.example", A),
      onUnauthorized: () => t.clear("a.example"),
    });
    const asked = expect(client.call("me")).rejects.toThrow();
    await new Promise((r) => setTimeout(r, 0));
    t.set("a.example", next);
    read();
    await asked;
    expect(t.token("a.example")).toBe("next");
  });
});
