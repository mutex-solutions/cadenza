import { laterEndpoints } from "./api.later.gen.ts";
import { describe, expect, it, vi } from "vitest";
import { ApiError, fillPath } from "./client.ts";
import { errorFromResponse } from "./errorResponse.ts";
import { createClient } from "./everyCall.ts";
import { fakeFetch } from "./test/fakes.ts";

describe("fillPath", () => {
  it("fills and encodes params", () => {
    expect(fillPath("/api/v1/threads/{id}", { id: "t 1/2" })).toBe("/api/v1/threads/t%201%2F2");
  });
  it("throws on a missing param", () => {
    expect(() => fillPath("/api/v1/threads/{id}", {})).toThrow(/missing path parameter "id"/);
  });
});

describe("createClient", () => {
  it("learns the new member's CSRF value after joining by link", async () => {
    let n = 0;
    const f = fakeFetch({
      "GET https://api.example.com/api/v1/me": () => ({ body: { owner_id: "o_" + ++n, csrf: "value" + n } }),
      [`POST https://api.example.com${laterEndpoints["invite-link-join"].path}`]: () => ({ body: {} }),
      "POST https://api.example.com/api/v1/auth/passkeys/start": () => ({ body: {} }),
    });
    const c = createClient({ baseUrl: "https://api.example.com", fetch: f.fetch, csrf: () => undefined });
    await c.call("me");
    await c.call("invite-link-join", { body: { token: "link", name: "Bo" } });
    await c.call("passkey-add-start", { body: {} });
    expect(f.calls.at(-1)?.headers["X-Cadenza-CSRF"]).toBe("value2");
  });

  it("sends a change for one session with that session's value, whatever it knows of the current one", async () => {
    const f = fakeFetch({
      "GET /api/v1/me": () => ({ body: { owner_id: "o_2", csrf: "newer" } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    const c = createClient({ fetch: f.fetch, csrf: () => undefined });
    await c.call("logout", { session: "older" });
    await c.call("me");
    await c.call("logout", { session: "older" });
    expect(f.calls.map((x) => x.headers["X-Cadenza-CSRF"])).toEqual(["older", undefined, "older"]);
  });

  it("puts what is chosen last into the body as the request leaves", async () => {
    let csrf = "";
    const f = fakeFetch({
      "GET https://api.example.com/api/v1/me": () => {
        csrf = "value";
        return { body: { owner_id: "o_1", csrf } };
      },
      "POST https://api.example.com/api/v1/devices": () => ({ body: { device_id: "d" } }),
    });
    const c = createClient({ baseUrl: "https://api.example.com", fetch: f.fetch, csrf: () => undefined });
    const body = { provider: "fcm", token: "t", name: "Phone" };
    // The CSRF value is asked for first: by then there is another answer.
    await c.call("device-register", { body, last: () => (csrf ? { name: "Later" } : {}) });
    expect(f.calls.map((x) => x.body)).toEqual([undefined, { ...body, name: "Later" }]);
  });

  it("sends nothing when what is chosen last says no, and fails with its error", async () => {
    const f = fakeFetch({});
    const c = createClient({ fetch: f.fetch });
    const no = new Error("not any more");
    const last = () => {
      throw no;
    };
    await expect(c.call("device-register", { body: { provider: "fcm", token: "t", name: "Phone" }, last })).rejects.toBe(no);
    expect(f.calls).toEqual([]);
  });

  it("GETs with cookies (web mode) and parses JSON", async () => {
    const f = fakeFetch({ "GET /api/v1/threads": () => ({ body: { threads: [] } }) });
    const c = createClient({ fetch: f.fetch });
    const out = await c.call("threads", { query: { archived: 1 } });
    expect(out).toEqual({ threads: [] });
    expect(f.calls[0]!.url).toBe("/api/v1/threads?archived=1");
    expect(f.calls[0]!.credentials).toBe("same-origin");
    expect(f.calls[0]!.headers.Authorization).toBeUndefined();
  });

  it("sends the session cookie to an API on another origin (split mode)", async () => {
    const f = fakeFetch({ "GET https://api.example.com/api/v1/me": () => ({ body: { owner_id: "o_1" } }) });
    const c = createClient({ baseUrl: "https://api.example.com", fetch: f.fetch });
    await c.call("me");
    expect(f.calls[0]!.url).toBe("https://api.example.com/api/v1/me");
    expect(f.calls[0]!.credentials).toBe("include");
  });

  it("learns the CSRF value from /api/v1/me when the API's cookie is out of reach (split mode)", async () => {
    const f = fakeFetch({
      "GET https://api.example.com/api/v1/me": () => ({ body: { owner_id: "o_1", csrf: "c5rf" } }),
      "POST https://api.example.com/api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
      "POST https://api.example.com/api/v1/auth/logout": () => ({ body: {} }),
    });
    const c = createClient({ baseUrl: "https://api.example.com", fetch: f.fetch, csrf: () => undefined });
    await c.call("answer", { params: { id: "q_1" }, body: { choice: "yes" } });
    expect(f.calls.map((x) => x.url)).toEqual(["https://api.example.com/api/v1/me", "https://api.example.com/api/v1/questions/q_1/answer"]);
    expect(f.calls[1]!.headers["X-Cadenza-CSRF"]).toBe("c5rf");
    await c.call("logout");
    await c.call("answer", { params: { id: "q_1" }, body: { choice: "yes" } });
    expect(f.calls.filter((x) => x.url.endsWith("/api/v1/me"))).toHaveLength(2);
  });

  it("sends the CSRF value with signed-in changes under /api/v1/auth/ too, and not with sign-in calls (split mode)", async () => {
    const f = fakeFetch({
      "GET https://api.example.com/api/v1/me": () => ({ body: { owner_id: "o_1", csrf: "c5rf" } }),
      "POST https://api.example.com/api/v1/auth/passkeys/start": () => ({ body: { ceremony_id: "c", options: {} } }),
      "POST https://api.example.com/api/v1/auth/app/code": () => ({ body: { url: "cadenza://signin?code=x" } }),
      "POST https://api.example.com/api/v1/auth/logout": () => ({ body: {} }),
      "POST https://api.example.com/api/v1/auth/login": () => ({ body: { token: "t" } }),
    });
    const c = createClient({ baseUrl: "https://api.example.com", fetch: f.fetch, csrf: () => undefined });
    await c.call("passkey-add-start", { body: {} });
    await c.call("app-code", { body: { challenge: "x", redirect: "cadenza://signin" } });
    await c.call("logout");
    const sent = (path: string) => f.calls.filter((x) => x.url.endsWith(path)).map((x) => x.headers["X-Cadenza-CSRF"]);
    expect(sent("/api/v1/auth/passkeys/start")).toEqual(["c5rf"]);
    expect(sent("/api/v1/auth/app/code")).toEqual(["c5rf"]);
    expect(sent("/api/v1/auth/logout")).toEqual(["c5rf"]);
    expect(f.calls.filter((x) => x.url.endsWith("/api/v1/me"))).toHaveLength(1);
    // Signed out: a sign-in call needs no value, and learns none first.
    await c.call("login", { body: { password: "x" } });
    expect(sent("/api/v1/auth/login")).toEqual([undefined]);
    expect(f.calls.filter((x) => x.url.endsWith("/api/v1/me"))).toHaveLength(1);
  });

  it("sends a typed query string, leaving out unset fields", async () => {
    const f = fakeFetch({ "GET /api/v1/library": () => ({ body: { items: [], as_of: 0 } }) });
    const c = createClient({ fetch: f.fetch });
    const out = await c.call("library", { query: { need: true, machine: "m_1", q: "fix checkout", cursor: undefined } });
    expect(out).toEqual({ items: [], as_of: 0 });
    expect(f.calls[0]!.url).toBe("/api/v1/library?need=true&machine=m_1&q=fix+checkout");
  });

  it("sends a Bearer token and JSON body (Android mode)", async () => {
    const f = fakeFetch({ "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }) });
    const c = createClient({ baseUrl: "https://cz.example.com/", token: () => "tok", fetch: f.fetch });
    const out = await c.call("answer", { params: { id: "q_1" }, body: { choice: "yes" } });
    expect(out).toEqual({ reply: "r_1" });
    const call = f.calls[0]!;
    expect(call.url).toBe("https://cz.example.com/api/v1/questions/q_1/answer");
    expect(call.method).toBe("POST");
    expect(call.headers.Authorization).toBe("Bearer tok");
    expect(call.headers["Content-Type"]).toBe("application/json");
    expect(call.body).toEqual({ choice: "yes" });
    expect(call.credentials).toBe("omit");
  });

  it("sends DELETE without a body", async () => {
    const f = fakeFetch({ "DELETE /api/v1/machines/m_1": () => ({ body: {} }) });
    const c = createClient({ fetch: f.fetch });
    await c.call("machine-remove", { params: { id: "m_1" } });
    expect(f.calls[0]!.method).toBe("DELETE");
    expect(f.calls[0]!.headers["Content-Type"]).toBeUndefined();
  });

  it("turns error bodies into ApiError with kind, message and fix", async () => {
    const f = fakeFetch({
      "POST /api/v1/auth/login": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "wrong password", fix: "try again" } },
      }),
    });
    const onUnauthorized = vi.fn();
    const c = createClient({ fetch: f.fetch, onUnauthorized });
    const err = await c.call("login", { body: { password: "x" } }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const e = err as ApiError;
    expect([e.kind, e.message, e.fix, e.status, e.unauthorized]).toEqual(["unauthorized", "wrong password", "try again", 401, true]);
    // A wrong credential on a public call is the form's error, not a lost session.
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it("reports a lost session only from calls that need one", async () => {
    const onUnauthorized = vi.fn();
    const c = createClient({
      fetch: (async () =>
        new Response(JSON.stringify({ error: { kind: "unauthorized", message: "signed out" } }), { status: 401 })) as typeof fetch,
      onUnauthorized,
    });
    await c.call("setup", { body: { email_token: "t" } }).catch(() => undefined);
    expect(onUnauthorized).not.toHaveBeenCalled();
    await c.call("me").catch(() => undefined);
    expect(onUnauthorized).toHaveBeenCalledOnce();
  });

  it("reads the wait from a rate limit, the server's or a proxy's", async () => {
    const server = createClient({
      fetch: (async () =>
        new Response(
          JSON.stringify({
            error: {
              kind: "rate_limited",
              message: "too many attempts",
              fix: "try again in 42 s",
              retry_after: 42,
              reason: "nobody_too_often",
            },
          }),
          { status: 429, headers: { "Retry-After": "42" } },
        )) as typeof fetch,
    });
    const e = (await server.call("version").catch((x: unknown) => x)) as ApiError;
    expect([e.rateLimited, e.retryAfter, e.fix]).toEqual([true, 42, "try again in 42 s"]);
    expect(e.reason).toBe("nobody_too_often");
    const proxy = createClient({
      fetch: (async () => new Response("error code: 1015", { status: 429, headers: { "Retry-After": "4" } })) as typeof fetch,
    });
    const p = (await proxy.call("version").catch((x: unknown) => x)) as ApiError;
    expect([p.kind, p.message, p.fix, p.retryAfter]).toEqual(["rate_limited", "too many attempts", "try again in 4 s", 4]);
    const bare = createClient({ fetch: (async () => new Response("", { status: 429 })) as typeof fetch });
    const b = (await bare.call("version").catch((x: unknown) => x)) as ApiError;
    expect([b.fix, b.retryAfter]).toEqual(["try again in 60 s", 60]);
  });

  it("handles error responses without a JSON body", async () => {
    const c = createClient({ fetch: (async () => new Response("oops", { status: 500 })) as typeof fetch });
    const e = (await c.call("me").catch((x: unknown) => x)) as ApiError;
    expect(e.status).toBe(500);
    expect(e.message).toMatch(/500/);
    expect(e.offline).toBe(false);
  });

  it("keeps the proxy's wait when an artifact cannot be reached", async () => {
    const client = createClient({ fetch: async () => new Response("down", { status: 503, headers: { "Retry-After": "8" } }) });
    await expect(client.call("thread-view", { params: { id: "t1" } })).rejects.toMatchObject({ offline: true, retryAfter: 8 });
  });

  it.each(["threads", "star"] as const)("says what a proxy answered and how long it asked to wait (%s)", async (name) => {
    const c = createClient({ fetch: async () => new Response("down", { status: 502, headers: { "Retry-After": "8" } }) });
    const call = name === "star" ? c.call(name, { params: { id: "t1" } }) : c.call(name);
    await expect(call).rejects.toMatchObject({ offline: true, status: 0, answer: { status: 502, retryAfter: 8 } });
  });

  it.each([200, 404, 502, 503, 504, 522])("counts a proxy's page with status %i as a server that is away", async (status) => {
    const page = "<!doctype html><h1>Restarting</h1>";
    const c = createClient({ fetch: (async () => new Response(page, { status })) as typeof fetch });
    const e = (await c.call("threads").catch((x: unknown) => x)) as ApiError;
    expect(e).toBeInstanceOf(ApiError);
    expect([e.offline, e.message]).toEqual([true, "The Cadenza server isn't responding right now"]);
  });

  it.each([404, 503])("keeps the server's own error with status %i", async (status) => {
    const body = JSON.stringify({ error: { kind: "unavailable", message: "no email here" } });
    const c = createClient({ fetch: (async () => new Response(body, { status })) as typeof fetch });
    const e = (await c.call("threads").catch((x: unknown) => x)) as ApiError;
    expect([e.offline, e.status, e.message]).toEqual([false, status, "no email here"]);
  });

  it.each(["threads", "star"] as const)("counts a server whose database is away as away, in its own words (%s)", async (name) => {
    const error = { kind: "unavailable", message: "the database is away", fix: "try again shortly", reason: "database_away" };
    const answers = (reason: string) =>
      createClient({ fetch: async () => new Response(JSON.stringify({ error: { ...error, reason } }), { status: 503 }) });
    const call = (reason: string) => (name === "star" ? answers(reason).call(name, { params: { id: "t1" } }) : answers(reason).call(name));
    for (const reason of ["database_away", "database_away_unsure"]) {
      await expect(call(reason)).rejects.toMatchObject({ offline: true, neverSent: false, reason, message: error.message, fix: error.fix });
    }
    await expect(call("sso_off")).rejects.toMatchObject({ offline: false, status: 503 });
  });

  it("reports network failures as offline", async () => {
    const c = createClient({
      fetch: (async () => {
        throw new TypeError("Failed to fetch");
      }) as typeof fetch,
    });
    const e = (await c.call("version").catch((x: unknown) => x)) as ApiError;
    expect(e.offline).toBe(true);
    expect(e.kind).toBe("offline");
  });

  it("tells an answer cut short from a caller who stopped, and takes a page that isn't JSON for a proxy's", async () => {
    const cut = (err: Error) => new Response(new ReadableStream({ start: (c) => c.error(err) }));
    const client = (res: () => Response) => createClient({ fetch: async () => res() });
    const lost = client(() => cut(new TypeError("terminated")));
    await expect(lost.call("threads")).rejects.toMatchObject({ offline: true, message: expect.stringContaining("Can't reach") });
    await expect(lost.call("star", { params: { id: "t1" } })).rejects.toMatchObject({
      offline: true,
      message: expect.stringContaining("may have gone through"),
    });
    const stopped = client(() => cut(new DOMException("Aborted", "AbortError")));
    await expect(stopped.call("threads")).rejects.toMatchObject({ name: "AbortError" });
    await expect(client(() => new Response("<p>hi</p>")).call("threads")).rejects.toMatchObject({ offline: true });
  });

  it.each([502, 504])("says a change may have gone through when a proxy answered it with %i", async (status) => {
    const c = createClient({ fetch: async () => new Response("<h1>Bad gateway</h1>", { status }) });
    await expect(c.call("star", { params: { id: "t1" } })).rejects.toMatchObject({
      offline: true,
      message: expect.stringContaining("may have gone through"),
    });
  });

  describe("a change without a connection", () => {
    const failing = (noWay: () => boolean, f: typeof fetch = () => Promise.reject(new TypeError("Failed to fetch"))) =>
      createClient({ fetch: f, noWay });

    it("says that nothing was sent, and that the words are kept when it carries some", async () => {
      const c = failing(() => true);
      const star = { offline: true, neverSent: true, message: "No connection to the server. Nothing was sent.", fix: undefined };
      await expect(c.call("star", { params: { id: "t1" } })).rejects.toMatchObject(star);
      await expect(c.call("answer", { params: { id: "q1" }, body: { choice: "yes" } })).rejects.toMatchObject({
        ...star,
        fix: "Your words are kept here.",
      });
      await expect(c.call("threads")).rejects.toMatchObject({ neverSent: false, message: expect.stringContaining("Can't reach") });
    });

    it("may have gone through when the connection went after it left, or came back meanwhile", async () => {
      for (const says of [
        [false, true],
        [true, false],
      ]) {
        const c = failing(() => says.shift()!);
        await expect(c.call("star", { params: { id: "t1" } })).rejects.toMatchObject({
          neverSent: false,
          message: expect.stringContaining("may have gone through"),
        });
      }
    });

    it("asks a server beside an offline device first, and sends only when that one answers", async () => {
      for (const there of [false, true]) {
        const asked: string[] = [];
        const version = new Response("{}");
        const f: typeof fetch = async (input, init) => {
          asked.push(`${init?.method ?? "GET"} ${String(input)}`);
          if (there && asked.length === 1) return version;
          throw new TypeError("Failed to fetch");
        };
        const c = createClient({ fetch: f, noWay: () => false, offline: () => true });
        await expect(c.call("answer", { params: { id: "q1" }, body: { choice: "yes" } })).rejects.toMatchObject({
          neverSent: !there,
          message: there ? expect.stringContaining("may have gone through") : "No connection to the server. Nothing was sent.",
        });
        if (there) expect(version.bodyUsed).toBe(true);
        expect(asked).toEqual(["GET /api/v1/version", ...(there ? ["POST /api/v1/questions/q1/answer"] : [])]);
      }
    });

    it("may have gone through when something answered it all the same", async () => {
      const c = failing(
        () => true,
        async () => new Response("<h1>Bad gateway</h1>", { status: 502 }),
      );
      await expect(c.call("star", { params: { id: "t1" } })).rejects.toMatchObject({
        message: expect.stringContaining("may have gone through"),
      });
    });
  });

  it("doesn't say so of a page preview or a paste check, which change nothing", async () => {
    const preview = (c: ReturnType<typeof createClient>) => c.call("page-preview", { body: { template: "brief", data: {} } });
    const check = (c: ReturnType<typeof createClient>) => c.call("catalog-check", { body: { text: "{}" } });
    const lost = createClient({ fetch: () => Promise.reject(new TypeError("Failed to fetch")) });
    const proxied = createClient({ fetch: async () => new Response("<h1>Bad gateway</h1>", { status: 502 }) });
    for (const call of [preview, check]) {
      await expect(call(lost)).rejects.toMatchObject({ offline: true, message: expect.stringContaining("Can't reach") });
      await expect(call(proxied)).rejects.toMatchObject({ offline: true, message: expect.stringContaining("isn't responding") });
    }
  });

  describe("an app that shows who wrote what", () => {
    const old = { status: 409, body: { error: { kind: "conflict", message: "update the app to open this", reason: "needs_update" } } };
    const read = { params: { id: "t1" } };
    const at = (base: string) => {
      const shown = (headers: Record<string, string>) => headers["Cadenza-App-Shows"];
      const f = fakeFetch({
        [`GET ${base}/api/v1/threads/t1`]: ({ headers }) => (shown(headers) === "authors" ? { body: { posts: [] } } : old),
        [`GET ${base}/api/v1/threads`]: () => ({ body: { threads: [] } }),
      });
      return { f, said: () => f.calls.map((c) => shown(c.headers)) };
    };

    it("says so with each artifact it reads, and with nothing else", async () => {
      const { f, said } = at("");
      const c = createClient({ fetch: f.fetch, showsAuthors: "always" });
      await c.call("thread-view", read);
      await c.call("threads");
      expect(said()).toEqual(["authors", undefined]);
    });

    it("waits until a server on another origin asks for it, since an older one lets no browser send it", async () => {
      const { f, said } = at("https://b.example");
      const c = createClient({ baseUrl: "https://b.example", fetch: f.fetch, showsAuthors: "asked" });
      expect(await c.call("thread-view", read)).toEqual({ posts: [] });
      await c.call("thread-view", read);
      expect(said()).toEqual([undefined, "authors", "authors"]);
    });

    it("asks once, and tells what the server says to that", async () => {
      const f = fakeFetch({ "GET https://b.example/api/v1/threads/t1": () => old });
      const c = createClient({ baseUrl: "https://b.example", fetch: f.fetch, showsAuthors: "asked" });
      await expect(c.call("thread-view", read)).rejects.toMatchObject({ reason: "needs_update" });
      expect(f.calls).toHaveLength(2);
      await expect(createClient({ baseUrl: "https://b.example", fetch: f.fetch }).call("thread-view", read)).rejects.toBeInstanceOf(
        ApiError,
      );
      expect(f.calls).toHaveLength(3);
    });
  });

  it("builds URLs and auth headers", () => {
    const c = createClient({ baseUrl: "https://a.b", token: () => "t" });
    expect(c.url("file-url", { sha256: "abc" })).toBe("https://a.b/api/v1/files/abc");
    expect(c.url("events", undefined, { after: 5 })).toBe("https://a.b/api/v1/events?after=5");
    expect(c.authHeaders()).toEqual({ Authorization: "Bearer t" });
    expect(createClient().authHeaders()).toEqual({});
  });

  it("returns undefined for an empty body", async () => {
    const c = createClient({ fetch: (async () => new Response("", { status: 200 })) as typeof fetch });
    await expect(c.call("logout")).resolves.toBeUndefined();
  });
});

describe("errorFromResponse", () => {
  it("says a Cadenza server without the /api paths is older than the app", async () => {
    const res = new Response("404 page not found", { status: 404, headers: { "Cadenza-Server-Version": "0.2.8" } });
    const err = await errorFromResponse(res);
    expect(err.kind).toBe("server_outdated");
    expect(err.message).toBe("this server runs an older Cadenza (v0.2.8)");
    expect(err.fix).toBe("update the server to use this app");
  });

  it("keeps a bare 404 from something that isn't Cadenza", async () => {
    const err = await errorFromResponse(new Response("nope", { status: 404 }));
    expect(err.kind).toBe("http");
  });
});

it("lets a small save finish after its page is gone, and never asks that of a long one", async () => {
  const kept: (boolean | undefined)[] = [];
  const c = createClient({
    fetch: async (_url, init) => {
      kept.push(init?.keepalive);
      return new Response("{}");
    },
  });
  const save = (body: string) => c.call("draft-save", { body: { title: "", body }, keepalive: true });
  await save("short");
  await save("chữ ".repeat(6000));
  await c.call("draft-publish", { params: { id: "d_1" }, query: { revision: 1, keep: true }, keepalive: true });
  expect(kept).toEqual([true, undefined, true]);
});

describe("a browser whose session changes", () => {
  /** Two people's sessions, by CSRF value; the browser sends the one it has by then. */
  function browser() {
    const at = { cookie: "ana-1" as string | undefined };
    const out: string[] = [];
    let late: (() => void) | undefined;
    const f = fakeFetch({
      "GET /api/v1/me": () => ({ body: { owner_id: at.cookie?.split("-")[0] ?? "" } }),
      "GET /api/v1/threads": () =>
        new Promise((go) => (late = () => go({ status: 401, body: { error: { kind: "unauthorized", message: "signed out" } } }))),
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    const client = createClient({ fetch: f.fetch, csrf: () => at.cookie, onUnauthorized: () => out.push("signed out") });
    const answers = () => f.calls.filter((c) => c.url.endsWith("/answer")).length;
    const answer = () => client.call("answer", { params: { id: "q_1" }, body: { choice: "yes" } });
    return { at, out, client, answers, answer, waits: () => !!late, late: () => late?.() };
  }

  it("a late no to a request of an earlier session signs nobody out", async () => {
    for (const how of ["here", "in another tab"]) {
      const b = browser();
      const asked = b.client.call("threads").catch((e: unknown) => e);
      await vi.waitFor(() => expect(b.waits()).toBe(true));
      await Promise.resolve();
      if (how === "here") await b.client.call("logout");
      b.at.cookie = "ben-1";
      b.late();
      expect(await asked).toMatchObject({ status: 401 });
      expect(b.out).toEqual([]);
    }
  });

  it("a no to the session there is signs out, also when the answer took the cookie away", async () => {
    for (const cookie of ["ana-1", undefined]) {
      const b = browser();
      const asked = b.client.call("threads").catch((e: unknown) => e);
      await Promise.resolve();
      await Promise.resolve();
      b.at.cookie = cookie;
      b.late();
      await asked;
      expect(b.out).toEqual(["signed out"]);
    }
  });

  it("a late no to a request made signed out signs out nobody who signed in since", async () => {
    const b = browser();
    b.at.cookie = undefined;
    const asked = b.client.call("threads").catch((e: unknown) => e);
    await vi.waitFor(() => expect(b.waits()).toBe(true));
    b.at.cookie = "ben-1";
    b.late();
    const no = await asked;
    expect(b.out).toEqual([]);
    expect(no).toMatchObject({ status: 401, earlier: true });
  });

  it("a no to a request made signed out counts while nobody has signed in", async () => {
    const b = browser();
    b.at.cookie = undefined;
    const asked = b.client.call("threads").catch((e: unknown) => e);
    await vi.waitFor(() => expect(b.waits()).toBe(true));
    b.late();
    expect(await asked).toMatchObject({ status: 401 });
    expect(b.out).toEqual(["signed out"]);
  });

  // On another host than the page the session can't be read; the tabs share a mark of the sign-in instead.
  it.each([
    ["made signed out signs out nobody who signed in since", null, "2", []],
    ["of an earlier sign-in signs nobody out", "1", "2", []],
    ["of the sign-in there is signs out", "1", "1", ["signed out"]],
    ["of a sign-in another tab has ended signs out", "1", null, ["signed out"]],
    ["counts while nobody has signed in", null, null, ["signed out"]],
  ] as const)("with a session it can't read, a no to a request %s", async (_, before, since, expected) => {
    let mark: string | null = before;
    const out: string[] = [];
    const client = createClient({
      baseUrl: "https://api.example.com",
      csrf: () => undefined,
      signIn: () => mark,
      onUnauthorized: () => out.push("signed out"),
      fetch: async () => {
        mark = since;
        return new Response("{}", { status: 401 });
      },
    });
    await expect(client.call("threads")).rejects.toMatchObject({ status: 401, earlier: !expected.length });
    expect(out).toEqual(expected);
  });

  it("goes by the session, not by the mark, when it can read the session", async () => {
    let cookie: string | undefined = "ana-1";
    let mark = "1";
    const out: string[] = [];
    const client = createClient({
      csrf: () => cookie,
      signIn: () => mark,
      onUnauthorized: () => out.push("signed out"),
      fetch: async () => {
        // The answer took the cookie away; the mark changed for another reason.
        cookie = undefined;
        mark = "2";
        return new Response("{}", { status: 401 });
      },
    });
    await expect(client.call("threads")).rejects.toMatchObject({ status: 401 });
    expect(out).toEqual(["signed out"]);
  });

  it("sends no change of one person as somebody else who signed in in another tab", async () => {
    const b = browser();
    await b.client.call("me");
    b.at.cookie = "ben-1";
    for (let i = 0; i < 2; i++) await expect(b.answer()).rejects.toThrow("Someone else signed in");
    expect(b.answers()).toBe(0);
    // Sign out still signs this browser out.
    await b.client.call("logout");
    b.at.cookie = "ben-1";
    // The page is told who is there now: from then on it is theirs.
    await b.client.call("me");
    await b.answer();
    expect(b.answers()).toBe(1);
  });

  /** As WebKit at a bare IPv6 address: the server has the session's cookie, the page can't read it. */
  function hidden() {
    const at = { session: "ana-1" };
    const f = fakeFetch({
      "GET /api/v1/me": () => ({ body: { owner_id: at.session.split("-")[0]!, csrf: at.session } }),
      "POST /api/v1/auth/login": () => ({ status: 401, body: { error: { kind: "unauthorized", message: "wrong password" } } }),
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    const client = createClient({ fetch: f.fetch, csrf: () => undefined });
    const answer = () => client.call("answer", { params: { id: "q_1" }, body: { choice: "yes" } });
    const sent = (path: string) => f.calls.filter((c) => c.url.endsWith(path)).map((c) => c.headers["X-Cadenza-CSRF"]);
    const wrongPassword = () => client.call("login", { body: { password: "x" } }).catch(() => undefined);
    return { at, client, answer, sent, wrongPassword };
  }

  it("asks the server for its value when the page can't read the cookie of its own address", async () => {
    const b = hidden();
    await b.answer();
    await b.answer();
    expect(b.sent("/answer")).toEqual(["ana-1", "ana-1"]);
    expect(b.sent("/me")).toHaveLength(1);
  });

  it("sends no change of one person as somebody else when the page can't read the cookie", async () => {
    const b = hidden();
    await b.client.call("me");
    await b.wrongPassword();
    b.at.session = "ben-1";
    for (let i = 0; i < 2; i++) await expect(b.answer()).rejects.toThrow("Someone else signed in");
    expect(b.sent("/answer")).toEqual([]);
    // Sign out still signs this browser out.
    await b.client.call("logout");
    expect(b.sent("/logout")).toEqual(["ben-1"]);
  });

  it("sends the changes of a person who signed in again", async () => {
    const b = browser();
    await b.client.call("me");
    b.at.cookie = "ana-2";
    await b.answer();
    expect(b.answers()).toBe(1);
  });
});

it("only sends the drawings header to another origin after its version advertises it", async () => {
  const base = "https://api.example.com";
  let features: string[] = [];
  const f = fakeFetch({
    [`GET ${base}/api/v1/version`]: () => ({ body: { features } }),
    [`GET ${base}/api/v1/threads/t1`]: () => ({ body: { posts: [] } }),
  });
  const client = createClient({ baseUrl: base, fetch: f.fetch, showsAuthors: "asked", showsDrawings: true });
  for (const list of [[], ["drawings"]]) {
    features = list;
    await client.call("version");
    await client.call("thread-view", { params: { id: "t1" } });
  }
  expect(f.calls.map((c) => c.headers["Cadenza-App-Shows"])).toEqual([undefined, undefined, undefined, "drawings"]);
});
