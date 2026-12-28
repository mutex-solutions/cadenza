/** SyncEngine and an artifact whose first read has not answered yet: a change made meanwhile is not lost. */
import { describe, expect, it } from "vitest";
import type { ThreadView } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread, threadView } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

/** A server whose answers for t1 are let go one by one, each holding what it read when it was asked. */
function slowServer() {
  let now = threadView("t1", 1);
  const waiting: (() => void)[] = [];
  const f = fakeFetch({
    "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", now.thread.updated_at)] } }),
    "GET /api/v1/threads/t1": () => {
      const read = now;
      return new Promise<{ body: ThreadView }>((answer) => waiting.push(() => answer({ body: read })));
    },
  });
  return {
    f,
    /** An agent posts a version. */
    post: () => (now = threadView("t1", 2)),
    /** Lets the oldest waiting answer go. */
    answer: async () => {
      waiting.shift()!();
      await flush(0);
    },
    asked: () => f.calls.filter((c) => c.url === "/api/v1/threads/t1").length,
    waiting: () => waiting.length,
  };
}

describe("SyncEngine while an artifact is read for the first time", () => {
  it("reads it again after a change that came before the first answer", async () => {
    const server = slowServer();
    const sync = new SyncEngine({
      client: createClient({ fetch: server.f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
    });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();

    // The page asks, the server reads version 1, the agent posts version 2, its change arrives, then the answer.
    const opened = sync.openThread("t1");
    await flush(0);
    server.post();
    FakeES.last!.emit("change", ev(5, "post.added", "t1"), "5");
    await server.answer();
    expect((await opened).thread.updated_at).toBe(1);

    await flush();
    while (server.waiting()) await server.answer();
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    sync.stop();
  });

  it("reads it again when the stream opens before the first answer", async () => {
    const server = slowServer();
    const sync = new SyncEngine({
      client: createClient({ fetch: server.f.fetch }),
      storage: memoryStorage(),
      eventSource: (u) => new FakeES(u),
    });
    await sync.start();

    // The page asks and the server reads version 1; the agent posts version 2; only then is the stream open.
    const opened = sync.openThread("t1");
    await flush(0);
    server.post();
    FakeES.last!.emit("ready");
    await flush();
    await server.answer();
    expect((await opened).thread.updated_at).toBe(1);

    await flush();
    while (server.waiting()) await server.answer();
    expect(sync.getState().threads.t1!.thread.updated_at).toBe(2);
    sync.stop();
  });
});
