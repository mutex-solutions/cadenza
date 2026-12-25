/** The services' wiring between the change feed and the library. */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { libItem, libPage, makeServices } from "./test/helpers.tsx";

/** The live stream as the browser gives it: it reports errors and is closed by whoever listens. */
class Stream {
  listeners = new Map<string, (() => void)[]>();
  onerror: (() => void) | null = null;
  readyState = 0;
  addEventListener(type: string, fn: () => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }
  emit(type: string) {
    for (const fn of this.listeners.get(type) ?? []) fn();
  }
  close() {
    this.readyState = 2;
  }
}

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

describe("the library after the server restarts", () => {
  it("lists what was made while the server was away, without a reload", async () => {
    let down = false;
    let items = [libItem("t1")];
    const up =
      <T>(reply: () => T) =>
      () => {
        if (down) throw new TypeError("connection refused");
        return reply();
      };
    const stream = new Stream();
    const { services } = makeServices(
      {
        "GET /api/v1/threads": up(() => ({ body: { threads: [] } })),
        "GET /api/v1/events": up(() => ({ body: { events: [], last: 185 } })),
        "GET /api/v1/library": up(() => libPage(items, { needs_you: items.length })),
      },
      { eventSource: () => stream as unknown as EventSource, pollMs: 1000 },
    );
    await services.sync.start();
    await services.library.reload();
    stream.emit("ready");
    await vi.advanceTimersByTimeAsync(200);
    expect(services.sync.getState().connection).toBe("live");
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t1"]);

    // The server stops: the stream gives up and the first poll fails.
    down = true;
    for (let i = 0; i < 3; i++) stream.onerror?.();
    await vi.advanceTimersByTimeAsync(10);
    expect(services.sync.getState().connection).toBe("offline");

    // It is back and an agent asks a new question before the next poll, 2 s after the failed one.
    down = false;
    items = [libItem("t2"), libItem("t1")];
    await vi.advanceTimersByTimeAsync(2000);
    // It waits behind the New button; the counts are up to date at once.
    expect(services.library.getState().view.waiting.map((i) => i.id)).toEqual(["t2"]);
    expect(services.library.getState().items.map((i) => i.id)).toEqual(["t1"]);
    expect(services.library.getState().counts?.needs_you).toBe(2);
    services.sync.stop();
    services.library.stop();
  });
});
