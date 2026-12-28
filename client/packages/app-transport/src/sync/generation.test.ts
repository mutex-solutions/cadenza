/** SyncEngine applies only the newest response for each key, even across stop/start. */
import { describe, expect, it } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

function savedView(updated: number) {
  return { v: 1, inbox: [thread("t1", updated)], threads: { t1: threadView("t1", updated) }, order: ["t1"], cursor: 1 };
}

const stored = (storage: KV) =>
  (storage as ReturnType<typeof memoryStorage>).dump()["sync:v1"] as {
    threads: Record<string, { thread: { updated_at: number } }>;
  };

function baseRoutes(threadRoute: (call: number) => unknown) {
  let calls = 0;
  return fakeFetch({
    "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    "GET /api/v1/threads/t1": () => threadRoute(++calls) as never,
  });
}

describe("SyncEngine response generations", () => {
  it("a read that started before a session change cannot satisfy it", async () => {
    const f = baseRoutes((n) => ({ body: threadView("t1", n) }));
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    const earlier = sync.refreshThread("t1");
    sync.scheduleThread("t1");
    await earlier;
    await flush();
    expect(sync.getState().threads.t1?.thread.updated_at).toBe(2);
    sync.stop();
  });

  it("retries a queued thread refresh that became stale while offline", async () => {
    const rejects: ((err: Error) => void)[] = [];
    let threadCalls = 0;
    const f = fakeFetch({
      "GET /api/v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        return { body: { events: [ev(2, "post.added", "t1")].filter((e) => e.seq > after), last: 2 } };
      },
      "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", 1)] } }),
      "GET /api/v1/threads/t1": () => {
        threadCalls++;
        if (threadCalls <= 2) {
          return new Promise<{ body: unknown }>((_, reject) => {
            rejects.push(reject);
          });
        }
        return { body: threadView("t1", 3) };
      },
    });
    const storage = memoryStorage({ "sync:v1": structuredClone(savedView(1)) });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage,
      eventSource: null,
      pollMs: 10_000,
      debounceMs: 150,
    });
    await sync.start();
    await flush(10);
    expect(sync.getState().cursor).toBe(2);
    await flush(150);
    expect(threadCalls).toBe(1);
    const manual = sync.refreshThread("t1");
    await flush(0);
    expect(threadCalls).toBe(2);
    rejects[1]?.(new TypeError("offline"));
    await expect(manual).rejects.toThrow("Can't reach the Cadenza server");
    rejects[0]?.(new TypeError("offline"));
    await flush(10);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(1);
    expect(stored(storage).threads.t1!.thread.updated_at).toBe(1);

    await flush(300);
    expect(threadCalls).toBe(3);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(3);
    expect(stored(storage).threads.t1!.thread.updated_at).toBe(3);
    expect(sync.getState().error).toBeUndefined();
    sync.stop();
  });

  it("keeps the newer thread response when an older request finishes last", async () => {
    const resolvers: ((res: { body: unknown }) => void)[] = [];
    const f = baseRoutes(
      () =>
        new Promise<{ body: unknown }>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const storage = memoryStorage({ "sync:v1": structuredClone(savedView(1)) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await flush(10);

    const older = sync.refreshThread("t1");
    const newer = sync.refreshThread("t1");
    await flush(0);
    expect(resolvers).toHaveLength(2);
    const [resolveOlder, resolveNewer] = resolvers;
    if (!resolveOlder || !resolveNewer) throw new Error("both requests should be pending");
    resolveNewer({ body: threadView("t1", 3) });
    await newer;
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(3);
    resolveOlder({ body: threadView("t1", 2) });
    await older;
    await flush(10);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(3);
    expect(stored(storage).threads.t1!.thread.updated_at).toBe(3);
    sync.stop();
  });

  it("does not let an older success resurrect a thread evicted by a confirmed 404", async () => {
    let resolveOlder!: (res: { body: unknown }) => void;
    let calls = 0;
    const f = baseRoutes((n) => {
      calls = n;
      if (n === 1) {
        return new Promise<{ body: unknown }>((resolve) => {
          resolveOlder = resolve;
        });
      }
      return { status: 404, body: { error: { kind: "not_found", message: "No such artifact" } } };
    });
    const storage = memoryStorage({ "sync:v1": structuredClone(savedView(1)) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await flush(10);

    const older = sync.refreshThread("t1");
    await flush(0);
    const removal = sync.refreshThread("t1");
    await expect(removal).rejects.toThrow("No such artifact");
    expect(calls).toBe(2);
    expect(sync.getState().threads.t1).toBeUndefined();
    resolveOlder({ body: threadView("t1", 99) });
    await older;
    await flush(10);
    expect(sync.getState().threads.t1).toBeUndefined();
    expect(stored(storage).threads.t1).toBeUndefined();
    sync.stop();
  });

  it("ignores an in-flight response that resolves after stop and restart", async () => {
    let resolveOld!: (res: { body: unknown }) => void;
    const f = baseRoutes(
      () =>
        new Promise<{ body: unknown }>((resolve) => {
          resolveOld = resolve;
        }),
    );
    const storage = memoryStorage({ "sync:v1": structuredClone(savedView(1)) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await flush(10);
    const old = sync.refreshThread("t1");
    await flush(0);
    sync.stop();
    resolveOld({ body: threadView("t1", 50) });
    await old;
    await sync.start();
    await flush(10);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(1);
    expect(stored(storage).threads.t1!.thread.updated_at).toBe(1);
    sync.stop();
  });

  it("keeps a thread opened just before a restart when nothing else shows it", async () => {
    let resolveOpen!: (res: { body: unknown }) => void;
    const f = baseRoutes(
      () =>
        new Promise<{ body: unknown }>((resolve) => {
          resolveOpen = resolve;
        }),
    );
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null });
    await sync.start();
    await flush(10);
    const opened = sync.openThread("t1");
    await flush(0);
    // The app goes to the back and comes forward again, as it does for a link opened from another app.
    sync.stop();
    await sync.start();
    resolveOpen({ body: threadView("t1", 7) });
    await opened;
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(7);
    sync.stop();
  });

  it("drops a thread that was loading when you signed out", async () => {
    let resolveOpen!: (res: { body: unknown }) => void;
    const f = baseRoutes(
      () =>
        new Promise<{ body: unknown }>((resolve) => {
          resolveOpen = resolve;
        }),
    );
    const storage = memoryStorage();
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await flush(10);
    const opened = sync.openThread("t1");
    await flush(0);
    await sync.clear();
    resolveOpen({ body: threadView("t1", 7) });
    await opened;
    expect(sync.getState().threads.t1).toBeUndefined();
  });

  it("drops an older answer after a newer one, and owes no more reads then", async () => {
    let inboxCalls = 0;
    const resolvers: ((res: { body: unknown }) => void)[] = [];
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => {
        inboxCalls++;
        return { body: { threads: [thread("t1", 1)] } };
      },
      "GET /api/v1/threads/t1": () =>
        new Promise<{ body: unknown }>((resolve) => {
          resolvers.push(resolve);
        }),
    });
    const storage = memoryStorage({ "sync:v1": structuredClone(savedView(1)) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u) });
    await sync.start();
    FakeES.last!.emit("open");
    await flush(150);
    expect(inboxCalls).toBe(1);
    expect(resolvers).toHaveLength(1);

    const manual = sync.refreshThread("t1");
    await flush(0);
    expect(resolvers).toHaveLength(2);
    const [resolveReload, resolveManual] = resolvers;
    if (!resolveReload || !resolveManual) throw new Error("both requests should be pending");
    resolveManual({ body: threadView("t1", 3) });
    await manual;
    resolveReload({ body: threadView("t1", 2) });
    await flush(10);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(3);

    // The newer answer was asked for after the stream opened, so nothing is owed: no third read.
    await flush(350);
    expect(inboxCalls).toBe(1);
    expect(resolvers).toHaveLength(2);
    expect(stored(storage).threads.t1!.thread.updated_at).toBe(3);
    sync.stop();
  });

  it("does not fail an in-flight initialization when a change arrives", async () => {
    let inboxCalls = 0;
    let resolveInbox!: (res: { body: unknown }) => void;
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /api/v1/threads": () => {
        inboxCalls++;
        return new Promise<{ body: unknown }>((resolve) => {
          resolveInbox = resolve;
        });
      },
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    FakeES.last!.emit("open");
    await flush(150);
    expect(inboxCalls).toBe(1);
    FakeES.last!.emit("change", ev(2, "post.added"));
    resolveInbox({ body: { threads: [thread("t1", 1)] } });
    await flush(10);
    expect(sync.getState().ready).toBe(true);
    expect(sync.getState().inbox.map((t) => t.id)).toEqual(["t1"]);
    expect(inboxCalls).toBe(1);
    sync.stop();
  });
});
