import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { whenOnline } from "./whenOnline.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const online = () => window.dispatchEvent(new Event("online"));

it("asks at once, and at most every two seconds however often the browser says it", () => {
  const ask = vi.fn();
  const stop = whenOnline(ask);
  online();
  expect(ask).toHaveBeenCalledTimes(1);
  for (let i = 0; i < 100; i++) {
    vi.advanceTimersByTime(100);
    online();
  }
  expect(ask).toHaveBeenCalledTimes(6);
  vi.advanceTimersByTime(60_000);
  expect(ask).toHaveBeenCalledTimes(7);
  online();
  expect(ask).toHaveBeenCalledTimes(8);
  stop();
});

it("asks nothing any more once it is stopped", () => {
  const ask = vi.fn();
  const stop = whenOnline(ask);
  online();
  online();
  stop();
  online();
  vi.advanceTimersByTime(60_000);
  expect(ask).toHaveBeenCalledTimes(1);
});
