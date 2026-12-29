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

  it.each([
    [20, true],
    [21, false],
  ])("read on another device as it was at %i, a kept artifact changed at 21 stays new: %s, without a request", async (at, unread) => {
    let events: object[] = [];
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events, last: 1 + events.length } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/t_1": () => ({ body: { ...threadView("t_1"), thread: thread("t_1", 1, { unread: true, updated_at: 21 }) } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null, pollMs: 100 });
    await sync.start();
    await sync.refreshThread("t_1");
    await vi.advanceTimersByTimeAsync(1000);
    const heard = vi.fn();
    sync.onChange(heard);
    f.calls.length = 0;
    events = [{ seq: 2, kind: "device.changed", ref: "t_1", at }];
    await vi.advanceTimersByTimeAsync(1000);
    sync.stop();
    expect(sync.getState().cursor).toBe(2);
    expect(sync.getState().threads.t_1!.thread.unread).toBe(unread);
    expect(heard).not.toHaveBeenCalled();
    expect(f.calls.map((c) => c.url).filter((u) => !u.startsWith("/api/v1/events"))).toEqual([]);
  });

  it("still tells the screens of a device that changed and of other news that names an artifact, and leaves the mark", async () => {
    let page = { events: [] as object[], last: 1 };
    const f = fakeFetch({
      "GET /api/v1/events": () => {
        const body = page;
        page = { events: [], last: page.last };
        return { body };
      },
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/threads/t_1": () => ({ body: { ...threadView("t_1"), thread: thread("t_1", 1, { unread: true, updated_at: 21 }) } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null, pollMs: 100 });
    await sync.start();
    await sync.refreshThread("t_1");
    await vi.advanceTimersByTimeAsync(1000);
    const heard: string[] = [];
    sync.onChange((e) => e && heard.push(`${e.kind} ${e.ref}`));
    page = {
      events: [
        { seq: 2, kind: "device.changed", ref: "d_1", at: 30 },
        { seq: 3, kind: "artifact.published", thread: "t_1", ref: "t_1", at: 30 },
      ],
      last: 3,
    };
    await vi.advanceTimersByTimeAsync(1000);
    sync.stop();
    expect(heard).toEqual(["device.changed d_1", "artifact.published t_1"]);
    expect(sync.getState().threads.t_1!.thread.unread).toBe(true);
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
