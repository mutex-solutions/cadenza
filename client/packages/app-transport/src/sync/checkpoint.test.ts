/** SyncEngine's saved cursor waits for pending refreshes, so backgrounding never skips a change. */
import { describe, expect, it } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage, type KV } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

const SAVED = {
  v: 1,
  inbox: [thread("t1", 1)],
  threads: { t1: threadView("t1", 1) },
  order: ["t1"],
  cursor: 1,
};

/** Answers events after the cursor, and counts inbox refreshes. */
function routes(events: EventList["events"], inbox: () => { body: unknown } | Error) {
  let inboxCalls = 0;
  const f = fakeFetch({
    "GET /api/v1/events": (c) => {
      const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
      return { body: { events: events.filter((e) => e.seq > after), last: 2 } };
    },
    "GET /api/v1/threads": () => {
      inboxCalls++;
      const out = inbox();
      if (out instanceof Error) throw out;
      return out;
    },
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1", 2) }),
  });
  return { f, inboxCalls: () => inboxCalls };
}

const savedCursor = (storage: KV) => (storage as ReturnType<typeof memoryStorage>).dump()["sync:v1"] as { cursor: number };

/** A saved cursor at 1 whose next inbox refresh fails once, then can be healed. */
function flakyInbox() {
  let calls = 0;
  let fail = true;
  const fresh = [thread("t1", 2)];
  const f = fakeFetch({
    "GET /api/v1/events": (c) => {
      const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
      return { body: { events: [ev(2, "post.added")].filter((e) => e.seq > after), last: 2 } };
    },
    "GET /api/v1/threads": () => {
      calls++;
      if (fail) throw new TypeError("offline");
      return { body: { threads: fresh } };
    },
  });
  const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 1 } });
  const sync = new SyncEngine({
    client: createClient({ fetch: f.fetch }),
    storage,
    eventSource: null,
    pollMs: 10_000,
    debounceMs: 150,
  });
  return { sync, storage, fresh, calls: () => calls, heal: () => (fail = false) };
}

describe("SyncEngine checkpoint", () => {
  it("does not advance the saved cursor past a deferred refresh, and recovers on the next start", async () => {
    const fresh = [thread("t1", 2, { open_questions: 1 })];
    const r = routes([ev(2, "question.asked", "t1")], () => ({ body: { threads: fresh } }));
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const client = createClient({ fetch: r.f.fetch });
    const sync = new SyncEngine({ client, storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    expect(sync.getState().cursor).toBe(2);
    expect(savedCursor(storage).cursor).toBe(1);
    // Backgrounding cancels the deferred refresh before it runs.
    sync.stop();
    expect(r.inboxCalls()).toBe(0);

    const next = new SyncEngine({ client, storage, eventSource: null, pollMs: 1000 });
    await next.start();
    await flush(200);
    expect(r.inboxCalls()).toBe(1);
    expect(next.getState().inbox).toEqual(fresh);
    expect(next.getState().threads.t1!.thread.updated_at).toBe(2);
    expect(savedCursor(storage).cursor).toBe(2);
    next.stop();
  });

  it("keeps the cursor when backgrounding while the refresh is in flight, and retries next start", async () => {
    let failInbox = true;
    let release: (() => void) | null = null;
    const fresh = [thread("t1", 2, { open_questions: 1 })];
    const f = fakeFetch({
      "GET /api/v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        const events = [ev(2, "question.asked", "t1")].filter((e) => e.seq > after);
        return { body: { events, last: 2 } };
      },
      "GET /api/v1/threads": () =>
        failInbox
          ? new Promise((_, reject) => {
              release = () => reject(new TypeError("offline"));
            })
          : { body: { threads: fresh } },
      "GET /api/v1/threads/t1": () => ({ body: threadView("t1", 2) }),
    });
    const storage = memoryStorage({ "sync:v1": structuredClone(SAVED) });
    const client = createClient({ fetch: f.fetch });
    const sync = new SyncEngine({ client, storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    await flush(150); // the debounced refresh starts and waits on the inbox request
    sync.stop(); // backgrounded while the request is still in flight
    release!();
    await flush(10);
    expect(savedCursor(storage).cursor).toBe(1);

    failInbox = false;
    const next = new SyncEngine({ client, storage, eventSource: null, pollMs: 1000 });
    await next.start();
    await flush(200);
    expect(next.getState().inbox).toEqual(fresh);
    expect(savedCursor(storage).cursor).toBe(2);
    next.stop();
  });

  it("does not advance the cursor or clear the error when initialization fails, and retries", async () => {
    let down = true;
    const fresh = [thread("t1", 1)];
    const f = fakeFetch({
      "GET /api/v1/events": () => ({ body: { events: [], last: 2 } }),
      "GET /api/v1/threads": () => ({ body: { threads: fresh } }),
    });
    const fetchFn = (async (input: RequestInfo | URL, init?: RequestInit) => {
      if (down && String(input).includes("/api/v1/threads")) throw new TypeError("offline");
      return f.fetch(input, init);
    }) as typeof fetch;
    const storage = memoryStorage();
    const sync = new SyncEngine({ client: createClient({ fetch: fetchFn }), storage, eventSource: null, pollMs: 1000 });
    await sync.start();
    await flush(10);
    expect(sync.getState().cursor).toBe(0);
    expect(sync.getState().ready).toBe(false);
    expect(sync.getState().error?.offline).toBe(true);
    expect(sync.getState().connection).toBe("offline");
    expect(storage.dump()["sync:v1"]).toBeUndefined();

    down = false;
    await flush(2100);
    expect(sync.getState().cursor).toBe(2);
    expect(sync.getState().ready).toBe(true);
    expect(sync.getState().error).toBeUndefined();
    expect(sync.getState().inbox).toEqual(fresh);
    expect(savedCursor(storage).cursor).toBe(2);
    sync.stop();
  });

  it("retries a transient failed refresh until it succeeds", async () => {
    const t = flakyInbox();
    await t.sync.start();
    await flush(10);
    expect(savedCursor(t.storage).cursor).toBe(1);
    await flush(150);
    expect(t.calls()).toBe(1);
    expect(t.sync.getState().error?.offline).toBe(true);
    expect(savedCursor(t.storage).cursor).toBe(1);

    t.heal();
    await flush(350);
    expect(t.calls()).toBe(2);
    expect(t.sync.getState().inbox).toEqual(t.fresh);
    expect(t.sync.getState().error).toBeUndefined();
    expect(savedCursor(t.storage).cursor).toBe(2);
    t.sync.stop();
  });

  it("resolves pending refresh work when a manual refresh succeeds", async () => {
    const t = flakyInbox();
    await t.sync.start();
    await flush(10);
    await flush(150);
    expect(t.calls()).toBe(1);
    expect(savedCursor(t.storage).cursor).toBe(1);

    t.heal();
    await t.sync.refreshInbox();
    await flush(10);
    expect(t.calls()).toBe(2);
    expect(savedCursor(t.storage).cursor).toBe(2);
    await flush(500);
    expect(t.calls()).toBe(2);
    t.sync.stop();
  });

  it("resets the cursor to the checkpoint on restart when no saved copy exists", async () => {
    let failThread = false;
    let version = 1;
    let threadCalls = 0;
    const f = fakeFetch({
      "GET /api/v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        if (after === 0) return { body: { events: [], last: 1 } };
        const events = after < 2 ? [ev(2, "question.asked", "t1")] : [];
        return { body: { events, last: 2 } };
      },
      "GET /api/v1/threads": () => {
        if (failThread) throw new TypeError("offline");
        return { body: { threads: [thread("t1", version)] } };
      },
      "GET /api/v1/threads/t1": () => {
        threadCalls++;
        if (failThread) throw new TypeError("offline");
        return { body: threadView("t1", version) };
      },
    });
    const storage: KV = {
      get: async () => undefined,
      set: async () => {
        throw new Error("storage unavailable");
      },
      delete: async () => undefined,
    };
    const client = createClient({ fetch: f.fetch });
    const sync = new SyncEngine({ client, storage, eventSource: null, pollMs: 1000, debounceMs: 150 });
    await sync.start();
    await flush(10);
    await sync.refreshThread("t1");
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(1);

    failThread = true;
    await flush(1000);
    await flush(150);
    expect(sync.getState().cursor).toBe(2);
    expect(sync.getState().error?.offline).toBe(true);
    sync.stop();

    failThread = false;
    version = 2;
    await sync.start();
    await flush(200);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    expect(threadCalls).toBeGreaterThanOrEqual(3);
    sync.stop();
  });

  it("stops retrying a failed refresh when the server says unauthorized", async () => {
    let inboxCalls = 0;
    const f = fakeFetch({
      "GET /api/v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        return { body: { events: [ev(2, "post.added")].filter((e) => e.seq > after), last: 2 } };
      },
      "GET /api/v1/threads": () => {
        inboxCalls++;
        return { status: 401, body: { error: { kind: "unauthorized", message: "Log in" } } };
      },
    });
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 1 } });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage,
      eventSource: null,
      pollMs: 1_000_000,
      debounceMs: 150,
    });
    await sync.start();
    await flush(10);
    await flush(150);
    expect(inboxCalls).toBe(1);
    await flush(120_000);
    expect(inboxCalls).toBe(1);
    expect(sync.getState().error?.unauthorized).toBe(true);
    sync.stop();
  });
});
