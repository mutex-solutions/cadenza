/** A reconnect, a quiet minute and a busy second with a saved copy. */
import { expect, it, vi } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

it("closes all streams if the browser comes online while the saved copy is loading", async () => {
  const streams: FakeES[] = [];
  const sync = new SyncEngine({
    client: createClient({ fetch: fakeFetch({}).fetch }),
    storage: memoryStorage(),
    eventSource: (url) => {
      const stream = new FakeES(url);
      streams.push(stream);
      return stream;
    },
  });
  const loading = sync.start();
  sync.reconnect();
  await loading;
  expect(streams.length).toBeGreaterThan(0);
  sync.stop();
  expect(streams.filter((stream) => !stream.closed)).toHaveLength(0);
});

it("does not rewrite unchanged offline threads during idle polls", async () => {
  const storage = memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: { t: threadView("t", 1) }, order: ["t"], cursor: 7 } });
  const f = fakeFetch({ "GET /api/v1/events": () => ({ body: { events: [], last: 7 } }) });
  const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: null });
  await sync.start();
  await flush();
  const writes = vi.spyOn(storage, "set");
  await flush(60_000);
  sync.stop();
  expect(writes.mock.calls.length).toBe(0);
});

it("coalesces offline saves as well as inbox reads for a second of changes", async () => {
  const storage = memoryStorage();
  const f = fakeFetch({ "GET /api/v1/threads": () => ({ body: { threads: [] } }) });
  const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage, eventSource: (url) => new FakeES(url) });
  await sync.start();
  FakeES.last!.emit("ready");
  await flush();
  const before = f.calls.length;
  const writes = vi.spyOn(storage, "set");
  for (let seq = 1; seq <= 100; seq++) {
    FakeES.last!.emit("change", ev(seq, "post.added", "t"));
    await flush(10);
  }
  await flush();
  sync.stop();
  expect(f.calls.length - before).toBe(1);
  expect(storage.dump()["sync:v1"]).toMatchObject({ cursor: 100 });
  expect(writes.mock.calls.length).toBeLessThanOrEqual(2);
});

it("ignores a previous start that reads its saved cursor after a restart", async () => {
  const saved = (cursor: number) => ({ v: 1, cursor, inbox: [], order: [], threads: {} });
  const storage = memoryStorage({ "sync:v1": saved(7) });
  let release!: (value: unknown) => void;
  vi.spyOn(storage, "get").mockReturnValueOnce(new Promise<unknown>((resolve) => (release = resolve)));
  const sync = new SyncEngine({ client: createClient({ fetch: fakeFetch({}).fetch }), storage, eventSource: (url) => new FakeES(url) });
  const starting = sync.start();
  sync.rest();
  sync.stop();
  sync.wake();
  await sync.start();
  release(saved(2));
  await starting;
  sync.stop();
  expect(sync.getState().cursor).toBe(7);
  expect(FakeES.urls).toEqual(["/api/v1/events/stream?after=7"]);
});
