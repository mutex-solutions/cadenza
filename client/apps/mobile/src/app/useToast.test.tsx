import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { TOAST_MS, useToast } from "./useToast";

beforeEach(() => void jest.useFakeTimers());
afterEach(() => void jest.useRealTimers());

it("stays the usual time, or as long as it is told to, and a new message starts its own time", async () => {
  const { result } = await renderHook(() => useToast());
  const pass = (ms: number) => act(async () => jest.advanceTimersByTime(ms));
  await act(async () => result.current.show("Copied"));
  await pass(TOAST_MS - 1);
  expect(result.current.toast?.text).toBe("Copied");
  await pass(1);
  expect(result.current.toast).toBeNull();
  await act(async () => result.current.show("Copied"));
  await pass(TOAST_MS - 1);
  await act(async () => result.current.show("Not allowed", () => undefined, 10_000));
  await pass(9_999);
  expect(result.current.toast?.text).toBe("Not allowed");
  await pass(1);
  expect(result.current.toast).toBeNull();
});
