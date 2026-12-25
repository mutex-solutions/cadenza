import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Keyboard, StyleSheet } from "react-native";
import { fakeKeyboard } from "../test/keyboard";
import { SafeArea } from "../test/safeArea";
import { Toast } from "./Toast";
import { screenReaderProblems } from "../test/a11y";

describe("Toast", () => {
  it("is an alert with its text and no Undo by default", async () => {
    await render(<Toast text="Copied" />, { wrapper: SafeArea });
    const toast = screen.getByTestId("toast");
    expect(screen.getByRole("alert", { name: "Copied" })).toBeTruthy();
    // useToast says it; a live region would say it again on some phones.
    expect(toast.props.accessibilityLiveRegion).toBeUndefined();
    expect(screen.getByText("Copied")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows Undo when the action can be undone", async () => {
    const onUndo = jest.fn();
    await render(<Toast text="Unstarred" onUndo={onUndo} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("button", { name: "Undo" }));
    expect(onUndo).toHaveBeenCalledTimes(1);
  });
  it("has a Close, named for its message, when it stays", async () => {
    const onClose = jest.fn();
    await render(<Toast text="Unstarred" onUndo={jest.fn()} onClose={onClose} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("button", { name: "Close message" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows Open for news", async () => {
    const onOpen = jest.fn();
    await render(<Toast text="Mai shared “Plan” with you" onOpen={onOpen} />, { wrapper: SafeArea });
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Open" }));
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("sits above the keyboard while it's up, so Undo can be reached", async () => {
    const keyboard = fakeKeyboard();
    await render(<Toast text="Renamed" onUndo={jest.fn()} />, { wrapper: SafeArea });
    const bottom = () => StyleSheet.flatten(screen.getByTestId("toast").props.style).bottom;
    expect(bottom()).toBe(16);
    await keyboard.show(336);
    expect(bottom()).toBe(352);
    await keyboard.hide();
    expect(bottom()).toBe(16);
    keyboard.restore();
  });
  it("sits above a keyboard that was up before it came", async () => {
    const metrics = jest.spyOn(Keyboard, "metrics").mockReturnValue({ height: 336, screenX: 0, screenY: 0, width: 390 });
    await render(<Toast text="Work stays" />, { wrapper: SafeArea });
    expect(StyleSheet.flatten(screen.getByTestId("toast").props.style).bottom).toBe(352);
    metrics.mockRestore();
  });
});
