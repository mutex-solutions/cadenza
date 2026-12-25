import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useSettled } from "./useSettled.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

it("lets a card be answered a second after it last changed", () => {
  const { result, rerender } = renderHook(({ key }) => useSettled(key), { initialProps: { key: "v1" } });
  const wait = (ms: number) => act(() => void vi.advanceTimersByTime(ms));
  expect(result.current).toBe(false);
  wait(999);
  expect(result.current).toBe(false);
  wait(1);
  expect(result.current).toBe(true);
  rerender({ key: "v2" });
  expect(result.current).toBe(false);
  wait(600);
  rerender({ key: "v3" });
  wait(600);
  expect(result.current).toBe(false);
  wait(400);
  expect(result.current).toBe(true);
});
