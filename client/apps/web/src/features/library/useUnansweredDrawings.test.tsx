import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices } from "../../app/test/helpers.tsx";
import { ServicesProvider } from "../../app/services.tsx";
import { words } from "../../app/unsentStore.ts";
import { unsavedKept } from "../../app/unsentWords.ts";
import { useUnansweredDrawings } from "./useUnansweredDrawings.ts";

const settle = vi.hoisted(() => vi.fn<(app: unknown, name: string) => Promise<unknown>>());
vi.mock("../artifact/drawing/putKept.ts", () => ({ settleKept: settle }));

const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const keep = (name: string, sent = true) =>
  words.keep("home", "drawing", name, JSON.stringify({ title: "", ...(sent && { sent: { retry: "r" } }) }));

let onLine = true;
beforeEach(() => {
  localStorage.clear();
  settle.mockReset();
  onLine = true;
  vi.useFakeTimers();
  vi.spyOn(navigator, "onLine", "get").mockImplementation(() => onLine);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});
const watch = () => {
  const { services } = makeServices({}, { baseUrl: "https://cadenza.example" });
  renderHook(() => useUnansweredDrawings(), {
    wrapper: ({ children }) => <ServicesProvider value={services}>{children}</ServicesProvider>,
  });
};

it("asks after 2, 4, 8, 16, then 30 seconds, however often strokes are kept meanwhile, until there is an answer", async () => {
  keep("new");
  const began = Date.now();
  const at: number[] = [];
  settle.mockImplementation(async () => {
    at.push(Math.round((Date.now() - began) / 1000));
    if (at.length < 7) return true;
    localStorage.clear();
    return false;
  });
  watch();
  for (let i = 0; i < 200; i++) {
    await pass(1000);
    unsavedKept();
  }
  expect(at).toEqual([0, 2, 6, 14, 30, 60, 90]);
});

it("asks about drawings of their own only, and only about a save without an answer", async () => {
  keep("t1");
  keep("copy/p1");
  keep("new", false);
  keep("insert/d1");
  keep("t1/map.excalidraw");
  settle.mockResolvedValue(false);
  watch();
  await pass(10);
  expect(settle.mock.calls.map(([, name]) => name).sort()).toEqual(["copy/p1", "t1"]);
});

it("asks nothing while the browser is offline or once the library is gone", async () => {
  onLine = false;
  keep("new");
  settle.mockResolvedValue(true);
  watch();
  await pass(120_000);
  expect(settle).not.toHaveBeenCalled();
  onLine = true;
  window.dispatchEvent(new Event("online"));
  await pass(10);
  expect(settle).toHaveBeenCalledTimes(1);
  cleanup();
  await pass(120_000);
  expect(settle).toHaveBeenCalledTimes(1);
});
