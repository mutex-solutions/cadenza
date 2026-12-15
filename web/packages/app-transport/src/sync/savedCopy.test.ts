/** SyncEngine's offline copy: dropping it and keeping it small. */
import { describe, expect, it } from "vitest";
import { createClient } from "../client.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { installSyncTestClock } from "./test/fakeEventSource.ts";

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
