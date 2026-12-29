import { describe, expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { sourceAuth } from "./sourceAuth";
import type { SourceToken } from "./sourceStore";

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function setup(initial: SourceToken | null, now = 1_000_000) {
  let current = initial;
  const calls: { url: string; auth?: string }[] = [];
  const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    calls.push({ url, auth: (init?.headers as Record<string, string> | undefined)?.Authorization });
    if (url.endsWith("/api/v1/auth/app/token")) return json({ access_token: "acc2", refresh_token: "ref2", expires: now + 900_000 });
    return json({ ok: true });
  });
  const save = vi.fn(async (t: SourceToken) => {
    current = t;
  });
  const auth = sourceAuth({ origin: "https://a.example.com", get: () => current, save, fetch: fetchFn as typeof fetch, now: () => now });
  return { auth, calls, save, get: () => current };
}

describe("a source whose answer names another address", () => {
  it("gets neither the refresh token nor the request there", async () => {
    const asked: string[] = [];
    const auth = sourceAuth({
      origin: "https://a.example.com",
      get: () => ({ kind: "app", access: "acc1", refresh: "ref1", expiresAt: 0 }),
      save: async () => undefined,
      now: () => 1_000_000,
      // As the phone's network code does it: followed at once, unless the request says otherwise.
      fetch: async (input, init) => {
        asked.push(String(input));
        const sentOn = String(input).replace("a.example.com", "b.example.com");
        if (init?.redirect === "manual") return new Response(null, { status: 307, headers: { location: sentOn } });
        asked.push(`${sentOn} ${String(init?.body)}`);
        return json({ access_token: "acc2", refresh_token: "ref2", expires: 9e12 });
      },
    });
    const client = createClient({ baseUrl: "https://a.example.com", token: auth.token, session: auth.session });
    await expect(client.call("me")).rejects.toMatchObject({ status: 0 });
    expect(asked).toEqual(["https://a.example.com/api/v1/auth/app/token"]);
  });
});

describe("a source whose server moved", () => {
  it("is asked at its new address, also by what began before", async () => {
    let address = "http://nas.local";
    const asked: string[] = [];
    const auth = sourceAuth({
      origin: address,
      at: () => address,
      get: () => ({ kind: "password", token: "p" }),
      save: async () => undefined,
      now: () => 0,
      fetch: async (input) => {
        asked.push(String(input));
        return json({});
      },
    });
    const send = () => auth.fetch("http://nas.local/api/v1/me", { headers: { Authorization: "Bearer p" } });
    await send();
    address = "https://nas.local:8443";
    await send();
    expect(asked).toEqual(["http://nas.local/api/v1/me", "https://nas.local:8443/api/v1/me"]);
  });

  it("renews its sign-in at the new address, also for what began before", async () => {
    const asked: string[] = [];
    let token: SourceToken = { kind: "app", access: "acc1", refresh: "ref1", expiresAt: 0 };
    const auth = sourceAuth({
      origin: "http://nas.local:8080",
      at: () => "https://nas.local:8443",
      get: () => token,
      save: async (t) => void (token = t),
      now: () => 1_000_000,
      fetch: async (input) => {
        asked.push(String(input));
        return json({ access_token: "acc2", refresh_token: "ref2", expires: 9e12 });
      },
    });
    await auth.fetch("http://nas.local:8080/api/v1/me", { headers: { Authorization: "Bearer acc1" } });
    expect(asked).toEqual(["https://nas.local:8443/api/v1/auth/app/token", "https://nas.local:8443/api/v1/me"]);
  });
});

describe("sourceAuth", () => {
  it("passes a password login's token through unchanged", async () => {
    const s = setup({ kind: "password", token: "p" });
    expect(s.auth.token()).toBe("p");
    await s.auth.fetch("https://a.example.com/api/v1/me", { headers: { Authorization: "Bearer p" } });
    expect(s.calls).toEqual([{ url: "https://a.example.com/api/v1/me", auth: "Bearer p" }]);
  });

  it("has no token when signed out", () => {
    expect(setup(null).auth.token()).toBeNull();
  });

  it("refreshes an access token about to expire, once for calls at the same moment, and sends the new one", async () => {
    const s = setup({ kind: "app", access: "acc1", refresh: "ref1", expiresAt: 1_000_030 });
    await Promise.all([
      s.auth.fetch("https://a.example.com/api/v1/library", { headers: { Authorization: "Bearer acc1" } }),
      s.auth.fetch("https://a.example.com/api/v1/machines", { headers: { Authorization: "Bearer acc1" } }),
    ]);
    expect(s.calls.filter((c) => c.url.endsWith("/token"))).toHaveLength(1);
    expect(s.calls.filter((c) => !c.url.endsWith("/token")).map((c) => c.auth)).toEqual(["Bearer acc2", "Bearer acc2"]);
    expect(s.get()).toMatchObject({ kind: "app", access: "acc2", refresh: "ref2" });
    expect(s.auth.token()).toBe("acc2");
  });

  it("keeps a token that is still fresh", async () => {
    const s = setup({ kind: "app", access: "acc1", refresh: "ref1", expiresAt: 9_000_000 });
    await s.auth.fetch("https://a.example.com/api/v1/me", { headers: { Authorization: "Bearer acc1" } });
    expect(s.save).not.toHaveBeenCalled();
  });

  it("keeps the tokens when a refresh fails offline or with a 5xx, and retries on the next call", async () => {
    for (const fail of [
      new TypeError("offline"),
      new Response(JSON.stringify({ error: { kind: "unavailable", message: "down" } }), { status: 503 }),
    ]) {
      let current: SourceToken | null = { kind: "app", access: "acc1", refresh: "ref1", expiresAt: 1_000_030 };
      let calls = 0;
      let onUnauthorized = 0;
      const fetchFn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        calls++;
        if (url.endsWith("/api/v1/auth/app/token")) {
          if (calls === 1) {
            if (fail instanceof Response) return fail;
            throw fail;
          }
          return json({ access_token: "acc2", refresh_token: "ref2", expires: 1_999_000 });
        }
        return json({ auth: (init?.headers as Record<string, string> | undefined)?.Authorization });
      });
      const save = vi.fn(async (t: SourceToken) => {
        current = t;
      });
      const auth = sourceAuth({
        origin: "https://a.example.com",
        get: () => current,
        save,
        fetch: fetchFn as typeof fetch,
        now: () => 1_000_000,
      });
      const client = createClient({
        baseUrl: "https://a.example.com",
        token: auth.token,
        fetch: auth.fetch,
        onUnauthorized: () => onUnauthorized++,
      });

      const err = await client.call("me").catch((e: unknown) => e);
      expect(err).toBeTruthy();
      expect(onUnauthorized).toBe(0);
      expect(save).not.toHaveBeenCalled();
      expect(current).toMatchObject({ kind: "app", access: "acc1", refresh: "ref1" });

      await expect(client.call("me")).resolves.toMatchObject({ auth: "Bearer acc2" });
      expect(save).toHaveBeenCalledTimes(1);
      expect(current).toMatchObject({ kind: "app", access: "acc2", refresh: "ref2" });
    }
  });

  it("treats a 401 from the refresh endpoint as signed out", async () => {
    const current: SourceToken = { kind: "app", access: "acc1", refresh: "ref1", expiresAt: 1_000_030 };
    let onUnauthorized = 0;
    const fetchFn = vi.fn(async (input: RequestInfo | URL) => {
      if (String(input).endsWith("/api/v1/auth/app/token")) {
        return json({ error: { kind: "unauthorized", message: "this sign-in ended", fix: "sign in again" } }, 401);
      }
      return json({ ok: true });
    });
    const auth = sourceAuth({
      origin: "https://a.example.com",
      get: () => current,
      save: vi.fn(async () => undefined),
      fetch: fetchFn as typeof fetch,
      now: () => 1_000_000,
    });
    const client = createClient({
      baseUrl: "https://a.example.com",
      token: auth.token,
      fetch: auth.fetch,
      onUnauthorized: () => onUnauthorized++,
    });
    const err = await client.call("me").catch((e: unknown) => e);
    expect(err).toMatchObject({ status: 401, unauthorized: true, message: "this sign-in ended" });
    expect(onUnauthorized).toBe(1);
    expect(fetchFn).toHaveBeenCalledTimes(1); // the API call is not sent with the expired token
  });
});

describe("another sign-in while a request is on its way", () => {
  const first: SourceToken = { kind: "app", access: "first", refresh: "r1", expiresAt: 1 };
  const next: SourceToken = { kind: "password", token: "next" };

  /** The next person signs in at `when`: while the token is refreshed, while it is saved, or before the answer. */
  async function changed(when: "refresh" | "save" | "answer", status = 200) {
    let token: SourceToken = when === "answer" ? { kind: "password", token: "first" } : first;
    const [sent, saved, out]: [string[], SourceToken[], string[]] = [[], [], []];
    const auth = sourceAuth({
      origin: "https://a.example.com",
      get: () => token,
      now: () => 1000,
      async save(t) {
        saved.push(t);
        token = t;
        if (when === "save") token = next;
      },
      async fetch(input, init) {
        const refreshing = String(input).endsWith("/token");
        if (!refreshing) sent.push(new Headers(init?.headers).get("Authorization") ?? "");
        if (when === (refreshing ? "refresh" : "answer")) token = next;
        if (status !== 200) return json({ error: { kind: "unauthorized", message: "over" } }, status);
        return json(refreshing ? { access_token: "fresh", refresh_token: "r2", expires: 900_000 } : {});
      },
    });
    const client = createClient({ token: auth.token, fetch: auth.fetch, onUnauthorized: () => out.push("signed out") });
    const error = await client.call("me").catch((e: unknown) => e);
    return { sent, saved, out, error, token: auth.token() };
  }

  it.each(["refresh", "save"] as const)("sends nothing as the next person when they come during the %s", async (when) => {
    const c = await changed(when);
    expect(c.error).toBeInstanceOf(Error);
    expect(c.sent).toEqual([]);
    expect(c.saved).toHaveLength(when === "save" ? 1 : 0);
    expect(c.token).toBe("next");
  });

  it.each(["refresh", "answer"] as const)("a refusal that comes late to the %s doesn't sign the next person out", async (when) => {
    const c = await changed(when, 401);
    expect(c.error).toBeInstanceOf(Error);
    expect(c.out).toEqual([]);
  });

  it.each([
    ["signs nobody out who signed in since", next, []],
    ["counts while nobody has signed in", null, ["signed out"]],
  ] as const)("a refusal of a request made signed out %s", async (_, then, expected) => {
    let token: SourceToken | null = null;
    const out: string[] = [];
    const auth = sourceAuth({
      origin: "https://a.example.com",
      get: () => token,
      now: () => 1000,
      save: async () => undefined,
      async fetch() {
        token = then;
        return json({ error: { kind: "unauthorized", message: "sign in" } }, 401);
      },
    });
    const client = createClient({ token: auth.token, session: auth.session, onUnauthorized: () => out.push("signed out") });
    await expect(client.call("me")).rejects.toMatchObject({ status: 401 });
    expect(out).toEqual(expected);
  });

  it("doesn't take a refresh by another connection of the same sign-in for somebody else", async () => {
    let token: SourceToken = first;
    const sent: string[] = [];
    let go = () => {};
    const waits = new Promise<void>((r) => (go = r));
    let refreshes = 0;
    const connection = () =>
      sourceAuth({
        origin: "https://a.example.com",
        get: () => token,
        now: () => 1000,
        save: async (t) => void (token = t),
        async fetch(input, init) {
          if (!String(input).endsWith("/token")) return (sent.push(new Headers(init?.headers).get("Authorization") ?? ""), json({}));
          const n = ++refreshes;
          if (n === 1) await waits;
          return json({ access_token: `fresh${n}`, refresh_token: "r2", expires: 900_000 });
        },
      });
    const ask = (a: ReturnType<typeof connection>) => a.fetch("https://a.example.com/x", { headers: { Authorization: "Bearer first" } });
    const slow = ask(connection());
    await ask(connection());
    go();
    await slow;
    expect(sent).toEqual(["Bearer fresh2", "Bearer fresh2"]);
  });

  it("chooses what goes in last once the token was refreshed, and sends the request once", async () => {
    let refreshed!: () => void;
    const token = new Promise<void>((done) => (refreshed = done));
    let asked!: () => void;
    const asking = new Promise<void>((done) => (asked = done));
    const bodies: unknown[] = [];
    let current: SourceToken = { kind: "app", access: "acc1", refresh: "ref1", expiresAt: 1_000_030 };
    const auth = sourceAuth({
      origin: "https://a.example.com",
      get: () => current,
      save: async (t) => void (current = t),
      now: () => 1_000_000,
      fetch: async (input, init) => {
        if (String(input).endsWith("/api/v1/auth/app/token")) {
          asked();
          await token;
          return json({ access_token: "acc2", refresh_token: "ref2", expires: 1_900_000 });
        }
        bodies.push(JSON.parse(String(init?.body)));
        return json({ device_id: "d" });
      },
    });
    const client = createClient({ baseUrl: "https://a.example.com", token: auth.token, session: auth.session });
    let keys = true;
    const body = { provider: "fcm", token: "t", name: "Phone" };
    const sending = client.call("device-register", { body, last: () => (keys ? { keys: true } : {}) });
    await asking;
    keys = false;
    refreshed();
    await sending;
    expect(bodies).toEqual([body]);
  });
});
