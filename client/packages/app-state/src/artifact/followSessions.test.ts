import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { createClient, memoryStorage, SyncEngine } from "@cadenza/app-transport";
import type { ReplyView } from "@cadenza/app-transport/api";
import { fakeFetch, thread, threadView } from "@cadenza/app-transport/test/fakes";
import { followSessions } from "./followSessions.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

/** The artifact's title on screen after a CLI changed and the server had a new one, whose first read failed. */
async function titleAfter(reply: Partial<ReplyView>): Promise<string | undefined> {
  const events: object[] = [];
  let last = 1;
  let title = "Before";
  let fail = 0;
  const f = fakeFetch({
    "GET /api/v1/events": () => ({ body: { events: events.splice(0), last } }),
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    "GET /api/v1/threads/t1": () =>
      fail-- > 0
        ? { status: 500, body: { error: { kind: "internal", message: "try again" } } }
        : { body: { ...threadView("t1"), thread: thread("t1", 1, { title }), replies: [reply as ReplyView] } },
  });
  const sync = new SyncEngine({ client: createClient({ fetch: f.fetch }), storage: memoryStorage(), pollMs: 1000 });
  await sync.openThread("t1");
  await sync.start();
  await vi.advanceTimersByTimeAsync(500);
  const stop = followSessions(sync, "t1");
  title = "After";
  fail = 1;
  last = 2;
  events.push({ seq: 2, kind: "machine.changed", at: 1 });
  await vi.advanceTimersByTimeAsync(5000);
  stop();
  sync.stop();
  return sync.getState().threads.t1?.thread.title;
}

it("reads the artifact again while a correction waits, also when the first read fails", async () => {
  expect(await titleAfter({ correction: true, delivered: false })).toBe("After");
});

it("leaves it alone when none waits: a read draws it again on the phone", async () => {
  expect(await titleAfter({ correction: true, delivered: true })).toBe("Before");
  expect(await titleAfter({ delivered: false })).toBe("Before");
});
