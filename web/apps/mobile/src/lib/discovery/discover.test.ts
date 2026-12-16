import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { server, wire } from "../../test/discovery";
import { discover, PRUNE_INTERVAL_MS, type DiscoveryNative } from "./discover";
import type { DiscoveredServer } from "./protocol";
import { ANNOUNCE_TTL_MS } from "./store";

function fakeNative() {
  let listener: ((raw: unknown) => void) | null = null;
  const remove = vi.fn(() => {
    listener = null;
  });
  const start = vi.fn();
  const stop = vi.fn();
  const addListener = vi.fn((_event: "onAnnounce", next: (raw: unknown) => void) => {
    listener = next;
    return { remove };
  });
  const native: DiscoveryNative = { start, stop, addListener };
  return {
    native,
    start,
    stop,
    addListener,
    remove,
    emit(raw: unknown) {
      listener?.(raw);
    },
    hasListener() {
      return listener !== null;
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

    fake.emit(wire());
    expect(updates.at(-1)).toEqual([server()]);

    fake.emit(wire({ server_id: "work", name: "Work", mode: "public", url: "https://cadenza.work.example" }));
    expect(updates.at(-1)).toEqual([
      server(),
      server({ serverId: "work", name: "Work", mode: "public", url: "https://cadenza.work.example" }),
    ]);

    fake.emit(JSON.stringify(wire({ server_id: "home", name: "Home renamed", url: "http://192.168.1.9:7380" })));
    expect(updates.at(-1)).toEqual([
      server({ name: "Home renamed", url: "http://192.168.1.9:7380" }),
      server({ serverId: "work", name: "Work", mode: "public", url: "https://cadenza.work.example" }),
    ]);

    const count = updates.length;
    fake.emit(wire({ cadenza: 2 }));
    fake.emit(wire({ type: "probe" }));
    fake.emit("garbage");
    fake.emit(wire({ url: "http://user@192.168.1.5" }));
    fake.emit(wire({ server_id: "  " }));
    expect(updates).toHaveLength(count);
    expect(updates.at(-1)).toHaveLength(2);

    handle.stop();
  });

  it("drops servers not seen for 15 seconds, keeping ones that refreshed", () => {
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

  it("cleans up the listener, native socket and prune timer on stop", () => {
    const fake = fakeNative();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), now: () => 0 });

    fake.emit(wire());
    const before = updates.length;
    handle.stop();
    expect(fake.stop).toHaveBeenCalledTimes(1);
    expect(fake.remove).toHaveBeenCalledTimes(1);
    expect(fake.hasListener()).toBe(false);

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

  it("reports a native start error and removes the listener", () => {
    const fake = fakeNative();
    fake.start.mockImplementation(() => {
      throw new Error("no socket");
    });
    const onError = vi.fn();
    const updates: DiscoveredServer[][] = [];
    const handle = discover({ native: fake.native, onServers: (list) => updates.push(list), onError });

    expect(onError).toHaveBeenCalledWith(expect.any(Error));
    expect(fake.remove).toHaveBeenCalledTimes(1);
    expect(fake.hasListener()).toBe(false);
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
    expect(first.remove).toHaveBeenCalledTimes(1);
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
