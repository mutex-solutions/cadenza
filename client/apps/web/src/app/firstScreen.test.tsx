import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { afterFirstScreen, firstScreenShows, forgetFirstScreen, useFirstScreen } from "./firstScreen.ts";

beforeEach(() => {
  forgetFirstScreen();
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function Later() {
  return useFirstScreen() ? <p>later</p> : null;
}

it("what comes later waits until the browser has painted the first screen", () => {
  const frames: (() => void)[] = [];
  vi.stubGlobal("requestAnimationFrame", (f: () => void) => frames.push(f));
  const [ran, taken] = [vi.fn(), vi.fn()];
  afterFirstScreen(ran);
  afterFirstScreen(taken)();
  render(<Later />);
  act(() => firstScreenShows());
  act(() => frames.shift()!());
  expect(ran).not.toHaveBeenCalled();
  expect(screen.queryByText("later")).toBeNull();
  act(() => {
    frames.shift()!();
    vi.advanceTimersByTime(0);
  });
  expect(ran).toHaveBeenCalledTimes(1);
  expect(taken).not.toHaveBeenCalled();
  expect(screen.getByText("later")).toBeTruthy();
  const after = vi.fn();
  afterFirstScreen(after);
  expect(after).toHaveBeenCalledTimes(1);
});

it.each([
  ["in a hidden tab, which draws no frames", () => firstScreenShows(), 200],
  ["when the first screen never shows", () => undefined, 4000],
])("it comes all the same %s", (_, shows, ms) => {
  vi.stubGlobal("requestAnimationFrame", () => 0);
  const ran = vi.fn();
  afterFirstScreen(ran);
  shows();
  vi.advanceTimersByTime(ms - 1);
  expect(ran).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);
  expect(ran).toHaveBeenCalledTimes(1);
});
