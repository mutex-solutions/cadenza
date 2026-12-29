import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { picturesStored, storesPicture } from "./drawnPictures.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

it("waits for a picture on its way, also for one that can't be stored", async () => {
  await picturesStored();
  for (const end of ["resolve", "reject"] as const) {
    const work = Promise.withResolvers<void>();
    storesPicture(work.promise);
    const told = vi.fn();
    const stored = picturesStored().then(told);
    await vi.advanceTimersByTimeAsync(1000);
    expect(told).not.toHaveBeenCalled();
    work[end]();
    await stored;
    expect(vi.getTimerCount()).toBe(0);
  }
});

it("doesn't hold sending back for good", async () => {
  const work = Promise.withResolvers<void>();
  storesPicture(work.promise);
  const told = vi.fn();
  void picturesStored().then(told);
  await vi.advanceTimersByTimeAsync(10_000);
  expect(told).toHaveBeenCalledTimes(1);
  work.resolve();
  await vi.advanceTimersByTimeAsync(0);
});
