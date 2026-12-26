import type { ReactNode } from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { describe, expect, it, jest } from "@jest/globals";
import { Text } from "./Text";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { Keyboard, Platform, Pressable, StyleSheet, type KeyboardEvent } from "react-native";
import { SafeArea } from "../test/safeArea";
import { Sheet } from "./Sheet";
import { screenReaderProblems } from "../test/a11y";
import { tap, withClock } from "../test/tap";

const BAR = 24;
const WithBar = (props: { children: ReactNode }) => (
  <SafeAreaProvider initialMetrics={{ frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 0, left: 0, right: 0, bottom: BAR } }}>
    {props.children}
  </SafeAreaProvider>
);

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
});
