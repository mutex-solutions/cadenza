/** SyncEngine removes threads the server says are gone from its cache and saved copy. */
import { describe, expect, it, vi } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

const SAVED = {
  v: 1,
  inbox: [thread("dead", 1)],
  threads: { dead: threadView("dead", 1) },
  order: ["dead"],
  cursor: 1,
};

function saved(storage: KV) {
  return (storage as ReturnType<typeof memoryStorage>).dump()["sync:v1"] as {
    inbox: unknown[];
    threads: Record<string, unknown>;
    order: string[];
  };
}

function routes() {
  return {
    "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
  };
}

describe("SyncEngine cache eviction", () => {
  it("evicts a cached thread after an authoritative 404 and removes it from the saved copy", async () => {
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const f = fakeFetch({
      ...routes(),
      "GET /api/v1/threads/dead": () => ({ status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    expect((await sync.openThread("dead")).thread.id).toBe("dead");
    await flush(10);
    expect(sync.getState().threads.dead).toBeUndefined();
    expect(sync.getState().inbox).toEqual([]);
    expect(sync.getState().unavailable.dead?.kind).toBe("not_found");
    const copy = saved(storage);
    expect(copy.threads).toEqual({});
    expect(copy.inbox).toEqual([]);
    expect(copy.order).toEqual([]);
    await expect(sync.openThread("dead")).rejects.toThrow("No such artifact");
    sync.stop();
  });

  it("keeps the saved copy when the server is too old to know the address, and says so for one that isn't saved", async () => {
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const old = () => new Response("404 page not found", { status: 404, headers: { "Cadenza-Server-Version": "0.2.8" } });
    const f = fakeFetch(routes());
    const client = createClient({ fetch: async (url, init) => (String(url).includes("/threads/") ? old() : f.fetch(url, init)) });
    const onGone = vi.fn();
    const sync = new SyncEngine({ client, storage, eventSource: null, onGone });
    await sync.start();
    await sync.openThread("dead");
    await flush(10);
    expect(sync.getState().threads.dead).toBeDefined();
    expect(onGone).not.toHaveBeenCalled();
    await expect(sync.openThread("other")).rejects.toThrow("older Cadenza");
    sync.stop();
  });

  it("drops the saved view of a thread that only a newer app may open, keeps its row, and shows it once it opens", async () => {
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    let old = true;
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => ({ body: { threads: [thread("dead", 1)] } }),
      "GET /api/v1/threads/dead": () =>
        old
          ? { status: 409, body: { error: { kind: "conflict", message: "update the app to open this", reason: "needs_update" } } }
          : { body: threadView("dead", 2) },
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await sync.openThread("dead").catch(() => undefined);
    await flush(10);
    expect(sync.getState().threads.dead).toBeUndefined();
    expect(sync.getState().unavailable.dead?.reason).toBe("needs_update");
    expect(sync.getState().inbox).toHaveLength(1);
    expect(saved(storage).threads).toEqual({});
    old = false;
    await sync.openThread("dead");
    expect(sync.getState().unavailable).toEqual({});
    expect(sync.getState().threads.dead).toBeDefined();
    sync.stop();
  });

  it("keeps the cached thread when the refresh fails offline instead of a confirmed 404", async () => {
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const f = fakeFetch(routes());
    const failing = (async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).includes("/api/v1/threads/dead")) throw new TypeError("offline");
      return f.fetch(input, init);
    }) as typeof fetch;
    const sync = new SyncEngine({ client: createClient({ fetch: failing }), storage, eventSource: null });
    await sync.start();
    expect((await sync.openThread("dead")).thread.id).toBe("dead");
    await flush(10);
    expect(sync.getState().threads.dead?.thread.id).toBe("dead");
    expect(saved(storage).threads.dead).toBeTruthy();
    sync.stop();
  });

  it("keeps an eviction when backgrounded immediately and restarts on the same engine", async () => {
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const f = fakeFetch({
      ...routes(),
      "GET /api/v1/threads/dead": () => ({ status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await expect(sync.refreshThread("dead")).rejects.toThrow("No such artifact");
    // Background immediately, before any timer runs, then foreground again.
    sync.stop();
    await sync.start();
    expect(sync.getState().threads.dead).toBeUndefined();
    expect(saved(storage).threads.dead).toBeUndefined();
    sync.stop();
  });

  /** t1, open on a screen, deleted and then brought back elsewhere. */
  async function deletedWhileOpen(libraryOnly = false) {
    const server = { gone: false };
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: server.gone ? [] : [thread("t1", 1)] } }),
      "GET /api/v1/threads/t1": () =>
        server.gone ? { status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } } : { body: threadView("t1", 1) },
    });
    const sync = new SyncEngine({
      libraryOnly,
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
    });
    await sync.start();
    const es = FakeES.last!;
    es.emit("ready");
    await flush();
    await sync.openThread("t1");
    server.gone = true;
    es.emit("change", ev(2, "artifact.deleted", "t1"));
    await flush();
    expect(sync.getState().unavailable.t1).toBeDefined();
    server.gone = false;
    return { sync, es };
  }

  it.each(["share.decided", "shared.changed"])("closes somebody else's artifact you left on another device, told by %s", async (kind) => {
    const server = { left: false };
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/t1": () =>
        server.left ? { status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } } : { body: threadView("t1", 1) },
    });
    const client = createClient({ fetch: f.fetch });
    const sync = new SyncEngine({ client, storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    await sync.openThread("t1");
    server.left = true;
    // Its event names the artifact only in ref.
    FakeES.last!.emit("change", { ...ev(2, kind, ""), ref: "t1" });
    await flush();
    expect(sync.getState().unavailable.t1?.kind).toBe("not_found");
    sync.stop();
  });

  it("loads a thread again when a change says it is back", async () => {
    const { sync, es } = await deletedWhileOpen();
    es.emit("change", ev(3, "artifact.restored", "t1"));
    await flush();
    expect(sync.getState().threads.t1?.thread.id).toBe("t1");
    expect(sync.getState().unavailable).toEqual({});
    sync.stop();
  });

  // The server names the artifact only in ref, also for who left it (share_answer.go, Leave).
  it.each([
    ["it closes to you while it is open", "shared.changed"],
    ["you left it on another device", "share.decided"],
  ])("lets go of somebody else's artifact, and its saved copy, when %s", async (_, kind) => {
    const server = { closed: false };
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/t1": () =>
        server.closed
          ? { status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } }
          : { body: threadView("t1", 1) },
    });
    const storage = memoryStorage();
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u) });
    await sync.start();
    const es = FakeES.last!;
    es.emit("ready");
    await flush();
    await sync.openThread("t1");
    server.closed = true;
    es.emit("change", { ...ev(2, kind), ref: "t1" });
    await flush();
    expect(sync.getState().threads.t1).toBeUndefined();
    expect(sync.getState().unavailable.t1?.kind).toBe("not_found");
    sync.stop();
    expect(saved(storage).threads.t1).toBeUndefined();
  });

  it.each([true, false])("loads a thread again when only the list says it is back (libraryOnly: %s)", async (libraryOnly) => {
    const { sync, es } = await deletedWhileOpen(libraryOnly);
    es.emit("open");
    es.emit("ready");
    await flush(400);
    expect(sync.getState().threads.t1?.thread.id).toBe("t1");
    sync.stop();
  });
});
