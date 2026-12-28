/** SyncEngine.markRead: read at once, told to the server. */
import { describe, expect, it, vi } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

describe("markRead", () => {
  it("clears unread at once and tells the server", async () => {
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", 1, { unread: true })] } }),
      "GET /api/v1/threads/t1": () => ({ body: { ...threadView("t1", 1), thread: thread("t1", 1, { unread: true }) } }),
      "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null });
    await sync.refreshInbox();
    await sync.refreshThread("t1");
    const p = sync.markRead("t1");
    expect(sync.getState().inbox[0]!.unread).toBe(false);
    expect(sync.getState().threads.t1!.thread.unread).toBe(false);
    await p;
    const call = f.calls.find((c) => c.url === "/api/v1/threads/t1/read")!;
    expect(call.method).toBe("POST");
    expect(call.body).toBeUndefined();
  });

  it("restores unread and asks the library to catch up after a refusal", async () => {
    const item = thread("t1", 1, { unread: true });
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [item] } }),
      "GET /api/v1/threads/t1": () => ({ body: { ...threadView("t1"), thread: item } }),
      "POST /api/v1/threads/t1/read": () => ({ status: 503, body: {} }),
    });
    const onResync = vi.fn();
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null, onResync });
    await sync.refreshInbox();
    await sync.refreshThread("t1");
    await sync.markRead("t1");
    expect(sync.getState().threads.t1!.thread.unread).toBe(true);
    expect(sync.getState().inbox[0]!.unread).toBe(true);
    expect(onResync).toHaveBeenCalledOnce();
  });

  it("keeps working when the server can't be reached", async () => {
    const sync = new SyncEngine({
      client: createClient({
        fetch: (async () => {
          throw new TypeError("offline");
        }) as typeof fetch,
      }),
      storage: memoryStorage(),
      eventSource: null,
    });
    await expect(sync.markRead("t1")).resolves.toBeUndefined();
    expect(sync.getState().error?.offline).toBe(true);
  });
});
