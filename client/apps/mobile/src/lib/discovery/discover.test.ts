import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { server, wire } from "../../test/discovery";
import { discover, PRUNE_INTERVAL_MS, type DiscoveryNative } from "./discover";
import type { DiscoveredServer } from "./protocol";
import { ANNOUNCE_TTL_MS } from "./store";

function fakeNative() {
  const listeners = new Map<string, (payload: unknown) => void>();
  const removes: ReturnType<typeof vi.fn>[] = [];
  const start = vi.fn();
  const stop = vi.fn();
  const addListener = vi.fn((event: "onAnnounce" | "onError", next: (payload: unknown) => void) => {
    listeners.set(event, next);
    const remove = vi.fn(() => {
      if (listeners.get(event) === next) listeners.delete(event);
    });
    removes.push(remove);
    return { remove };
  });
  const native: DiscoveryNative = { start, stop, addListener };
  return {
    native,
    start,
    stop,
    addListener,
    removes,
    emit(raw: unknown) {
      listeners.get("onAnnounce")?.(raw);
    },
    emitError(error: unknown) {
      listeners.get("onError")?.(error);
    },
    hasListener(event: "onAnnounce" | "onError" = "onAnnounce") {
      return listeners.has(event);
    },
    listenerCount() {
      return listeners.size;
    },
  };
}

describe("discover", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("starts the native module and reports valid servers, deduped by server id", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => 0 });

    expect(fake.start).toHaveBeenCalledTimes(1);
    expect(fake.addListener).toHaveBeenCalledWith("onAnnounce", expect.any(Function));
    expect(fake.addListener).toHaveBeenCalledWith("onError", expect.any(Function));

    fake.emit(wire());
    expect(updates.at(-1)).toEqual([server()]);

    fake.emit(wire({ server_id: "work", name: "Work", mode: "public", url: "https://work.local" }));
    expect(updates.at(-1)).toEqual([server(), server({ serverId: "work", name: "Work", mode: "public", url: "https://work.local" })]);

    fake.emit(JSON.stringify(wire({ server_id: "home", name: "Home renamed" })));
    expect(updates.at(-1)).toEqual([
      server({ name: "Home renamed" }),
      server({ serverId: "work", name: "Work", mode: "public", url: "https://work.local" }),
    ]);

    // The same announce again changes nothing, so nothing is redrawn.
    const count = updates.length;
    fake.emit(JSON.stringify(wire({ server_id: "home", name: "Home renamed" })));
    fake.emit(wire({ cadenza: 2 }));
    fake.emit(wire({ type: "probe" }));
    fake.emit("garbage");
    fake.emit(wire({ url: "http://user@192.168.1.5" }));
    fake.emit(wire({ url: "http://evil.example.com" }));
    fake.emit(wire({ server_id: "  " }));
    fake.emit(wire({ server_id: "x".repeat(129) }));
    fake.emit(wire({ url: `http://192.168.1.5/${"a".repeat(512)}` }));
    expect(updates).toHaveLength(count);
    expect(updates.at(-1)).toHaveLength(2);

    handle.stop();
  });

  it("drops servers not seen for 30 seconds, keeping ones that refreshed", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    let now = 0;
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => now });

    fake.emit(wire({ server_id: "home" }));
    fake.emit(wire({ server_id: "work", name: "Work" }));
    now = ANNOUNCE_TTL_MS - 1;
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS);
    expect(updates.at(-1)?.map((s) => s.serverId)).toEqual(["home", "work"]);

    fake.emit(wire({ server_id: "home" }));
    now = ANNOUNCE_TTL_MS;
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS);
    expect(updates.at(-1)?.map((s) => s.serverId)).toEqual(["home"]);

    now = ANNOUNCE_TTL_MS + (ANNOUNCE_TTL_MS - 1);
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS);
    expect(updates.at(-1)).toEqual([]);

    handle.stop();
  });

  it("does not emit when nothing has expired", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => 0 });

    fake.emit(wire());
    const count = updates.length;
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS * 5);
    expect(updates).toHaveLength(count);

    handle.stop();
  });

  it("redraws only a few times a second however often servers change, and ends on what was heard last", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => 0 });

    for (let i = 0; i < 500; i++) fake.emit(wire({ name: `Name ${i}` }));
    expect(updates.length).toBeLessThanOrEqual(10);
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS);
    expect(updates.length).toBeLessThanOrEqual(11);
    expect(updates.at(-1)?.map((s) => s.name)).toEqual(["Name 499"]);

    // A quiet second later nothing waits, and the next change shows at once.
    const count = updates.length;
    vi.advanceTimersByTime(PRUNE_INTERVAL_MS);
    expect(updates).toHaveLength(count);
    fake.emit(wire({ name: "Home" }));
    expect(updates.at(-1)?.map((s) => s.name)).toEqual(["Home"]);

    handle.stop();
  });

  it("forwards native errors to onError without dropping the scan", () => {
    const fake = fakeNative();
    const onError = vi.fn();
    const handle = discover({ native: fake.native, onServers: () => undefined, onError });

    expect(fake.hasListener("onError")).toBe(true);
    fake.emitError({ message: "without entitlement" });
    expect(onError).toHaveBeenCalledWith({ message: "without entitlement" });
    expect(fake.hasListener("onAnnounce")).toBe(true);

    handle.stop();
    fake.emitError(new Error("late"));
    expect(onError).toHaveBeenCalledTimes(1);
  });

  it("cleans up both listeners, the native socket and prune timer on stop", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => 0 });

    fake.emit(wire());
    const before = updates.length;
    handle.stop();
    expect(fake.stop).toHaveBeenCalledTimes(1);
    expect(fake.removes).toHaveLength(2);
    expect(fake.removes.every((remove) => remove.mock.calls.length === 1)).toBe(true);
    expect(fake.listenerCount()).toBe(0);

    fake.emit(wire({ server_id: "late" }));
    vi.advanceTimersByTime(ANNOUNCE_TTL_MS * 2);
    expect(updates).toHaveLength(before);

    handle.stop();
    expect(fake.stop).toHaveBeenCalledTimes(1);
  });

  it("returns an empty list when the native module is unavailable", () => {
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: null, onServers: (list) => updates.push(list) });
    expect(updates).toEqual([[]]);
    handle.stop();
  });

  it("reports a native start error and removes the listeners", () => {
    const fake = fakeNative();
    fake.start.mockImplementation(() => {
      throw new Error("no socket");
    });
    const onError = vi.fn();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), onError });

    expect(onError).toHaveBeenCalledWith(expect.any(Error));
    expect(fake.removes).toHaveLength(2);
    expect(fake.listenerCount()).toBe(0);
    expect(fake.stop).not.toHaveBeenCalled();
    expect(updates).toEqual([]);

    handle.stop();
  });

  it("reports stop errors after cleaning up, and stops the native module if the timer setup fails", () => {
    const first = fakeNative();
    const errors: unknown[] = [];
    const failed = discover({
      native: first.native,
      onServers: () => undefined,
      onError: (error) => errors.push(error),
      setInterval: () => {
        throw new Error("no timers");
      },
    });
    expect(errors).toHaveLength(1);
    expect(first.stop).toHaveBeenCalledTimes(1);
    expect(first.listenerCount()).toBe(0);
    failed.stop();

    const second = fakeNative();
    second.stop.mockImplementation(() => {
      throw new Error("close failed");
    });
    const report = vi.fn();
    const handle = discover({ native: second.native, onServers: () => undefined, onError: report });
    handle.stop();
    expect(report).toHaveBeenCalledWith(expect.any(Error));
  });
});
