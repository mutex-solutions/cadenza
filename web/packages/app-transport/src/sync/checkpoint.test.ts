/** SyncEngine's saved cursor waits for pending refreshes, so backgrounding never skips a change. */
import { describe, expect, it } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../client.ts";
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
    "GET /v1/events": (c) => {
      const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
      return { body: { events: events.filter((e) => e.seq > after), last: 2 } };
    },
    "GET /v1/threads": () => {
      inboxCalls++;
      const out = inbox();
      if (out instanceof Error) throw out;
      return out;
    },
    "GET /v1/threads/t1": () => ({ body: threadView("t1", 2) }),
  });
  return { f, inboxCalls: () => inboxCalls };
}

const savedCursor = (storage: KV) => (storage as ReturnType<typeof memoryStorage>).dump()["sync:v1"] as { cursor: number };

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
      "GET /v1/events": (c) => {
        const after = Number(new URL(c.url, "http://x").searchParams.get("after"));
        const events = [ev(2, "question.asked", "t1")].filter((e) => e.seq > after);
        return { body: { events, last: 2 } };
      },
      "GET /v1/threads": () =>
        failInbox
          ? new Promise((_, reject) => {
              release = () => reject(new TypeError("offline"));
            })
          : { body: { threads: fresh } },
      "GET /v1/threads/t1": () => ({ body: threadView("t1", 2) }),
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
});
