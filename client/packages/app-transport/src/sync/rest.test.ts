/** SyncEngine in a tab nobody looks at: it lets go of its connection and still hears of changes now and then. */
import { describe, expect, it, vi } from "vitest";
import type { EventList } from "../api.gen.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch, thread } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";

installSyncTestClock();

function setup() {
  let page: EventList = { events: [], last: 3 };
  const f = fakeFetch({
    "GET /api/v1/threads": () => ({ body: { threads: [thread("t1", 1)] } }),
    "GET /api/v1/events": () => ({ body: page }),
  });
  const onEvent = vi.fn();
  const sync = new SyncEngine({
    client: createClient({ fetch: f.fetch }),
    storage: memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } }),
    eventSource: (u) => new FakeES(u),
    onEvent,
  });
  const polls = () => f.calls.filter((c) => c.url.startsWith("/api/v1/events")).length;
  return { sync, onEvent, polls, change: () => (page = { events: [ev(4, "thread.created", "t2")], last: 4 }) };
}

describe("SyncEngine at rest", () => {
  it("closes the stream, asks once a minute, and follows live again when it wakes", async () => {
    const { sync, onEvent, polls, change } = setup();
    await sync.start();
    const first = FakeES.last!;
    first.emit("ready");
    await flush();
    sync.rest();
    expect(first.closed).toBe(true);
    await flush(1000);
    const asked = polls();
    change();
    await flush(50_000);
    expect([polls(), onEvent.mock.calls.length]).toEqual([asked, 0]);
    await flush(10_000);
    expect([polls(), onEvent.mock.calls.length]).toEqual([asked + 1, 1]);
    expect(FakeES.urls).toHaveLength(1);

    sync.wake();
    expect(FakeES.urls).toEqual(["/api/v1/events/stream?after=3", "/api/v1/events/stream?after=4"]);
    FakeES.last!.emit("ready");
    expect(sync.getState().connection).toBe("live");
    sync.wake();
    expect(FakeES.urls).toHaveLength(2);
    sync.stop();
  });

  it("opens no stream when it starts at rest", async () => {
    const { sync, polls } = setup();
    sync.rest();
    await sync.start();
    await flush(1000);
    expect([FakeES.urls.length, polls() > 0]).toEqual([0, true]);
    sync.wake();
    expect(FakeES.urls).toHaveLength(1);
    sync.stop();
  });

  it("stops asking when it wakes while a question is still on its way", async () => {
    let answer: (() => void) | undefined;
    let hold = false;
    let asked = 0;
    const sync = new SyncEngine({
      client: createClient({
        fetch: async (input) => {
          const url = String(input);
          if (url.includes("/events")) {
            asked++;
            if (hold) await new Promise<void>((r) => (answer = r));
          }
          const body = url.includes("/events") ? { events: [], last: 3 } : { threads: [thread("t1", 1)] };
          return new Response(JSON.stringify(body), { status: 200, headers: { "content-type": "application/json" } });
        },
      }),
      storage: memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } }),
      eventSource: (u) => new FakeES(u),
    });
    await sync.start();
    FakeES.last!.emit("ready");
    await flush();
    hold = true;
    sync.rest(); // asks once right away
    await flush();
    sync.wake(); // the reader is back before the answer
    FakeES.last!.emit("ready");
    hold = false;
    answer!();
    await flush();
    const before = asked;
    await flush(5 * 60_000);
    expect(asked - before, "questions beside the live stream in five minutes").toBe(0);
    expect(sync.getState().connection).toBe("live");
    sync.stop();
  });

  it("stops reading a long list of changes when it wakes in the middle", async () => {
    const page = { events: Array.from({ length: 500 }, (_, i) => ev(4 + i, "thread.created", "t1")), last: 503 };
    let answer: (() => void) | undefined;
    let asked = 0;
    const f = fakeFetch({
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/events": async () => {
        // The same page for as long as the cursor stands still; ends by itself so a fault can't hang the test.
        if (++asked === 1) await new Promise<void>((r) => (answer = r));
        return { body: asked < 20 ? page : { events: [], last: 3 } };
      },
    });
    const sync = new SyncEngine({
      client: createClient({ fetch: f.fetch }),
      storage: memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 3 } }),
      eventSource: (u) => new FakeES(u),
    });
    await sync.start();
    sync.rest();
    await flush();
    sync.wake();
    answer!();
    await flush();
    expect(asked).toBe(1);
    sync.stop();
  });
});
