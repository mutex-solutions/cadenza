import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { AccessibilityInfo } from "react-native";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { RecentStore } from "@cadenza/app-state";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { screenReaderOn } from "../../test/reader";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

let reader: ReturnType<typeof screenReaderOn>;
beforeEach(() => {
  reader = screenReaderOn();
});
afterEach(() => reader.off());

/** The rows the screen reader was moved to. */
async function focused() {
  await act(async () => undefined);
  const calls = jest.mocked(AccessibilityInfo.sendAccessibilityEvent).mock.calls as unknown as [{ props: { testID?: string } }, string][];
  return calls.filter((c) => c[1] === "focus").map(([view]) => view.props.testID);
}

async function setup(recent?: RecentStore) {
  const library = fakeLibrary({ libs: [sourceLib("home", [libItem("a1"), libItem("a2")])] });
  const { Wrapper } = shellWith(library, undefined, {}, recent);
  const props = {
    onOpen: jest.fn(),
    onOpenLink: jest.fn(),
    onSignIn: jest.fn(),
    menu: { copyLink: jest.fn(), access: jest.fn() },
    scroll: { current: 0 },
  };
  const show = async () => void (await render(<LibraryScreen {...props} />, { wrapper: Wrapper }));
  const drawn = () => fireEvent(screen.getByTestId("library"), "contentSizeChange", 400, 900);
  await show();
  await drawn();
  return { library, show, drawn, leave: () => screen.unmount() };
}

describe("Back from an artifact", () => {
  it("puts a screen reader on the row that was opened, once", async () => {
    const s = await setup();
    expect(await focused()).toEqual([]);
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    await s.show();
    await s.drawn();
    await s.drawn();
    expect(await focused()).toEqual(["row-a2"]);
    // Coming back from another screen later doesn't go there again.
    await s.leave();
    await s.show();
    await s.drawn();
    expect(await focused()).toEqual(["row-a2"]);
  });
  it("puts it on the row of Recently viewed that was opened", async () => {
    const entry = {
      url: "https://home.example/a/a1",
      kind: "artifact",
      title: "One",
      where: "home",
      source: "home",
      id: "a1",
      openedAt: 1,
    };
    const recent = new RecentStore({ shelf: { read: async () => JSON.stringify([entry]), write: async () => undefined }, now: () => 2 });
    await recent.load();
    recent.show(true);
    const s = await setup(recent);
    await fireEvent.press(screen.getByTestId("recent-0"));
    await s.leave();
    await s.show();
    await s.drawn();
    expect(await focused()).toEqual(["recent-0"]);
  });
  it("puts it there again a moment later, as TalkBack may have gone to the first row by itself", async () => {
    const s = await setup();
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    await s.show();
    jest.useFakeTimers();
    try {
      await s.drawn();
      expect(await focused()).toEqual(["row-a2"]);
      await act(async () => jest.advanceTimersByTime(700));
      expect(await focused()).toEqual(["row-a2", "row-a2"]);
    } finally {
      jest.useRealTimers();
    }
  });
  it("does not take it back once you touched the list", async () => {
    const s = await setup();
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    await s.show();
    jest.useFakeTimers();
    try {
      await s.drawn();
      expect(await focused()).toEqual(["row-a2"]);
      await fireEvent(screen.getByTestId("library"), "touchStart");
      await act(async () => jest.advanceTimersByTime(5000));
      expect(await focused()).toEqual(["row-a2"]);
    } finally {
      jest.useRealTimers();
    }
  });
  it("leaves it where you touched while the phone was still telling whether a screen reader is on", async () => {
    const s = await setup();
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    await s.show();
    let tell = (_on: boolean) => {};
    jest.mocked(AccessibilityInfo.isScreenReaderEnabled).mockReturnValueOnce(new Promise((go) => (tell = go)));
    await s.drawn();
    await fireEvent(screen.getByTestId("library"), "touchStart");
    await act(async () => tell(true));
    expect(await focused()).toEqual([]);
  });
  it("leaves it alone when the row is gone, or you touched the list first", async () => {
    const s = await setup();
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    await s.show();
    await fireEvent(screen.getByTestId("library"), "touchStart");
    await s.drawn();
    expect(await focused()).toEqual([]);
    await fireEvent.press(screen.getByTestId("row-a2"));
    await s.leave();
    const libs = [sourceLib("home", [libItem("a1")])];
    s.library.emit({ libs, allLibs: libs });
    await s.show();
    await s.drawn();
    expect(await focused()).toEqual([]);
  });
});
