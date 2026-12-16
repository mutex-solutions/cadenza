/** SyncEngine applies only the newest response for each key, even across stop/start. */
import { describe, expect, it } from "vitest";
import { createClient } from "../client.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { flush, installSyncTestClock } from "./test/fakeEventSource.ts";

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
    "GET /v1/events": () => ({ body: { events: [], last: 1 } }),
    "GET /v1/threads": () => ({ body: { threads: [] } }),
    "GET /v1/threads/t1": () => threadRoute(++calls) as never,
  });
}

describe("SyncEngine response generations", () => {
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
});
