import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { restWhenHidden } from "./restWhenHidden.ts";

let visible: DocumentVisibilityState;
const turn = (to: DocumentVisibilityState) => {
  visible = to;
  document.dispatchEvent(new Event("visibilitychange"));
};
const sync = { rest: vi.fn(), wake: vi.fn() };

beforeEach(() => {
  vi.useFakeTimers();
  visible = "visible";
  vi.spyOn(document, "visibilityState", "get").mockImplementation(() => visible);
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  sync.rest.mockReset();
  sync.wake.mockReset();
});

it("rests a tab hidden for a while on plain http, and wakes it when it is shown", () => {
  const stop = restWhenHidden(sync, "http:");
  turn("hidden");
  vi.advanceTimersByTime(2_000);
  turn("visible");
  vi.advanceTimersByTime(60_000);
  expect(sync.rest).not.toHaveBeenCalled();
  turn("hidden");
  vi.advanceTimersByTime(5_000);
  expect(sync.rest).toHaveBeenCalledTimes(1);
  sync.wake.mockClear();
  turn("visible");
  expect(sync.wake).toHaveBeenCalledTimes(1);
  stop();
  turn("hidden");
  vi.advanceTimersByTime(60_000);
  expect(sync.rest).toHaveBeenCalledTimes(1);
});

it("rests a tab opened in the background", () => {
  visible = "hidden";
  const stop = restWhenHidden(sync, "http:");
  vi.advanceTimersByTime(5_000);
  expect(sync.rest).toHaveBeenCalledTimes(1);
  stop();
});

it("leaves the stream alone over https", () => {
  restWhenHidden(sync, "https:")();
  visible = "hidden";
  restWhenHidden(sync, "https:");
  turn("hidden");
  vi.advanceTimersByTime(60_000);
  expect(sync.rest).not.toHaveBeenCalled();
});
