/** SyncEngine over server-sent events. */
import { describe, expect, it, vi } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { STREAM_OPEN_MS } from "./defaults.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

describe("SyncEngine with server-sent events", () => {
  it("loads the inbox on ready, follows changes and refreshes open threads", async () => {
    let inbox = [thread("t1", 1)];
    let view = threadView("t1", 1);
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: inbox } }),
      "GET /api/v1/threads/t1": () => ({ body: view }),
    });
    const storage = memoryStorage();
    const onEvent = vi.fn();
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u), onEvent });
    await sync.start();
    expect(FakeES.urls).toEqual(["/api/v1/events/stream"]);
    expect(sync.getState().connection).toBe("connecting");

    FakeES.last!.emit("ready");
    await flush();
    let s = sync.getState();
    expect(s.connection).toBe("live");
    expect(s.ready).toBe(true);
    expect(s.inbox.map((t) => t.id)).toEqual(["t1"]);

    await sync.openThread("t1");
    inbox = [thread("t1", 2, { open_questions: 1, unread: true }), thread("t2", 2, { unread: true })];
    view = threadView("t1", 2);
    FakeES.last!.emit("change", ev(7, "question.asked", "t1"), "7");
    FakeES.last!.emit("change", ev(8, "thread.created", "t2"), "8");
    await flush();
    s = sync.getState();
    expect(s.cursor).toBe(8);
    expect(s.inbox.map((t) => t.id)).toEqual(["t1", "t2"]);
    expect(s.threads.t1!.thread.updated_at).toBe(2);
    expect(s.inbox[0]!.unread).toBe(true);
    expect(s.inbox[1]!.unread).toBe(true);
    expect(onEvent).toHaveBeenCalledTimes(2);
    // Changes in a burst are fetched once.
    expect(f.calls.filter((c) => c.url === "/api/v1/threads/t1")).toHaveLength(2);

    // The copy is saved for next time.
    await flush(10);
    const saved = storage.dump()["sync:v1"] as { cursor: number; threads: Record<string, unknown> };
    expect(saved.cursor).toBe(8);
    expect(Object.keys(saved.threads)).toEqual(["t1"]);
    sync.stop();
    expect(FakeES.last!.closed).toBe(true);
  });

  it("opens instantly from the saved copy and resumes after its cursor", async () => {
    const storage = memoryStorage({
      "sync:v1": { v: 1, inbox: [thread("old", 3)], threads: { old: threadView("old", 3) }, order: ["old"], cursor: 42 },
    });
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [thread("old", 3)] } }),
      "GET /api/v1/threads/old": () => ({ body: threadView("old", 3) }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u) });
    await sync.start();
    const s = sync.getState();
    expect(s.ready && s.fromCache).toBe(true);
    expect(s.inbox[0]!.id).toBe("old");
    expect(f.calls).toHaveLength(0);
    expect(FakeES.urls).toEqual(["/api/v1/events/stream?after=42"]);
    // A cached thread is returned at once and refreshed in the background.
    const v = await sync.openThread("old");
    expect(v.thread.id).toBe("old");
    FakeES.last!.emit("open");
    await flush();
    expect(sync.getState().fromCache).toBe(false);
    sync.stop();
  });

  it("reloads everything on reset", async () => {
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 5 } });
    const f = fakeFetch({ "GET /api/v1/threads": () => ({ body: { threads: [thread("n", 9)] } }) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u) });
    await sync.start();
    const first = FakeES.last!;
    first.emit("reset");
    await flush();
    expect(first.closed).toBe(true);
    expect(sync.getState().cursor).toBe(0);
    expect(sync.getState().inbox[0]!.id).toBe("n");
    expect(FakeES.urls.at(-1)).toBe("/api/v1/events/stream");
    sync.stop();
  });

  it("polls at once when the server refuses the stream, and tries it again on reconnect", async () => {
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: { events: [], last: 12 } }),
    });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
      pollMs: 1000,
    });
    await sync.start();
    // What an EventSource does with an answer such as 429: it closes and does not retry.
    const refused = FakeES.last!;
    refused.readyState = 2;
    refused.onerror?.({} as never);
    await flush(3500);
    expect(sync.getState().connection).toBe("polling");
    expect(FakeES.urls).toHaveLength(1);
    expect(f.calls.filter((c) => c.url.startsWith("/api/v1/events")).length).toBeLessThanOrEqual(5);
    sync.reconnect();
    expect(FakeES.urls).toHaveLength(2);
    sync.stop();
  });

  it("falls back to polling after repeated stream errors", async () => {
    const pages: EventList[] = [{ events: [], last: 12 }];
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: pages.shift() ?? { events: [], last: 12 } }),
    });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
      pollMs: 1000,
    });
    await sync.start();
    const es = FakeES.last!;
    es.onerror?.({} as never);
    es.onerror?.({} as never);
    expect(sync.getState().connection).toBe("connecting");
    es.onerror?.({} as never);
    expect(es.closed).toBe(true);
    await flush(10);
    expect(sync.getState().connection).toBe("polling");
    expect(sync.getState().cursor).toBe(12);
    sync.stop();
  });

  it("asks the ordinary way when a stream gets no answer, and the open artifact is current again", async () => {
    let now = 1;
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", now)] } }),
      "GET /api/v1/threads/t1": () => ({ body: threadView("t1", now) }),
      "GET /api/v1/events": () => ({ body: { events: now === 2 ? [ev(8, "question.asked", "t1")] : [], last: now === 2 ? 8 : 7 } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    FakeES.last!.emit("ready");
    FakeES.last!.emit("change", ev(7, "post.added", "t1"), "7");
    await sync.openThread("t1");
    await flush();
    sync.rest();
    await flush();
    // The network went away without a word: the new stream neither opens nor fails.
    now = 2;
    sync.wake();
    const silent = FakeES.last!;
    await flush(STREAM_OPEN_MS + 1000);
    expect(silent.closed).toBe(true);
    expect(sync.getState().connection).toBe("polling");
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    sync.stop();
  });

  it("also gives up on a stream that failed once and gets no answer when it tries again", async () => {
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
    });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    const es = FakeES.last!;
    es.emit("ready");
    await flush(STREAM_OPEN_MS * 3);
    // Open and quiet is not silent: nothing is given up.
    expect(es.closed).toBe(false);
    es.onerror?.({} as never);
    await flush(STREAM_OPEN_MS + 1000);
    expect(es.closed).toBe(true);
    expect(sync.getState().connection).toBe("polling");
    sync.stop();
  });

  it("keeps a stream that opens within the time limit", async () => {
    const f = fakeFetch({ "GET /api/v1/threads": () => ({ body: { threads: [] } }) });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), eventSource: (u) => new FakeES(u) });
    await sync.start();
    const es = FakeES.last!;
    await flush(STREAM_OPEN_MS - 1000);
    es.emit("ready");
    await flush(STREAM_OPEN_MS * 3);
    expect(es.closed).toBe(false);
    expect(sync.getState().connection).toBe("live");
    sync.stop();
  });
});
