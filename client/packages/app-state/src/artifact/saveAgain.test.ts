import { ApiError, type SyncState } from "@cadenza/app-transport";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SaveAgain } from "./saveAgain.ts";

const lost = { status: 0 };

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

function setup() {
  let connection: SyncState["connection"] = "live";
  const heard = new Set<() => void>();
  const again = vi.fn();
  const saver = new SaveAgain({ getState: () => ({ connection }), subscribe: (f) => (heard.add(f), () => void heard.delete(f)) }, again);
  const becomes = (c: typeof connection) => {
    connection = c;
    for (const f of heard) f();
  };
  return { saver, again, becomes, heard };
}

it("waits longer after each failure, and starts over once a save went through", () => {
  const { saver, again } = setup();
  for (const wait of [5, 10, 20, 40, 60, 60]) {
    again.mockClear();
    saver.failed(lost);
    vi.advanceTimersByTime(wait * 1000 - 1);
    expect(again).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(again).toHaveBeenCalledTimes(1);
  }
  saver.saved();
  again.mockClear();
  saver.failed(lost);
  vi.advanceTimersByTime(5000);
  expect(again).toHaveBeenCalledTimes(1);
});

it("goes at once when the connection is back, only while something waits", () => {
  const { saver, again, becomes } = setup();
  becomes("offline");
  becomes("polling");
  expect(again).not.toHaveBeenCalled();
  saver.failed(lost);
  becomes("offline");
  becomes("live");
  expect(again).toHaveBeenCalledTimes(1);
  vi.advanceTimersByTime(60_000);
  expect(again).toHaveBeenCalledTimes(1);
});

it("does not repeat what the server refused, nor anything after it was stopped", () => {
  const { saver, again, heard } = setup();
  for (const status of [401, 403, 404, 409, 413]) saver.failed({ status });
  vi.advanceTimersByTime(60_000);
  saver.stop();
  saver.failed(lost);
  vi.advanceTimersByTime(60_000);
  expect(again).not.toHaveBeenCalled();
  expect(heard.size).toBe(0);
});

it("waits as long as the server asks, also when the connection comes back or somebody types on", () => {
  const { saver, again, becomes } = setup();
  const limited = new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 42 });
  expect(saver.wait(800)).toBe(800);
  saver.failed(limited);
  vi.advanceTimersByTime(12_000);
  expect(saver.wait(800)).toBe(30_000);
  becomes("offline");
  becomes("live");
  vi.advanceTimersByTime(29_999);
  expect(again).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);
  expect(again).toHaveBeenCalledTimes(1);
  expect(saver.wait(800)).toBe(800);
  saver.failed(limited);
  saver.saved();
  expect(saver.wait(800)).toBe(800);
});
