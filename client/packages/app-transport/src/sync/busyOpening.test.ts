/** SyncEngine while it catches up after the stream opened: a change, a failure or a sign-out meanwhile loses nothing. */
import { describe, expect, it, vi } from "vitest";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

function setUp(extra: Parameters<typeof fakeFetch>[0] = {}, maxCachedThreads?: number) {
  let now = 1;
  const f = fakeFetch({
    "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", now)] } }),
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1", now) }),
    ...extra,
  });
  const onResync = vi.fn();
  const sync = new SyncEngine({
    client: createClient({ fetch: f.fetch }),
    storage: memoryStorage(),
    eventSource: (u) => new FakeES(u),
    onResync,
    maxCachedThreads,
  });
  return { sync, onResync, post: () => (now = 2) };
}

describe("SyncEngine when changes arrive while it catches up", () => {
  it("still reads the open artifact again and tells the screens after a change for another artifact", async () => {
    const { sync, onResync, post } = setUp();
    await sync.start();
    await sync.openThread("t1");
    post(); // a version of t1 before the stream is open: no change is sent for it
    FakeES.last!.emit("ready");
    FakeES.last!.emit("change", ev(6, "post.added", "t2"), "6");
    await flush(5000);
    expect.soft(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    expect.soft(onResync).toHaveBeenCalled();
    sync.stop();
  });

  it("tries again when the second read of an artifact that was opening fails", async () => {
    let now = 1;
    let asked = 0;
    let first = () => {};
    const { sync } = setUp({
      "GET /api/v1/threads/t1": () => {
        const body = threadView("t1", now);
        asked++;
        if (asked === 1) return new Promise((go) => (first = () => go({ body })));
        if (asked === 2) return { status: 503, body: { error: { kind: "unavailable", message: "busy" } } };
        return { body };
      },
    });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    const opened = sync.openThread("t1");
    await flush(0);
    now = 2;
    FakeES.last!.emit("change", ev(5, "post.added", "t1"), "5");
    first();
    await opened;
    await flush(60_000);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    sync.stop();
  });

  it("tells the screens although one open artifact cannot be read, and keeps trying that one", async () => {
    let asked = 0;
    let down = true;
    let first = () => {};
    const { sync, onResync } = setUp({
      "GET /api/v1/threads/t1": () => {
        const body = threadView("t1", 1);
        if (++asked === 1) return new Promise((go) => (first = () => go({ body })));
        if (down) throw new TypeError("offline");
        return { body: threadView("t1", 2) };
      },
    });
    await sync.start();
    const opened = sync.openThread("t1");
    await flush(0);
    FakeES.last!.emit("ready");
    await flush();
    first();
    await opened;
    await flush(5000);
    expect(onResync).toHaveBeenCalledTimes(1);
    down = false;
    await flush(60_000);
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("still tells the screens when the app reconnects before it could", async () => {
    const { sync, onResync } = setUp();
    await sync.start();
    FakeES.last!.emit("ready");
    FakeES.last!.emit("change", ev(6, "post.added", "t2"), "6");
    sync.reconnect(); // resumes after 6: what came before the first opening is not in it
    FakeES.last!.emit("ready");
    await flush();
    expect(onResync).toHaveBeenCalledTimes(1);
    sync.stop();
  });

  it("tries the list again when a change came during its first read and the read after it fails", async () => {
    let asked = 0;
    let first = () => {};
    const { sync } = setUp({
      "GET /api/v1/threads": () => {
        asked++;
        if (asked === 1) return new Promise((go) => (first = () => go({ body: { threads: [thread("t1", 1)] } })));
        if (asked === 2) throw new TypeError("offline");
        return { body: { threads: [thread("t1", 2)] } };
      },
    });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    FakeES.last!.emit("change", ev(6, "post.added", "t1"), "6");
    await flush();
    expect(asked).toBe(2);
    first();
    await flush(0);
    expect(sync.getState().inbox[0]?.updated_at).toBe(1);
    await flush(5000);
    expect(sync.getState().inbox[0]?.updated_at).toBe(2);
    sync.stop();
  });

  it("does not ask for the last account's artifact after signing out and in again", async () => {
    const answers: (() => void)[] = [];
    const { sync } = setUp({
      "GET /api/v1/threads/t1": () => new Promise((go) => answers.push(() => go({ body: threadView("t1", 1) }))),
    });
    await sync.start();
    const opened = sync.openThread("t1");
    await flush(0);
    await sync.clear();
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    expect(answers).toHaveLength(1);
    answers[0]!();
    await opened;
    await flush();
    expect(answers).toHaveLength(1);
    sync.stop();
  });

  it("keeps the artifact opened last when an older one's refresh answers after it", async () => {
    const waiting: Record<string, (() => void)[]> = { old: [], new: [] };
    let asked = 0;
    const later = (id: string) => new Promise<{ body: unknown }>((go) => waiting[id]!.push(() => go({ body: threadView(id, 1) })));
    const answer = async (id: string) => {
      for (const go of waiting[id]!.splice(0)) go();
      await flush();
    };
    const { sync } = setUp(
      {
        "GET /api/v1/threads/old": () => (++asked === 1 ? { body: threadView("old", 1) } : later("old")),
        "GET /api/v1/threads/new": () => later("new"),
      },
      1,
    );
    await sync.start();
    await sync.openThread("old");
    const opened = sync.openThread("new");
    await flush(0);
    FakeES.last!.emit("ready");
    await flush();
    await answer("new");
    await opened;
    expect(Object.keys(sync.getState().threads)).toEqual(["new"]);
    await answer("old");
    expect(Object.keys(sync.getState().threads)).toEqual(["new"]);
    sync.stop();
  });
});
