import { useEffect, type ReactNode } from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { Text } from "./Text";
import { act, fireEvent, render, screen, within } from "@testing-library/react-native";
import { Dimensions, Keyboard, Platform, Pressable, StyleSheet, type KeyboardEvent } from "react-native";
import { SafeArea } from "../test/safeArea";
import { textAt } from "../test/textSize";
import { Sheet } from "./Sheet";
import { screenReaderProblems } from "../test/a11y";
import { tap, withClock } from "../test/tap";

const BAR = 24;
const WithBar = (props: { children: ReactNode }) => (
  <SafeAreaProvider initialMetrics={{ frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 0, left: 0, right: 0, bottom: BAR } }}>
    {props.children}
  </SafeAreaProvider>
);

afterEach(() => void jest.restoreAllMocks());

describe("Sheet", () => {
  it("shows its title as a header and its children when visible", async () => {
    await render(
      <Sheet visible title="Filter" onClose={() => undefined} testID="sheet">
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    expect(screen.getByRole("header", { name: "Filter" })).toBeTruthy();
    expect(screen.getByText("Body")).toBeTruthy();
    expect(screen.getByTestId("sheet").props.accessibilityViewIsModal).toBe(true);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows a step's title whole with large text: it can be the question its button answers", async () => {
    const lines = async (onBack?: () => void) => {
      await render(
        <Sheet visible title="Remove Phương?" onClose={() => undefined} onBack={onBack}>
          <Text>Body</Text>
        </Sheet>,
        { wrapper: SafeArea },
      );
      const { numberOfLines } = screen.getByRole("header").props;
      await screen.unmount();
      return numberOfLines;
    };
    const back = () => undefined;
    textAt(2);
    expect([await lines(back), await lines()]).toEqual([5, 2]);
    textAt(1);
    expect(await lines(back)).toBe(2);
  });
  it("lets the footer scroll while you write with very large text, or no line of yours is in sight", async () => {
    const metrics = jest.spyOn(Keyboard, "metrics");
    const before = Dimensions.get("window");
    const footerScrolls = async (fontScale: number, height: number, phone = 667) => {
      Dimensions.set({ window: { ...before, height: phone, fontScale } });
      metrics.mockReturnValue(height ? { screenX: 0, screenY: 451, width: 375, height } : undefined);
      await render(
        <Sheet visible title="Write your own…" onClose={() => undefined} footer={<Text>Done</Text>} testID="sheet">
          <Text>Body</Text>
        </Sheet>,
        { wrapper: SafeArea },
      );
      const inside = within(screen.getByTestId("sheet-body")).queryByText("Done") !== null;
      const { numberOfLines } = screen.getByRole("header").props;
      expect(screen.getAllByText("Done")).toHaveLength(1);
      await screen.unmount();
      return [inside, numberOfLines];
    };
    expect(await footerScrolls(3, 216)).toEqual([true, 2]);
    expect(await footerScrolls(3, 0)).toEqual([false, 2]);
    expect(await footerScrolls(1.5, 216)).toEqual([false, 2]);
    // A tall phone has the room beside its keyboard.
    expect(await footerScrolls(2, 336, 956)).toEqual([false, 2]);
    Dimensions.set({ window: before });
  });
  it("gives a title two lines with the largest text while you write, and scrolls it away on a phone held sideways", async () => {
    const before = Dimensions.get("window");
    const metrics = jest.spyOn(Keyboard, "metrics");
    const linesOf = async (height: number, keyboard: number, fontScale: number, onBack?: () => void) => {
      Dimensions.set({ window: { ...before, height, fontScale } });
      metrics.mockReturnValue({ screenX: 0, screenY: height - keyboard, width: 402, height: keyboard });
      await render(
        <Sheet visible testID="sheet" title="Write your own…" onClose={() => undefined} onBack={onBack}>
          <Text>Body</Text>
        </Sheet>,
        { wrapper: SafeArea },
      );
      const { numberOfLines } = screen.getByRole("header").props;
      expect(within(screen.getByTestId("sheet-body")).queryByRole("header") !== null).toBe(height === 402);
      await screen.unmount();
      return numberOfLines;
    };
    expect(await linesOf(874, 301, 3.12)).toBe(2);
    // Also in a step, whose title is whole while the keyboard is down.
    expect(await linesOf(874, 301, 3.12, () => undefined)).toBe(2);
    expect(await linesOf(667, 260, 3.12)).toBe(2);
    expect(await linesOf(402, 240, 3.12)).toBe(2);
    expect(await linesOf(874, 301, 1)).toBe(2);
    Dimensions.set({ window: before });
  });
  it("offers a screen reader one Close, after the title: Android doesn't hide what is beside a modal view", async () => {
    await render(
      <Sheet visible title="Filter" onClose={() => undefined}>
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    const read = screen.getAllByLabelText("Close", { includeHiddenElements: true });
    expect(read.map((b) => b.props.testID)).toEqual(["sheet-close"]);
    expect(screen.getByTestId("sheet-scrim", { includeHiddenElements: true }).props.importantForAccessibility).toBe("no-hide-descendants");
  });
  it("has a Close for a screen reader also where none is drawn, and a finger goes through it", async () => {
    const onClose = jest.fn();
    const closes = () => screen.queryAllByRole("button", { name: "Close" }).map((b) => b.props.testID as string);
    const plain = (footer?: ReactNode) => (
      <Sheet visible plain title="Cadenza" footer={footer} onClose={onClose}>
        <Text>Body</Text>
      </Sheet>
    );
    for (const os of ["ios", "android"] as const) {
      onClose.mockClear();
      jest.replaceProperty(Platform, "OS", os);
      await render(plain(), { wrapper: SafeArea });
      expect(closes()).toEqual(["sheet-close-spoken"]);
      const close = screen.getByTestId("sheet-close-spoken");
      expect(close.props.pointerEvents).toBe("none");
      expect(close.props.accessibilityActions).toEqual(os === "android" ? [{ name: "activate" }] : undefined);
      if (os === "ios") await fireEvent(close, "accessibilityTap");
      else await fireEvent(close, "accessibilityAction", { nativeEvent: { actionName: "activate" } });
      expect(onClose).toHaveBeenCalledTimes(1);
      // A footer has its own button, and large text draws the ×.
      await screen.rerender(plain(<Text>Done</Text>));
      expect(closes()).toEqual([]);
      await screen.unmount();
      textAt(2);
      await render(plain(), { wrapper: SafeArea });
      expect(closes()).toEqual(["sheet-close"]);
      await screen.unmount();
      textAt(1);
    }
  });
  it("renders nothing when hidden", async () => {
    await render(
      <Sheet visible={false} title="Filter" onClose={() => undefined}>
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    expect(screen.queryByText("Body")).toBeNull();
  });
  it("closes with × in its header and with the scrim", async () => {
    const onClose = jest.fn();
    await render(
      <Sheet visible title="Filter" onClose={onClose}>
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    await fireEvent.press(screen.getByTestId("sheet-close"));
    expect(onClose).toHaveBeenCalledTimes(1);
    await fireEvent.press(screen.getByTestId("sheet-scrim", { includeHiddenElements: true }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("darkens what is above it, unless its words are about something there", async () => {
    const color = () => StyleSheet.flatten(screen.getByTestId("sheet-scrim", { includeHiddenElements: true }).props.style).backgroundColor;
    const sheet = (clear: boolean) => (
      <Sheet visible clear={clear} title="Comment" onClose={() => undefined}>
        <Text>Body</Text>
      </Sheet>
    );
    await render(sheet(false), { wrapper: SafeArea });
    expect(color()).not.toBe("transparent");
    await screen.rerender(sheet(true));
    expect(color()).toBe("transparent");
  });

  it("in a step, Back in the header and Android's Back go one step back and don't close it", async () => {
    const onClose = jest.fn();
    const onBack = jest.fn();
    await render(
      <Sheet visible title="Step" onClose={onClose} onBack={onBack} testID="sheet">
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    await fireEvent(screen.getByTestId("sheet-root").parent!, "requestClose");
    expect(onBack).toHaveBeenCalledTimes(2);
    expect(onClose).not.toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("takes the second tap of a double tap for nothing: it neither closes the sheet nor presses a button in it", async () => {
    const onClose = jest.fn();
    const onSend = jest.fn();
    const sheet = (visible: boolean) => (
      <Sheet visible={visible} title="Filter" onClose={onClose} footer={<Pressable testID="send" onPress={onSend} />}>
        <Text>Body</Text>
      </Sheet>
    );
    const tapBoth = async () => {
      await tap(screen.getByTestId("sheet-scrim", { includeHiddenElements: true }));
      await tap(screen.getByTestId("send"));
    };
    await withClock(async (later) => {
      await render(sheet(false), { wrapper: SafeArea });
      // Opened once more, it starts again.
      for (const time of [1, 2]) {
        later(60_000);
        await screen.rerender(sheet(true));
        later(300);
        await tapBoth();
        expect([onClose, onSend].map((f) => f.mock.calls.length)).toEqual([time - 1, time - 1]);
        later(200);
        await tapBoth();
        expect([onClose, onSend].map((f) => f.mock.calls.length)).toEqual([time, time]);
        await screen.rerender(sheet(false));
      }
    });
  });

  it.each([
    ["ios", 336],
    // Android's height leaves out the bar at the bottom, and the sheet reaches behind it.
    ["android", 336 + BAR],
  ] as const)("rides above the keyboard while it's up, so fields and buttons stay in sight (%s, QA F4)", async (os, above) => {
    const was = Platform.OS;
    Platform.OS = os;
    const on: Record<string, (e: KeyboardEvent) => void> = {};
    const spy = jest.spyOn(Keyboard, "addListener").mockImplementation(((name: string, f: (e: KeyboardEvent) => void) => {
      on[name] = f;
      return { remove: () => undefined };
    }) as never);
    try {
      await render(
        <Sheet visible title="Pair a CLI" onClose={() => undefined} testID="pair">
          <Text>Body</Text>
        </Sheet>,
        { wrapper: WithBar },
      );
      const pad = () => StyleSheet.flatten(screen.getByTestId("pair-root").props.style).paddingBottom;
      expect(pad()).toBe(0);
      const show = on.keyboardWillShow ?? on.keyboardDidShow;
      const hide = on.keyboardWillHide ?? on.keyboardDidHide;
      await act(() => show!({ endCoordinates: { height: 336, screenX: 0, screenY: 508, width: 390 } } as KeyboardEvent));
      expect(pad()).toBe(above);
      await act(() => hide!({} as KeyboardEvent));
      expect(pad()).toBe(0);
    } finally {
      spy.mockRestore();
      Platform.OS = was;
    }
  });

  it.each([
    // iOS counts the bar at the bottom as part of the keyboard, Android doesn't, and the sheet's window reaches below it.
    ["ios", 336],
    ["android", 360],
  ] as const)("opened with the keyboard up, keeps its last line above it and the bar under it on %s", async (os, above) => {
    jest.replaceProperty(Platform, "OS", os);
    jest.spyOn(Keyboard, "metrics").mockReturnValue({ height: 336, screenX: 0, screenY: 508, width: 390 });
    await render(
      <Sheet visible title="Share" onClose={() => undefined} testID="sheet">
        <Text>Body</Text>
      </Sheet>,
      { wrapper: WithBar },
    );
    expect(StyleSheet.flatten(screen.getByTestId("sheet-root").props.style).paddingBottom).toBe(above);
  });

  it("starts at its top with another screen in it, and keeps place and fields when only its buttons changed", async () => {
    const mounted = jest.fn();
    const Body = () => {
      useEffect(() => void mounted(), []);
      return <Text>Body</Text>;
    };
    const sheet = (screenName: string, step: string) => (
      <Sheet visible title="Share" onClose={() => undefined} screen={screenName} step={step}>
        <Body />
      </Sheet>
    );
    await render(sheet("give", "1"), { wrapper: SafeArea });
    await screen.rerender(sheet("give", "2"));
    expect(mounted).toHaveBeenCalledTimes(1);
    await screen.rerender(sheet("choices", "2"));
    expect(mounted).toHaveBeenCalledTimes(2);
  });
});
