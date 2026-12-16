/** SyncEngine's offline copy: dropping it and keeping it small. */
import { describe, expect, it } from "vitest";
import { createClient } from "../client.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

describe("SyncEngine saved copy", () => {
  it("clear() drops the saved copy", async () => {
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [thread("x")], threads: {}, order: [], cursor: 1 } });
    const f = fakeFetch({
      "GET /v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /v1/threads": () => ({ body: { threads: [] } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    await sync.start();
    await sync.clear();
    expect(storage.dump()["sync:v1"]).toBeUndefined();
    expect(sync.getState().inbox).toEqual([]);
  });

  it("clear() ignores a delayed inbox or thread reply so it cannot repopulate the copy", async () => {
    const storage = memoryStorage();
    let answerInbox!: (r: { body: unknown }) => void;
    let answerThread!: (r: { body: unknown }) => void;
    const f = fakeFetch({
      "GET /v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /v1/threads": () => new Promise((resolve) => (answerInbox = resolve)),
      "GET /v1/threads/a": () => new Promise((resolve) => (answerThread = resolve)),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
    const inbox = sync.refreshInbox();
    const threadLoad = sync.refreshThread("a");
    await sync.clear();
    answerInbox({ body: { threads: [thread("late")] } });
    answerThread({ body: threadView("a") });
    await Promise.all([inbox, threadLoad]);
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
      "GET /v1/events": () => {
        polls += 1;
        return { body: { events: [], last: 1 } };
      },
      "GET /v1/threads": () => ({ body: { threads: [] } }),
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

  it("keeps only the most recent threads in the copy", async () => {
    const f = fakeFetch({
      "GET /v1/events": () => ({ body: { events: [], last: 1 } }),
      "GET /v1/threads": () => ({ body: { threads: [] } }),
      "GET /v1/threads/a": () => ({ body: threadView("a") }),
      "GET /v1/threads/b": () => ({ body: threadView("b") }),
      "GET /v1/threads/c": () => ({ body: threadView("c") }),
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
  });
});
