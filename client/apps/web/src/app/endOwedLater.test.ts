import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { endOwedLater } from "./signedOut.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

it("asks a server that is away less and less often, and stops once it has heard", async () => {
  let away = true;
  const end = vi.fn(async () => !away);
  const heard = vi.fn();
  endOwedLater(end, heard);
  await vi.advanceTimersByTimeAsync(14_000);
  expect(end).toHaveBeenCalledTimes(3); // after 2, 6 and 14 seconds
  away = false;
  window.dispatchEvent(new Event("focus"));
  await vi.advanceTimersByTimeAsync(0);
  expect(heard).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(300_000);
  window.dispatchEvent(new Event("online"));
  expect(end).toHaveBeenCalledTimes(4);
});

it("asks no more after it was stopped, and says nothing of an answer that comes later", async () => {
  let answer: (ended: boolean) => void = () => undefined;
  const end = vi.fn(() => new Promise<boolean>((r) => (answer = r)));
  const heard = vi.fn();
  const stop = endOwedLater(end, heard);
  await vi.advanceTimersByTimeAsync(2_000);
  stop();
  answer(true);
  await vi.advanceTimersByTimeAsync(300_000);
  expect(end).toHaveBeenCalledTimes(1);
  expect(heard).not.toHaveBeenCalled();
});
