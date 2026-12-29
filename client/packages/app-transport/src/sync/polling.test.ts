/** SyncEngine without a live stream: polling, resets and back-off. */
import { describe, expect, it, vi } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

describe("SyncEngine polling", () => {
  it("finds the newest change number, then polls after it", async () => {
    const full = Array.from({ length: 500 }, (_, i) => ev(i + 1, "post.added", "t1"));
    const responses: EventList[] = [
      { events: full, last: 500 },
      { events: [ev(501, "post.added", "t1")], last: 501 },
      { events: [ev(502, "thread.created", "t2")], last: 502 },
    ];
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", 1)] } }),
      "GET /api/v1/events": () => ({ body: responses.shift() ?? { events: [], last: 502 } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    const eventCalls = () => f.calls.filter((c) => c.url.startsWith("/api/v1/events")).map((c) => c.url);
    expect(eventCalls()).toEqual(["/api/v1/events?after=0&latest=true", "/api/v1/events?after=500"]);
    expect(sync.getState().cursor).toBe(501);
    expect(sync.getState().connection).toBe("polling");
    await flush(1000);
    expect(eventCalls().at(-1)).toBe("/api/v1/events?after=501");
    expect(sync.getState().cursor).toBe(502);
    sync.stop();
  });

  it("handles reset while polling by starting over", async () => {
    const responses: EventList[] = [
      { events: [], reset: true, last: 900 },
      { events: [], last: 900 },
    ];
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } });
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: responses.shift() ?? { events: [], last: 900 } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    expect(sync.getState().cursor).toBe(0);
    await flush(1000);
    expect(sync.getState().cursor).toBe(900);
    sync.stop();
  });

  it("keeps the saved copy and backs off while offline", async () => {
    let down = true;
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
    });
    const fetchFn = (async (i: RequestInfo | URL, init?: RequestInit) => {
      if (down) throw new TypeError("offline");
      return f.fetch(i, init);
    }) as typeof fetch;
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [thread("c", 1)], threads: {}, order: [], cursor: 1 } });
    const sync = new SyncEngine({ client: createClient({ fetch: fetchFn }), storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    expect(sync.getState().connection).toBe("offline");
    expect(sync.getState().inbox[0]!.id).toBe("c");
    down = false;
    await flush(1000);
    expect(sync.getState().connection).toBe("offline"); // still waiting: backoff is 2 s
    await flush(1000);
    expect(sync.getState().connection).toBe("polling");
    expect(sync.getState().error).toBeUndefined();
    sync.stop();
  });

  it("asks for changes at once when another call was answered, and says so when that fails", async () => {
    let down = true;
    const f = fakeFetch({ "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }) });
    const fetchFn = (async (i: RequestInfo | URL, init?: RequestInit) => {
      if (down) throw new TypeError("offline");
      return f.fetch(i, init);
    }) as typeof fetch;
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 1 } });
    const sync = new SyncEngine({ client: createClient({ fetch: fetchFn }), storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    sync.answered();
    expect(sync.getState().connection).toBe("connecting");
    await flush(10);
    expect(sync.getState().connection).toBe("offline");
    down = false;
    sync.answered();
    await flush(10);
    expect(sync.getState().connection).toBe("polling");
    sync.answered();
    await flush(10);
    expect(f.calls).toHaveLength(1);
    sync.stop();
  });

  it("waits the default 5 s between polls when pollMs is passed as undefined", async () => {
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: { events: [], last: 3 } }),
    });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: null,
      pollMs: undefined,
    });
    await sync.start();
    await flush(10);
    const polls = () => f.calls.filter((c) => c.url.startsWith("/api/v1/events")).length;
    expect(polls()).toBe(1);
    await flush(4900);
    expect(polls()).toBe(1);
    await flush(200);
    expect(polls()).toBe(2);
    sync.stop();
  });

  it("backs off from the default delay while offline when pollMs is passed as undefined", async () => {
    let calls = 0;
    const fetchFn = (async () => {
      calls++;
      throw new TypeError("connection refused");
    }) as unknown as typeof fetch;
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 4 } });
    const sync = new SyncEngine({
      client: createClient({ fetch: fetchFn }),
      storage,
      eventSource: null,
      pollMs: undefined,
      debounceMs: undefined,
    });
    await sync.start();
    await flush(9_000);
    expect(calls).toBe(1); // the next try is 10 s after the first failure
    await flush(1_100);
    expect(calls).toBe(2);
    sync.stop();
  });

  it("stops polling when not logged in", async () => {
    const f = fakeFetch({ "GET /api/v1/events": () => ({ status: 401, body: { error: { kind: "unauthorized", message: "log in" } } }) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    expect(sync.getState().error?.unauthorized).toBe(true);
    const n = f.calls.length;
    await flush(10_000);
    expect(f.calls.length).toBe(n);
    sync.stop();
  });

  it.each([-86_400_000, -900_000, 900_000, 86_400_000])(
    "asks again after the wait the server named when the clock is set by %d ms meanwhile",
    async (jump) => {
      let limited = true;
      const wait = { status: 429, body: { error: { kind: "rate_limited", message: "too many", retry_after: 30 } } };
      const f = fakeFetch({ "GET /api/v1/events": () => (limited ? wait : { body: { events: [], last: 1 } }) });
      const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 1 } });
      const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null, pollMs: 1000 });
      await sync.start();
      await flush(10);
      expect(sync.getState().error?.retryAfter).toBe(30);
      limited = false;
      vi.setSystemTime(Date.now() + jump);
      await flush(31_000);
      expect(sync.getState().connection).toBe("polling");
      sync.stop();
    },
  );
});

it("starts from the cursor and owned ids without receiving changes or summaries", async () => {
  const f = fakeFetch({
    "GET /api/v1/events": () => ({ body: { events: [], last: 700 } }),
    "GET /api/v1/threads": () => ({ body: { threads: [], ids: ["a", "b"] } }),
  });
  const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: null });
  await sync.start();
  await flush(10);
  const state = sync.getState();
  sync.stop();
  expect(state.cursor).toBe(700);
  expect(f.calls.map((c) => c.url)).toContain("/api/v1/threads?ids=true");
  expect(state.inbox.map((t) => t.id)).toEqual(["a", "b"]);
});
