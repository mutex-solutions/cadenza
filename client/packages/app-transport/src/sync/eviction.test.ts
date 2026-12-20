/** SyncEngine removes threads the server says are gone from its cache and saved copy. */
import { describe, expect, it } from "vitest";
import { createClient } from "../client.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { flush, installSyncTestClock } from "./test/fakeEventSource.ts";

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
});
