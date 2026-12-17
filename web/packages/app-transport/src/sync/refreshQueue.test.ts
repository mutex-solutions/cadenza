import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RefreshQueue } from "./refreshQueue.ts";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("RefreshQueue", () => {
  it("grows retry delays instead of retrying every debounce interval", async () => {
    const onDone = vi.fn();
    const queue = new RefreshQueue(100, () => true, onDone);
    const work = vi.fn(async () => "retry" as const);
    queue.schedule("k", work);
    await vi.advanceTimersByTimeAsync(100); // debounce -> attempt 1
    expect(work).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(199);
    expect(work).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1); // 200 -> attempt 2
    expect(work).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(399);
    expect(work).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1); // 400 -> attempt 3
    expect(work).toHaveBeenCalledTimes(3);

    await vi.advanceTimersByTimeAsync(799);
    expect(work).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(1); // 800 -> attempt 4
    expect(work).toHaveBeenCalledTimes(4);
    expect(onDone).not.toHaveBeenCalled();
    queue.clear();
  });

  it("resets the backoff after success and when scheduled again", async () => {
    const queue = new RefreshQueue(100, () => true, vi.fn());
    let calls = 0;
    const work = vi.fn(async () => (++calls === 1 ? ("retry" as const) : ("ok" as const)));
    queue.schedule("k", work);
    await vi.advanceTimersByTimeAsync(100); // fail -> 200
    await vi.advanceTimersByTimeAsync(200); // ok
    expect(queue.isEmpty).toBe(true);

    const fresh = vi.fn(async () => "retry" as const);
    queue.schedule("k", fresh);
    await vi.advanceTimersByTimeAsync(100); // fail: attempts reset -> 200, not 400
    expect(fresh).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(199);
    expect(fresh).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(fresh).toHaveBeenCalledTimes(2);
    queue.clear();
  });

  it("resolves a pending key and cancels its retry timer", async () => {
    const queue = new RefreshQueue(100, () => true, vi.fn());
    const work = vi.fn(async () => "retry" as const);
    queue.schedule("k", work);
    await vi.advanceTimersByTimeAsync(100);
    expect(work).toHaveBeenCalledTimes(1);
    queue.resolve("k");
    await vi.advanceTimersByTimeAsync(10_000);
    expect(work).toHaveBeenCalledTimes(1);
    expect(queue.isEmpty).toBe(true);
  });

  it("stops retrying when the server says unauthorized", async () => {
    const queue = new RefreshQueue(100, () => true, vi.fn());
    const work = vi.fn(async () => "stop" as const);
    queue.schedule("k", work);
    await vi.advanceTimersByTimeAsync(100);
    expect(work).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(work).toHaveBeenCalledTimes(1);
    expect(queue.isEmpty).toBe(false);
    queue.clear();
  });

  it("retries a stale result on the current token", async () => {
    const queue = new RefreshQueue(100, () => true, vi.fn());
    const work = vi.fn(async () => "stale" as const);
    queue.schedule("k", work);
    await vi.advanceTimersByTimeAsync(100);
    expect(work).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(199);
    expect(work).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(work).toHaveBeenCalledTimes(2);
    expect(queue.isEmpty).toBe(false);
    queue.clear();
  });
});
