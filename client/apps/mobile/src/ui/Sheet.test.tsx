import { describe, expect, it, jest } from "@jest/globals";
import { Text } from "./Text";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { Keyboard, StyleSheet, type KeyboardEvent } from "react-native";
import { SafeArea } from "../test/safeArea";
import { Sheet } from "./Sheet";
import { screenReaderProblems } from "../test/a11y";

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

  it("takes the second tap of a double tap for nothing: it neither closes the sheet nor presses a button in it", async () => {
    let now = 1_000_000;
    const clock = jest.spyOn(Date, "now").mockImplementation(() => now);
    const sheet = (visible: boolean) => (
      <Sheet visible={visible} title="Filter" onClose={() => undefined} testID="sheet">
        <Text>Body</Text>
      </Sheet>
    );
    // What the sheet keeps from everything in it, scrim and buttons alike.
    const kept = () => (screen.getByTestId("sheet-root").props.onStartShouldSetResponderCapture as () => boolean)();
    try {
      await render(sheet(false), { wrapper: SafeArea });
      now += 60_000;
      await screen.rerender(sheet(true));
      now += 300;
      expect(kept()).toBe(true);
      now += 200;
      expect(kept()).toBe(false);
      // Opened once more, it starts again.
      await screen.rerender(sheet(false));
      now += 60_000;
      await screen.rerender(sheet(true));
      expect(kept()).toBe(true);
    } finally {
      clock.mockRestore();
    }
  });

  it("rides above the keyboard while it's up, so fields and buttons stay in sight (QA F4)", async () => {
    const on: Record<string, (e: KeyboardEvent) => void> = {};
    const spy = jest.spyOn(Keyboard, "addListener").mockImplementation(((name: string, f: (e: KeyboardEvent) => void) => {
      on[name] = f;
      return { remove: () => undefined };
    }) as never);
    await render(
      <Sheet visible title="Pair a CLI" onClose={() => undefined} testID="pair">
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    const pad = () => StyleSheet.flatten(screen.getByTestId("pair-root").props.style).paddingBottom;
    expect(pad()).toBe(0);
    const show = on.keyboardWillShow ?? on.keyboardDidShow;
    const hide = on.keyboardWillHide ?? on.keyboardDidHide;
    await act(() => show!({ endCoordinates: { height: 336, screenX: 0, screenY: 508, width: 390 } } as KeyboardEvent));
    expect(pad()).toBe(336);
    await act(() => hide!({} as KeyboardEvent));
    expect(pad()).toBe(0);
    spy.mockRestore();
  });
});
