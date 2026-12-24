import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ServerAway } from "./ServerAway.tsx";
import { untilLoaded } from "./staleChunks.ts";

const PAGE = '<script type="module" src="/assets/index-one.js"></script><script src="/config.js"></script>';

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("says once that the server is away while a file waits for it, with Reload", async () => {
  const built = new DOMParser().parseFromString(PAGE, "text/html");
  vi.spyOn(document, "querySelector").mockImplementation((q: string) => built.querySelector(q));
  const reload = vi.spyOn(location, "reload").mockImplementation(() => undefined);
  const ask = vi.fn(async () => new Response(PAGE));
  ask.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockRejectedValueOnce(new TypeError("Failed to fetch"));
  vi.stubGlobal("fetch", ask);
  render(<ServerAway />);
  // The live region is there before its words, or a screen reader may miss them.
  const status = screen.getByRole("status");
  expect(status.textContent).toBe("");
  const changed = vi.fn();
  new MutationObserver(changed).observe(status, { childList: true, subtree: true, characterData: true });

  const load = vi.fn(async () => "screen").mockRejectedValueOnce(new TypeError("Importing a module script failed."));
  const got = untilLoaded(load);
  await act(() => vi.advanceTimersByTimeAsync(2_000));
  expect(status.textContent).toContain("Can't reach the server. What you opened shows up by itself when it answers again.");
  expect(changed).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Reload" }));
  expect(reload).toHaveBeenCalledTimes(1);

  await act(() => vi.advanceTimersByTimeAsync(2_000));
  await expect(got).resolves.toBe("screen");
  expect(status.textContent).toBe("");
});
