// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it, vi } from "vitest";

const source = readFileSync(new URL("../public/sw.js", import.meta.url), "utf8");

/** from: the address of the page that asks. */
function load({ fetchImpl, wins = [], from = "https://cz.test/" } = {}) {
  const handlers = {};
  const store = new Map();
  const cache = { addAll: vi.fn(async () => {}), put: vi.fn(async (k, v) => store.set(typeof k === "string" ? k : k.url, v)) };
  const caches = {
    open: vi.fn(async () => cache),
    keys: vi.fn(async () => ["old", "cadenza-shell-v1", "cadenza-shell-v2", "cadenza-shows-less"]),
    delete: vi.fn(async () => true),
    has: vi.fn(async () => false),
    match: vi.fn(
      async (k) =>
        store.get(typeof k === "string" ? new URL(k, "https://cz.test").href.replace("https://cz.test", "") || k : k.url) ??
        store.get(typeof k === "string" ? k : k.url),
    ),
  };
  const self = {
    location: { origin: "https://cz.test" },
    addEventListener: (t, f) => (handlers[t] = f),
    skipWaiting: vi.fn(),
    registration: { showNotification: vi.fn(async () => {}) },
    clients: {
      get: vi.fn(async () => ({ url: from })),
      claim: vi.fn(async () => {}),
      matchAll: vi.fn(async () => wins),
      openWindow: vi.fn(async () => {}),
    },
  };
  new Function("self", "caches", "fetch", "Response", source)(self, caches, fetchImpl ?? vi.fn(), Response);
  return { handlers, self, caches, cache, store };
}

function event(extra) {
  const e = { ...extra, waits: [], responded: undefined };
  e.waitUntil = (p) => e.waits.push(p);
  e.respondWith = (p) => (e.responded = p);
  return e;
}

describe("service worker", () => {
  it("shows the server's notification with its title, body and url", async () => {
    const { handlers, self } = load();
    const e = event({
      data: {
        json: () => ({ kind: "question", title: "Claude Code · vm-03", body: "Keep promo visible?", url: "/t/t_81", thread_id: "t_81" }),
      },
    });
    handlers.push(e);
    await Promise.all(e.waits);
    expect(self.registration.showNotification).toHaveBeenCalledWith(
      "Claude Code · vm-03",
      expect.objectContaining({ body: "Keep promo visible?", tag: "t_81", data: { url: "/t/t_81", kind: "question" } }),
    );
  });

  it("says nothing of what it is about while a choice to show less waits, or when the browser can't say", async () => {
    for (const has of [async (name) => name === "cadenza-shows-less", async () => Promise.reject(new Error("blocked"))]) {
      const { handlers, self, caches } = load();
      caches.has = vi.fn(has);
      const e = event({
        data: { json: () => ({ kind: "question", title: "Claude Code", body: "Sell?", url: "/a/t_1", thread_id: "t_1" }) },
      });
      handlers.push(e);
      await Promise.all(e.waits);
      expect(self.registration.showNotification.mock.calls).toEqual([
        ["Cadenza", expect.objectContaining({ body: "Open Cadenza to see it.", tag: "t_1", data: { url: "/a/t_1", kind: "question" } })],
      ]);
    }
  });

  it("rings for a question while an older notification of the same artifact is still there, and keeps one per artifact", async () => {
    const { handlers, self } = load();
    // What the browser does: one with a tag that is there takes its place, silently unless renotify says otherwise.
    const there = new Map();
    let rang = 0;
    self.registration.showNotification = vi.fn(async (title, o) => {
      if (o.renotify && !o.tag) throw new TypeError("renotify needs a tag");
      if (!there.has(o.tag) || o.renotify) rang++;
      there.set(o.tag ?? Symbol(), title);
    });
    const push = async (msg) => {
      const e = event({ data: { json: () => msg } });
      handlers.push(e);
      await Promise.all(e.waits);
    };
    await push({ title: "posted work", url: "/a/t_1", thread_id: "t_1" });
    await push({ title: "is waiting for your answer", url: "/a/t_1", thread_id: "t_1" });
    expect(rang).toBe(2);
    expect([...there.values()]).toEqual(["is waiting for your answer"]);
    // A test or a summary belongs to no artifact.
    await push({ title: "Cadenza", url: "/" });
    await push({ title: "Cadenza", url: "/", thread_id: "" });
    expect(rang).toBe(4);
  });

  it("opens Shared with you for a shared-with-you notification", async () => {
    const win = { url: "https://cz.test/", focus: vi.fn(async () => win), navigate: vi.fn(async () => {}) };
    const { handlers } = load({ wins: [win] });
    const e = event({
      data: { json: () => ({ title: "Mai shared something with you", body: "Open Cadenza to see it.", url: "/shared" }) },
    });
    handlers.push(e);
    await Promise.all(e.waits);
    const click = event({ notification: { close: vi.fn(), data: { url: "/shared" } } });
    handlers.notificationclick(click);
    await Promise.all(click.waits);
    expect(win.navigate).toHaveBeenCalledWith("https://cz.test/shared");
  });

  it("sets the app icon's badge to the server's count where the browser can", async () => {
    const { handlers, self } = load();
    self.navigator = { setAppBadge: vi.fn(async () => {}), clearAppBadge: vi.fn(async () => {}) };
    for (const badge of [3, 0, "x"]) {
      const e = event({ data: { json: () => ({ title: "Claude Code asks a question · vm-03", url: "/a/t_1", badge }) } });
      handlers.push(e);
      await Promise.all(e.waits);
    }
    expect(self.navigator.setAppBadge).toHaveBeenCalledWith(3);
    expect(self.navigator.clearAppBadge).toHaveBeenCalledTimes(1);
  });

  it("falls back to a plain notification for odd payloads and never uses outside URLs", async () => {
    const { handlers, self } = load();
    const e = event({ data: { json: () => ({ url: "https://evil.example/x" }) } });
    handlers.push(e);
    await Promise.all(e.waits);
    expect(self.registration.showNotification).toHaveBeenCalledWith("Cadenza", expect.objectContaining({ data: { url: "/" } }));
  });

  it("opens the thread on click, reusing an open window", async () => {
    const win = { url: "https://cz.test/", focus: vi.fn(async () => win), navigate: vi.fn(async () => {}) };
    const { handlers, self } = load({ wins: [win] });
    const close = vi.fn();
    const e = event({ notification: { close, data: { url: "/t/t_81" } } });
    handlers.notificationclick(e);
    await Promise.all(e.waits);
    expect(close).toHaveBeenCalled();
    expect(win.navigate).toHaveBeenCalledWith("https://cz.test/t/t_81");
    expect(self.clients.openWindow).not.toHaveBeenCalled();
  });

  it("opens a new window when none is open", async () => {
    const { handlers, self } = load();
    const e = event({ notification: { close: vi.fn(), data: { url: "/t/x" } } });
    handlers.notificationclick(e);
    await Promise.all(e.waits);
    expect(self.clients.openWindow).toHaveBeenCalledWith("https://cz.test/t/x");
  });

  it("never touches API calls or file downloads", () => {
    const { handlers } = load();
    for (const path of ["/api/v1/threads", "/blob/abc"]) {
      const e = event({ request: { method: "GET", url: `https://cz.test${path}`, mode: "cors" } });
      handlers.fetch(e);
      expect(e.responded).toBeUndefined();
    }
    const post = event({ request: { method: "POST", url: "https://cz.test/", mode: "navigate" } });
    handlers.fetch(post);
    expect(post.responded).toBeUndefined();
  });

  it("serves the saved shell for page loads when offline", async () => {
    const shell = new Response('<html><body><div id="root"></div></body></html>');
    const fetchImpl = vi.fn(async () => {
      throw new TypeError("offline");
    });
    const { handlers, store } = load({ fetchImpl });
    store.set("/", shell);
    const e = event({ request: { method: "GET", url: "https://cz.test/t/t_1", mode: "navigate" } });
    handlers.fetch(e);
    expect(await e.responded).toBe(shell);
  });

  it("gives the server's start script, and the kept one when the server is away or something else answers", async () => {
    const script = (body) => new Response(body, { headers: { "content-type": "text/javascript" } });
    let answer = async () => script("new");
    const { handlers, store, cache } = load({ fetchImpl: () => answer() });
    const ask = async () => {
      const e = event({ request: { url: "https://cz.test/start.js", method: "GET", mode: "no-cors" } });
      handlers.fetch(e);
      const text = await (await e.responded).clone().text();
      await Promise.all(e.waits);
      return text;
    };
    store.set("/start.js", script("old"));
    expect(await ask()).toBe("new");
    expect(cache.put).toHaveBeenCalledWith("/start.js", expect.anything());
    for (const away of [
      async () => Promise.reject(new TypeError("offline")),
      async () => new Response("Bad gateway", { status: 502 }),
      async () => new Response("<h1>Back soon</h1>", { headers: { "content-type": "text/html" } }),
    ]) {
      answer = away;
      expect(await ask()).toBe("new");
    }
  });

  it("gives the start script before its copy is kept: the page reads nothing else until it has it", async () => {
    const { handlers, cache } = load({ fetchImpl: async () => new Response("new", { headers: { "content-type": "text/javascript" } }) });
    let keep = () => {};
    cache.put = vi.fn(() => new Promise((done) => (keep = done)));
    const e = event({ request: { url: "https://cz.test/start.js", method: "GET", mode: "no-cors" } });
    let answer;
    handlers.fetch(e);
    void e.responded.then((res) => (answer = res));
    await vi.waitFor(() => expect(cache.put).toHaveBeenCalledWith("/start.js", expect.anything()));
    // Everything that can go on while the copy is still being written.
    await new Promise((turn) => setTimeout(turn));
    expect(await answer?.text()).toBe("new");
    // The worker lives until the copy is kept.
    let kept = false;
    void Promise.all(e.waits).then(() => (kept = true));
    await new Promise((turn) => setTimeout(turn));
    expect(e.waits).toHaveLength(1);
    expect(kept).toBe(false);
    keep();
    await vi.waitFor(() => expect(kept).toBe(true));
  });

  it("uses the saved shell on gateway errors only for the app, and only if available", async () => {
    const shell = new Response('<div id="root"></div>');
    for (const status of [502, 503, 504, 522, 404]) {
      const response = new Response("Unavailable", { status, headers: { "content-type": "text/html" } });
      const { handlers, store } = load({ fetchImpl: async () => response });
      const visit = (path) => {
        const e = event({ request: { method: "GET", url: `https://cz.test${path}`, mode: "navigate" } });
        handlers.fetch(e);
        return e.responded;
      };
      expect(await visit("/")).toBe(response);
      store.set("/", shell);
      for (const path of ["/p/copy", "/s/copy", "/invites/id", "/invite/id", "/notice/id", "/healthz"])
        expect(await visit(path)).toBe(response);
      for (const path of ["/", "/a/id"]) expect(await visit(path)).toBe(status === 404 ? response : shell);
    }
  });

  it("saves the shell after a successful page load", async () => {
    const fetchImpl = vi.fn(async () => new Response('<html><body><div id="root"></div></body></html>', { status: 200 }));
    const { handlers, cache } = load({ fetchImpl });
    const e = event({ request: { method: "GET", url: "https://cz.test/", mode: "navigate" } });
    handlers.fetch(e);
    await e.responded;
    expect(cache.put).toHaveBeenCalledWith("/", expect.any(Response));
  });

  it("never replaces the saved shell with a server page or a non-shell response", async () => {
    const shell = new Response('<html><body><div id="root"></div></body></html>');
    const responses = {
      "/healthz": new Response('{"status":"ok"}', { status: 200, headers: { "content-type": "application/json" } }),
      "/.well-known/assetlinks.json": new Response("[]", {
        status: 200,
        headers: { "content-type": "application/json" },
      }),
      "/p/pub123": new Response("<html><main>copy</main></html>", { status: 200, headers: { "content-type": "text/html" } }),
      "/s/priv123": new Response("<html><main>copy</main></html>", { status: 200, headers: { "content-type": "text/html" } }),
      "/l/token123": new Response("<html><main>link</main></html>", { status: 200, headers: { "content-type": "text/html" } }),
      "/elsewhere": new Response("<html><body>other page</body></html>", { status: 200 }),
    };
    const fetchImpl = vi.fn(async (req) => responses[new URL(req.url).pathname]);
    const { handlers, cache, store } = load({ fetchImpl });
    store.set("/", shell);
    for (const path of Object.keys(responses)) {
      const e = event({ request: { method: "GET", url: `https://cz.test${path}`, mode: "navigate" } });
      handlers.fetch(e);
      const res = await e.responded;
      expect(res.ok).toBe(true);
    }
    expect(cache.put).not.toHaveBeenCalled();
    expect(store.get("/")).toBe(shell);
  });

  it("clears private caches on sign-out and on a clear message", async () => {
    const fetchImpl = vi.fn(async () => new Response("{}", { status: 200 }));
    const { handlers, caches } = load({ fetchImpl });
    const e = event({ request: { method: "POST", url: "https://cz.test/api/v1/auth/logout", mode: "cors" } });
    handlers.fetch(e);
    await e.responded;
    expect(caches.delete).toHaveBeenCalledWith("cadenza-shell-v2");
    expect(caches.delete).not.toHaveBeenCalledWith("old");
    caches.delete.mockClear();
    const msg = event({ data: { type: "clear-private-caches" } });
    handlers.message(msg);
    await Promise.all(msg.waits);
    expect(caches.delete).toHaveBeenCalledWith("cadenza-shell-v2");
  });

  it("caches built assets", async () => {
    const fetchImpl = vi.fn(async () => new Response("js", { status: 200, headers: { "content-type": "text/javascript" } }));
    const { handlers, cache } = load({ fetchImpl });
    const req = { method: "GET", url: "https://cz.test/assets/index-abc.js", mode: "cors" };
    const e = event({ request: req });
    handlers.fetch(e);
    await e.responded;
    await new Promise((r) => setTimeout(r, 0));
    expect(cache.put).toHaveBeenCalledWith(req, expect.any(Response));
  });

  it("answers for no page for keys, not even while the server is away, and keeps none as the shell", () => {
    const { handlers, store } = load();
    store.set("/", new Response('<div id="root"></div>'));
    for (const path of ["/settings/agent-keys", "/settings/agent-keys/kr_1"]) {
      const e = event({ request: { method: "GET", url: `https://cz.test${path}`, mode: "navigate" } });
      handlers.fetch(e);
      expect(e.responded).toBeUndefined();
    }
  });

  it("keeps the page for keys under no name of its file: it isn't the app's shell", async () => {
    for (const path of ["/keys-page", "/keys%2Dpage"]) {
      const page = new Response('<meta name="cadenza-page" content="keys" /><div id="root"></div>');
      const { handlers, cache } = load({ fetchImpl: vi.fn(async () => page) });
      const e = event({ request: { method: "GET", url: `https://cz.test${path}`, mode: "navigate" } });
      handlers.fetch(e);
      expect(await e.responded).toBe(page);
      expect(cache.put).not.toHaveBeenCalled();
    }
  });

  it("gives such a page only what the server or its own hashes confirm: never a kept file, and it keeps none", async () => {
    const fresh = new Response("js", { headers: { "content-type": "text/javascript" } });
    const url = "https://cz.test/assets/index-abc.js";
    for (const [from, kept] of [
      ["https://cz.test/settings/agent-keys/kr_1", false],
      ["https://cz.test/settings", true],
    ]) {
      const { handlers, store, cache } = load({ fetchImpl: vi.fn(async () => fresh), from });
      const old = new Response("other");
      store.set(url, old);
      const e = event({ clientId: "c1", request: { method: "GET", url, mode: "cors" } });
      handlers.fetch(e);
      expect(await e.responded).toBe(kept ? old : fresh);
      expect(cache.put).not.toHaveBeenCalled();
    }
  });

  it("neither answers nor keeps a style under the address those pages load it from", () => {
    const { handlers, store } = load({ from: "https://cz.test/settings" });
    const url = "https://cz.test/assets/index-abc.css?keys";
    store.set(url, new Response("other"));
    const e = event({ clientId: "c1", request: { method: "GET", url, mode: "no-cors" } });
    handlers.fetch(e);
    expect(e.responded).toBeUndefined();
  });

  it("drops old caches on activate", async () => {
    const { handlers, caches } = load();
    const e = event({});
    handlers.activate(e);
    await Promise.all(e.waits);
    expect(caches.delete).toHaveBeenCalledWith("old");
    // The cache before this one may hold a proxy's page under a script's address.
    expect(caches.delete).toHaveBeenCalledWith("cadenza-shell-v1");
    expect(caches.delete).not.toHaveBeenCalledWith("cadenza-shell-v2");
    // A new version of the app doesn't end what the person still waits for.
    expect(caches.delete).not.toHaveBeenCalledWith("cadenza-shows-less");
  });

  it("never keeps a web page that answered for a built asset, nor gives it to the page", async () => {
    const page = () => new Response("<h1>Back soon</h1>", { status: 200, headers: { "content-type": "Text/HTML; charset=utf-8" } });
    const { handlers, cache } = load({ fetchImpl: vi.fn(async () => page()) });
    const e = event({ request: { method: "GET", url: "https://cz.test/assets/index-abc.js", mode: "cors" } });
    handlers.fetch(e);
    // WebKit would keep it under the script's address, also over a reload.
    expect((await e.responded).type).toBe("error");
    await new Promise((r) => setTimeout(r, 0));
    expect(cache.put).not.toHaveBeenCalled();
  });

  it("gives the page a script, and an error page that isn't a web page, as they come", async () => {
    for (const [status, type] of [
      [200, "text/javascript"],
      [404, "text/plain"],
    ]) {
      const { handlers } = load({ fetchImpl: vi.fn(async () => new Response("x", { status, headers: { "content-type": type } })) });
      const e = event({ request: { method: "GET", url: "https://cz.test/assets/index-abc.js", mode: "cors" } });
      handlers.fetch(e);
      expect((await e.responded).status).toBe(status);
    }
  });
});
