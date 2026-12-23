/** SyncEngine telling the app when it caught up by reloading, so changes it never saw one by one are not lost. */
import { describe, expect, it, vi } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../client.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

const threads = { "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", 1)] } }) };

/** A fetch that fails like a stopped server while `down` is set. */
function restartable(inner: typeof fetch) {
  const server = { down: false };
  const fetchFn = (async (i: RequestInfo | URL, init?: RequestInit) => {
    if (server.down) throw new TypeError("connection refused");
    return inner(i, init);
  }) as typeof fetch;
  return { server, fetchFn };
}

describe("SyncEngine catching up", () => {
  it("says nothing for the first load of the stream, and tells when the stream opens again", async () => {
    const f = fakeFetch(threads);
    const onResync = vi.fn();
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
      onResync,
    });
    await sync.start();
    const es = FakeES.last!;
    es.emit("open");
    es.emit("ready");
    await flush();
    expect(sync.getState().ready).toBe(true);
    expect(onResync).not.toHaveBeenCalled();

    // The server went away and came back before the browser gave up: the same stream opens again.
    es.onerror?.({} as never);
    es.emit("open");
    es.emit("ready");
    await flush();
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("tells once the server answers again after a restart ended the stream", async () => {
    const f = fakeFetch({ ...threads, "GET /api/v1/events": () => ({ body: { events: [], last: 185 } }) });
    const { server, fetchFn } = restartable(f.fetch);
    const onResync = vi.fn();
    const onEvent = vi.fn();
    const sync = new SyncEngine({
      client: createClient({ fetch: fetchFn }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
      pollMs: 1000,
      onEvent,
      onResync,
    });
    await sync.start();
    const es = FakeES.last!;
    es.emit("ready");
    await flush();
    expect(sync.getState().connection).toBe("live");

    server.down = true;
    for (let i = 0; i < 3; i++) es.onerror?.({} as never);
    await flush(10);
    expect(sync.getState().connection).toBe("offline");
    expect(onResync).not.toHaveBeenCalled();

    // Back up, with changes made meanwhile that no poll will list: the next try is 2 s after the failed one.
    server.down = false;
    await flush(2000);
    expect(sync.getState().connection).toBe("polling");
    expect(sync.getState().cursor).toBe(185);
    expect(onEvent).not.toHaveBeenCalled();
    expect(onResync).toHaveBeenCalledTimes(1);

    await flush(3000);
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("tells when the stream cannot replay what was missed", async () => {
    const f = fakeFetch(threads);
    const onResync = vi.fn();
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (u) => new FakeES(u), onResync });
    await sync.start();
    FakeES.last!.emit("reset");
    await flush();
    expect(sync.getState().cursor).toBe(0);
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("tells when polling starts over because the server no longer has the changes", async () => {
    const responses: EventList[] = [
      { events: [], reset: true, last: 900 },
      { events: [], last: 900 },
    ];
    const f = fakeFetch({ ...threads, "GET /api/v1/events": () => ({ body: responses.shift() ?? { events: [], last: 900 } }) });
    const onResync = vi.fn();
    const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } });
    const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null, pollMs: 1000, onResync });
    await sync.start();
    await flush(10);
    expect(onResync).not.toHaveBeenCalled();
    await flush(1000);
    expect(sync.getState().cursor).toBe(900);
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("says nothing for the first poll, nor while the change log is empty, and tells at its first change", async () => {
    let last = 0;
    const f = fakeFetch({ ...threads, "GET /api/v1/events": () => ({ body: { events: [], last } }) });
    const onResync = vi.fn();
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: null,
      pollMs: 1000,
      onResync,
    });
    await sync.start();
    await flush(2500);
    expect(f.calls.filter((c) => c.url.startsWith("/api/v1/events")).length).toBeGreaterThan(1);
    expect(onResync).not.toHaveBeenCalled();

    last = 1;
    await flush(1000);
    expect(sync.getState().cursor).toBe(1);
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("leaves changes it reads one by one to onEvent", async () => {
    const pages: EventList[] = [
      { events: [], last: 5 },
      { events: [ev(6, "thread.created", "t2")], last: 6 },
    ];
    const f = fakeFetch({ ...threads, "GET /api/v1/events": () => ({ body: pages.shift() ?? { events: [], last: 6 } }) });
    const onResync = vi.fn();
    const onEvent = vi.fn();
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: null,
      pollMs: 1000,
      onEvent,
      onResync,
    });
    await sync.start();
    await flush(1500);
    expect(onEvent).toHaveBeenCalledTimes(1);
    expect(onResync).not.toHaveBeenCalled();
    sync.stop();
  });

  it("starts quiet again after stop and start", async () => {
    const f = fakeFetch(threads);
    const onResync = vi.fn();
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
      onResync,
    });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    sync.stop();
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    expect(onResync).not.toHaveBeenCalled();
    sync.stop();
  });

  it("hands each change, and each catching up without them, to who asked for changes, until they stop", async () => {
    const f = fakeFetch(threads);
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
    });
    const seen: (string | undefined)[] = [];
    const stop = sync.onChange((e) => seen.push(e?.kind));
    await sync.start();
    const es = FakeES.last!;
    es.emit("ready");
    await flush();
    es.emit("change", ev(2, "access.changed"));
    expect(seen).toEqual(["access.changed"]);
    es.emit("open");
    es.emit("ready");
    await flush();
    expect(seen).toEqual(["access.changed", undefined]);
    stop();
    es.emit("change", ev(3, "access.changed"));
    expect(seen).toHaveLength(2);
    sync.stop();
  });
});
