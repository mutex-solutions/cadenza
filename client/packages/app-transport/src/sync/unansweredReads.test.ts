/** A screen's first read that got no answer is asked for again once the server is heard, also when the stream never failed. */
import { describe, expect, it, vi } from "vitest";
import type { Client } from "../client.ts";
import { createClient } from "../everyCall.ts";
import { memoryStorage } from "../storage.ts";
import { fakeFetch } from "../test/fakes.ts";
import { SyncEngine } from "./SyncEngine.ts";
import { FakeES, ev, flush, installSyncTestClock } from "./test/fakeEventSource.ts";
import type { SyncOptions } from "./types.ts";
import { noting, type AskedReads } from "./unansweredReads.ts";

installSyncTestClock();

type Answer = { status?: number; body?: unknown };
const away = () => Promise.reject<Answer>(new TypeError("Failed to fetch"));
const page = (): Answer => ({ body: { items: [] } });
const refusal = (status: number, kind: string): Answer => ({ status, body: { error: { kind, message: "no", retry_after: 30 } } });

/** An app whose library and drafts read by themselves, and again whenever changes were missed. */
function app(answers: (() => Answer | Promise<Answer>)[], options: Partial<SyncOptions> = {}) {
  const f = fakeFetch({
    "GET /api/v1/library": () => (answers.shift() ?? page)(),
    "GET /api/v1/drafts": () => (answers.shift() ?? page)(),
    "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    "GET /api/v1/events": () => ({ body: { events: [], last: 7 } }),
  });
  const reads: AskedReads = { asked: [] };
  const client: Client = noting(createClient({ fetch: f.fetch }), reads);
  const ask = (name: "library" | "drafts") => void client.call(name).catch(() => undefined);
  const onResync = vi.fn(() => ask("library"));
  const sync = new SyncEngine({
    client,
    reads,
    storage: memoryStorage(),
    libraryOnly: true,
    eventSource: (u) => new FakeES(u),
    onResync,
    ...options,
  });
  const asked = (path: string) => f.calls.filter((c) => c.url.startsWith(`/api/v1/${path}`)).length;
  const start = async () => {
    // The sign-in check said where the stream can start, so it replays what the screens may have missed.
    sync.firstReads.followFrom(7);
    await sync.start();
  };
  const open = async () => {
    FakeES.last!.emit("open");
    FakeES.last!.emit("ready");
    await flush(1000);
  };
  return { sync, reads, ask, start, open, onResync, asked };
}

describe("a first read that got no answer", () => {
  it("is asked for again once when the stream opens at its first try", async () => {
    const a = app([away]);
    a.ask("library");
    await flush(0);
    await a.start();
    await a.open();
    expect(a.sync.getState().connection).toBe("live");
    expect(a.asked("library")).toBe(2);
    await flush(120_000);
    expect(a.asked("library")).toBe(2);
    a.sync.stop();
  });

  it("is asked for again when it fails only after the stream opened", async () => {
    let fail!: () => void;
    const slow = () => new Promise<Answer>((_, no) => (fail = () => no(new TypeError("Failed to fetch"))));
    const a = app([slow]);
    a.ask("library");
    await a.start();
    await a.open();
    expect(a.asked("library")).toBe(1);
    fail();
    await flush(1000);
    expect(a.asked("library")).toBe(2);
    a.sync.stop();
  });

  it("makes one round for several screens that failed", async () => {
    const a = app([away, away]);
    a.ask("library");
    a.ask("drafts");
    await a.start();
    await a.open();
    expect(a.onResync).toHaveBeenCalledTimes(1);
    a.sync.stop();
  });

  it("is not asked for a third time when the second fails too", async () => {
    const a = app([away, away, away, away]);
    a.ask("library");
    await a.start();
    await a.open();
    await flush(120_000);
    expect(a.asked("library")).toBe(2);
    a.sync.stop();
  });

  it("is asked for again where changes are polled, also when the poll itself never failed", async () => {
    const a = app([away], { eventSource: null });
    a.ask("library");
    await a.start();
    await flush(20_000);
    expect(a.sync.getState().connection).toBe("polling");
    expect(a.asked("library")).toBe(2);
    a.sync.stop();
  });

  it("of an account that left is not asked for again for the next one", async () => {
    const a = app([away]);
    a.ask("library");
    await flush(0);
    // What signing out does.
    a.reads.asked = [];
    await a.start();
    await a.open();
    expect(a.onResync).not.toHaveBeenCalled();
    a.sync.stop();
  });
});

describe("nothing is asked for again", () => {
  it("when every read was answered", async () => {
    const a = app([]);
    a.ask("library");
    await a.start();
    await a.open();
    FakeES.last!.emit("change", ev(8, "draft.changed"), "8");
    await flush(120_000);
    expect(a.onResync).not.toHaveBeenCalled();
    expect(a.asked("library")).toBe(1);
    a.sync.stop();
  });

  it.each([
    [401, "unauthorized"],
    [403, "forbidden"],
    [404, "not_found"],
    [429, "rate_limited"],
  ])("when the server refused with %i", async (status, kind) => {
    const a = app([() => refusal(status, kind)]);
    a.ask("library");
    await a.start();
    await a.open();
    await flush(120_000);
    expect(a.onResync).not.toHaveBeenCalled();
    a.sync.stop();
  });

  it("when a read fails while the server is heard: that screen says so itself", async () => {
    const a = app([page, away]);
    a.ask("library");
    await a.start();
    await a.open();
    a.ask("library");
    await flush(120_000);
    expect(a.onResync).not.toHaveBeenCalled();
    a.sync.stop();
  });
});
