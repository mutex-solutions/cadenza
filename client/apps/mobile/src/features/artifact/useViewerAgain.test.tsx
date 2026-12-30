import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { AppState } from "react-native";
import { act, renderHook } from "@testing-library/react-native";
import { jsCall } from "../../lib/bridge";
import { useViewerAgain } from "./useViewerAgain";

const inject = jest.fn();
const web = { current: { injectJavaScript: inject } };
let turn: (s: string) => void = () => undefined;

beforeEach(() => {
  jest.useFakeTimers();
  inject.mockReset();
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, f) => {
    turn = f as (s: string) => void;
    return { remove: jest.fn() } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
});
afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

const pass = (ms: number) => act(async () => void jest.advanceTimersByTime(ms));

it("has the page ask again after each refusal, four times in a minute at the most, and stops when none comes", async () => {
  const { result } = await renderHook(() => useViewerAgain(web));
  await pass(60_000);
  expect(inject).not.toHaveBeenCalled();
  // A server that stays away: each question is refused at once.
  inject.mockImplementation(() => result.current.refused());
  await act(async () => result.current.refused());
  await pass(4_999);
  expect(inject).not.toHaveBeenCalled();
  await pass(1);
  expect(inject.mock.calls).toEqual([[jsCall("again")]]);
  for (let s = 5; s < 60; s++) await pass(1_000);
  expect(inject).toHaveBeenCalledTimes(4);
  // It answers.
  inject.mockReset();
  await pass(60_000);
  expect(inject).toHaveBeenCalledTimes(1);
});

it("asks nothing while the app is behind, and again once it is in front", async () => {
  const { result } = await renderHook(() => useViewerAgain(web));
  await act(async () => result.current.refused());
  await act(async () => turn("background"));
  await pass(600_000);
  expect(inject).not.toHaveBeenCalled();
  await act(async () => turn("active"));
  await pass(5_000);
  expect(inject).toHaveBeenCalledTimes(1);
});

it("asks nothing once the page is there, or gone", async () => {
  const { result, unmount } = await renderHook(() => useViewerAgain(web));
  await act(async () => result.current.refused());
  await act(async () => result.current.there());
  await pass(60_000);
  await act(async () => result.current.refused());
  await unmount();
  await pass(60_000);
  expect(inject).not.toHaveBeenCalled();
});
