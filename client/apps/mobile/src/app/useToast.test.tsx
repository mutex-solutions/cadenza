import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { AccessibilityInfo } from "react-native";
import { TOAST_MS, useToast } from "./useToast";

let reader: jest.SpiedFunction<typeof AccessibilityInfo.isScreenReaderEnabled>;
beforeEach(() => {
  jest.useFakeTimers();
  reader = jest.spyOn(AccessibilityInfo, "isScreenReaderEnabled");
});
afterEach(() => {
  jest.useRealTimers();
  reader.mockRestore();
});

async function shown(readerOn: boolean, undo?: () => void) {
  reader.mockResolvedValue(readerOn);
  const { result } = await renderHook(() => useToast());
  await act(async () => result.current.show("Archived", undo));
  return { text: () => result.current.toast?.text, result };
}
const pass = (ms: number) => act(async () => void jest.advanceTimersByTime(ms));

describe("useToast", () => {
  it("goes after a moment", async () => {
    const t = await shown(false, jest.fn());
    await pass(TOAST_MS - 1);
    expect(t.text()).toBe("Archived");
    await pass(1);
    expect(t.text()).toBeUndefined();
  });
  it("keeps Undo for a screen reader until it is closed, however many swipes away it is", async () => {
    const undo = jest.fn();
    const t = await shown(true, undo);
    await pass(3_600_000);
    expect(t.text()).toBe("Archived");
    await act(async () => t.result.current.toast?.close?.());
    expect(t.text()).toBeUndefined();
    expect(undo).not.toHaveBeenCalled();
  });
  it("has nothing to close when it goes by itself", async () => {
    expect((await shown(false, jest.fn())).result.current.toast?.close).toBeUndefined();
    expect((await shown(true)).result.current.toast?.close).toBeUndefined();
  });
  it("needs no longer with a screen reader when there is nothing to press", async () => {
    const t = await shown(true);
    await pass(TOAST_MS);
    expect(t.text()).toBeUndefined();
  });
  it("says every message aloud, also the same one twice", async () => {
    const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockClear();
    const t = await shown(true);
    await act(async () => t.result.current.show("Archived"));
    expect(say.mock.calls.map((c) => c[0])).toEqual(["Archived", "Archived"]);
  });
  it("runs Undo once and goes", async () => {
    const undo = jest.fn();
    const t = await shown(true, undo);
    await act(async () => t.result.current.toast?.undo?.());
    expect(undo).toHaveBeenCalledTimes(1);
    expect(t.text()).toBeUndefined();
  });
  it("gives the next message its own time", async () => {
    const t = await shown(true, jest.fn());
    await pass(TOAST_MS - 1);
    await act(async () => t.result.current.show("Copied"));
    await pass(TOAST_MS - 1);
    expect(t.text()).toBe("Copied");
    await pass(1);
    expect(t.text()).toBeUndefined();
  });
  it("doesn't keep the next message when the phone answers late about the one before", async () => {
    let answer: (on: boolean) => void = () => undefined;
    reader.mockReturnValue(new Promise<boolean>((done) => (answer = done)));
    const { result } = await renderHook(() => useToast());
    await act(async () => result.current.show("Archived", jest.fn()));
    await act(async () => result.current.show("Copied"));
    await act(async () => answer(true));
    expect(result.current.toast?.close).toBeUndefined();
    await pass(TOAST_MS);
    expect(result.current.toast).toBeNull();
  });
  it("stays as long as it is told to, and with a screen reader its Undo still stays until closed", async () => {
    reader.mockResolvedValue(false);
    const { result } = await renderHook(() => useToast());
    await act(async () => result.current.show("Not allowed", () => undefined, 10_000));
    await pass(9_999);
    expect(result.current.toast?.text).toBe("Not allowed");
    await pass(1);
    expect(result.current.toast).toBeNull();
    reader.mockResolvedValue(true);
    await act(async () => result.current.show("Not allowed", () => undefined, 10_000));
    await pass(3_600_000);
    expect(result.current.toast?.close).toBeDefined();
  });
});
