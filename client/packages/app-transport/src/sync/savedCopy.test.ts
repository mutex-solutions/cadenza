/** SyncEngine's offline copy: dropping it and keeping it small. */
import { describe, expect, it } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

describe("SyncEngine saved copy", () => {
  it("clear() drops the saved copy", async () => {
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [thread("x")], threads: {}, order: [], cursor: 1 } });
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await sync.clear();
    expect(storage.dump()["sync:v1"]).toBeUndefined();
    expect(sync.getState().inbox).toEqual([]);
  });

  it("ignores requests that finish after clear() so nothing repopulates the memory or saved copy", async () => {
    let release: (() => void) | undefined;
    const gate = new Promise<void>((r) => (release = r));
    const f = fakeFetch({
      "GET /api/v1/threads": async () => {
        await gate;
        return { body: { threads: [thread("old-account")] } };
      },
      "GET /api/v1/threads/a": async () => {
        await gate;
        return { body: threadView("a") };
      },
    });
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [thread("saved")], threads: {}, order: [], cursor: 1 } });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null, pollMs: 1000 });
    const inbox = sync.refreshInbox();
    const one = sync.refreshThread("a");
    await sync.clear();
    release?.();
    await Promise.all([inbox, one]);
    await flush(10);
    expect(sync.getState().inbox).toEqual([]);
    expect(sync.getState().threads).toEqual({});
    expect(storage.dump()["sync:v1"]).toBeUndefined();
  });

  it("clear() cancels a startup still reading the saved copy", async () => {
    let releaseSaved!: (v: unknown) => void;
    const savedGate = new Promise<unknown>((resolve) => (releaseSaved = resolve));
    const storage: KV = {
      async get<T>() {
        return (await savedGate) as T | undefined;
      },
      async set() {},
      async delete() {},
    };
    let polls = 0;
    const f = fakeFetch({
      "GET /api/v1/events": () => {
        polls += 1;
        return { body: { events: [], last: 1 } };
      },
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    const starting = sync.start();
    await sync.clear();
    releaseSaved({ v: 1, inbox: [thread("cached")], threads: {}, order: [], cursor: 1 });
    await starting;
    await flush(10);
    expect(sync.getState().inbox).toEqual([]);
    expect(sync.getState().ready).toBe(false);
    expect(polls).toBe(0);
  });

  /** Storage whose first read waits for release(), as a phone's disk does on a cold start. */
  function slowStorage(saved: unknown) {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    const inner = memoryStorage({ "sync:v1": saved });
    const storage: KV = {
      ...inner,
      async get<T>(key: string) {
        const copy = await inner.get<T>(key);
        await gate;
        return copy;
      },
    };
    return { storage, release, dump: inner.dump };
  }

  it("keeps a thread that arrives while the saved copy is still being read", async () => {
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/tapped": () => ({ body: threadView("tapped") }),
    });
    const saved = { v: 1, inbox: [thread("old")], threads: { old: threadView("old") }, order: ["old"], cursor: 1 };
    const { storage, release, dump } = slowStorage(saved);
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    const starting = sync.start();
    await sync.openThread("tapped");
    await flush(10);
    expect(dump()["sync:v1"]).toEqual(saved); // the half-loaded state must not replace the copy being read
    release();
    await starting;
    await flush(10);
    expect(Object.keys(sync.getState().threads).sort()).toEqual(["old", "tapped"]);
    expect((dump()["sync:v1"] as { order: string[] }).order).toEqual(["tapped", "old"]);
    sync.stop();
  });

  it("keeps a thread found gone while the saved copy is still being read", async () => {
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/old": () => ({ status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } }),
    });
    const { storage, release } = slowStorage({ v: 1, inbox: [], threads: { old: threadView("old") }, order: ["old"], cursor: 1 });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    const starting = sync.start();
    await sync.openThread("old").catch(() => undefined);
    release();
    await starting;
    expect(sync.getState().threads).toEqual({});
    expect(sync.getState().unavailable.old?.kind).toBe("not_found");
    sync.stop();
  });

  it("keeps only the most recent threads in the copy", async () => {
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/a": () => ({ body: threadView("a") }),
      "GET /api/v1/threads/b": () => ({ body: threadView("b") }),
      "GET /api/v1/threads/c": () => ({ body: threadView("c") }),
    });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: null,
      maxCachedThreads: 2,
    });
    await sync.refreshThread("a");
    await sync.refreshThread("b");
    await sync.refreshThread("c");
    expect(Object.keys(sync.getState().threads).sort()).toEqual(["b", "c"]);
    // Eviction must release the bookkeeping too, even in a session that never signs out.
    expect.soft([...sync["threads"]["openedAt"].keys()].sort()).toEqual(["b", "c"]);
    expect(sync["threadGeneration"].size).toBe(0);
  });
});
