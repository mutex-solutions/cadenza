import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { AccessibilityInfo } from "react-native";
import { useSheetOpen } from "../ui/sheetsOpen";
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
  it("lets a reminder with no timeout be dismissed", async () => {
    const t = await shown(false);
    await act(async () => t.result.current.show("Reminder", undefined, 0));
    expect(t.result.current.toast?.close).toBeDefined();
    await act(async () => t.result.current.toast?.close?.());
    expect(t.text()).toBeUndefined();
  });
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
  it("stays as long as it is told to, and with a screen reader until it is closed", async () => {
    const t = await shown(false);
    await act(async () => t.result.current.show("Not allowed", jest.fn(), 10_000));
    await pass(9_999);
    expect(t.text()).toBe("Not allowed");
    await pass(1);
    expect(t.text()).toBeUndefined();
    reader.mockResolvedValue(true);
    await act(async () => t.result.current.show("Not allowed", jest.fn(), 10_000));
    await pass(3_600_000);
    expect(t.text()).toBe("Not allowed");
    await act(async () => t.result.current.toast?.close?.());
    expect(t.text()).toBeUndefined();
  });
  it("keeps an Undo on screen when news arrives, also without Open, and shows the news after it", async () => {
    reader.mockResolvedValue(false);
    for (const open of [jest.fn(), undefined]) {
      const { result } = await renderHook(() => useToast());
      await act(async () => result.current.show("Deleted", jest.fn()));
      await act(async () => result.current.news("Mai shared something", open));
      expect(result.current.toast?.text).toBe("Deleted");
      await act(async () => jest.advanceTimersByTime(TOAST_MS));
      expect(result.current.toast?.text).toBe("Mai shared something");
      expect(!!result.current.toast?.open).toBe(!!open);
      await act(async () => result.current.toast?.open?.());
      if (open) {
        expect(open).toHaveBeenCalledTimes(1);
        expect(result.current.toast).toBeNull();
      }
    }
  });

  it("shows news that waited after Undo has answered, not for a moment before it", async () => {
    reader.mockResolvedValue(false);
    const { result } = await renderHook(() => useToast());
    const undo = jest.fn(() => void setTimeout(() => result.current.show("“Plan” is back"), 500));
    await act(async () => result.current.show("Removed “Plan” from your library", undo));
    await act(async () => result.current.news("Mai shared “Budget” with you", jest.fn()));
    await act(async () => result.current.toast?.undo?.());
    await act(async () => jest.advanceTimersByTime(499));
    expect(result.current.toast).toBeNull();
    await act(async () => jest.advanceTimersByTime(1));
    expect(result.current.toast?.text).toBe("“Plan” is back");
    await act(async () => jest.advanceTimersByTime(TOAST_MS));
    expect(result.current.toast?.text).toBe("Mai shared “Budget” with you");
    expect(undo).toHaveBeenCalledTimes(1);
  });

  it("shows news after an Undo that says nothing, and again after a message that replaced it", async () => {
    reader.mockResolvedValue(false);
    const { result } = await renderHook(() => useToast());
    await act(async () => result.current.show("Deleted", jest.fn()));
    await act(async () => result.current.news("Mai shared “Plan” with you", jest.fn()));
    await act(async () => result.current.toast?.undo?.());
    await act(async () => jest.advanceTimersByTime(TOAST_MS));
    expect(result.current.toast?.text).toBe("Mai shared “Plan” with you");
    await act(async () => result.current.show("Copied"));
    expect(result.current.toast?.text).toBe("Copied");
    await act(async () => jest.advanceTimersByTime(TOAST_MS));
    expect(result.current.toast?.text).toBe("Mai shared “Plan” with you");
  });

  it("shows one news after the other", async () => {
    reader.mockResolvedValue(false);
    const { result } = await renderHook(() => useToast());
    await act(async () => ["Work stays", "Lab stays"].forEach((t) => result.current.news(t)));
    expect(result.current.toast?.text).toBe("Work stays");
    await pass(TOAST_MS);
    expect(result.current.toast?.text).toBe("Lab stays");
    await pass(TOAST_MS);
    expect(result.current.toast).toBeNull();
  });

  it("holds news back while a sheet lies over it, and shows it once the last one closed", async () => {
    reader.mockResolvedValue(false);
    const { result } = await renderHook(() => useToast());
    const sheet = await renderHook((p: { open: boolean }) => useSheetOpen(p.open), { initialProps: { open: true } });
    await act(async () => result.current.show("Copied"));
    await act(async () => result.current.news("Work stays"));
    await pass(TOAST_MS * 3);
    expect(result.current.toast).toBeNull();
    await sheet.rerender({ open: false });
    expect(result.current.toast?.text).toBe("Work stays");
  });
});

async function watched(readerOn = false, delivered = false) {
  reader.mockResolvedValue(readerOn);
  const { result, unmount } = await renderHook(useToast);
  const undo = jest.fn();
  const stop = jest.fn();
  let remove: () => void;
  await act(async () =>
    result.current.show("Sent", undo, undefined, (gone) => {
      remove = gone;
      if (delivered) gone();
      return stop;
    }),
  );
  return { result, unmount, undo, stop, deliver: () => act(async () => remove()) };
}

it("ignores a late press on a removed Undo without closing the message", async () => {
  const t = await watched();
  const press = t.result.current.toast!.undo!;
  await t.deliver();
  await act(async () => press());
  expect(t.undo).not.toHaveBeenCalled();
  expect(t.result.current.toast?.text).toBe("Sent");
  await pass(TOAST_MS);
  expect(t.result.current.toast).toBeNull();
  expect(t.stop).toHaveBeenCalledTimes(1);
});

it("does not bring Undo back when the screen reader answers after delivery", async () => {
  const t = await watched(true, true);
  expect(t.result.current.toast?.text).toBe("Sent");
  expect(t.result.current.toast?.undo).toBeUndefined();
  await pass(TOAST_MS);
  expect(t.result.current.toast).toBeNull();
});

it("keeps the screen reader's Close after Undo goes away", async () => {
  const t = await watched(true);
  await t.deliver();
  await pass(TOAST_MS);
  expect(t.result.current.toast?.text).toBe("Sent");
  expect(t.result.current.toast?.undo).toBeUndefined();
  await act(async () => t.result.current.toast?.close?.());
  expect(t.result.current.toast).toBeNull();
});

it("stops watching on replacement and ignores late delivery of the first message", async () => {
  const t = await watched();
  const later = jest.fn();
  await act(async () => t.result.current.show("Archived", later));
  expect(t.stop).toHaveBeenCalledTimes(1);
  await t.deliver();
  await act(async () => t.result.current.toast?.undo?.());
  expect(later).toHaveBeenCalledTimes(1);
});

it("stops watching on unmount", async () => {
  const t = await watched();
  await t.unmount();
  expect(t.stop).toHaveBeenCalledTimes(1);
});
