import { describe, expect, it, jest } from "@jest/globals";
import { AccessibilityInfo, StyleSheet } from "react-native";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ScreenBar } from "./ScreenBar";
import { screenReaderProblems } from "../../test/a11y";

describe("ScreenBar", () => {
  it("names the screen and goes back", async () => {
    const onBack = jest.fn();
    await render(<ScreenBar title="Settings" onBack={onBack} />);
    expect(screen.getByRole("header", { name: "Settings" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(onBack).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("moves a screen reader to the title when the screen opens, and again when the step changes", async () => {
    const reader = jest.spyOn(AccessibilityInfo, "isScreenReaderEnabled").mockResolvedValue(true);
    const focus = jest.spyOn(AccessibilityInfo, "sendAccessibilityEvent").mockClear();
    await render(<ScreenBar title="Sources" onBack={() => undefined} />);
    await waitFor(() => expect(focus).toHaveBeenCalledTimes(1));
    expect(focus.mock.calls[0]?.[1]).toBe("focus");
    await screen.rerender(<ScreenBar title="Sources" onBack={() => undefined} />);
    await screen.rerender(<ScreenBar title="Sign in" onBack={() => undefined} />);
    await waitFor(() => expect(focus).toHaveBeenCalledTimes(2));
    reader.mockResolvedValue(false);
  });
  it("lets a long title shrink and wrap beside Back instead of pushing it off a narrow screen", async () => {
    const title = "Sign in to cadenza.mutex.solutions";
    await render(<ScreenBar title={title} onBack={() => undefined} />);
    const header = screen.getByRole("header", { name: title });
    expect(StyleSheet.flatten(header.props.style)).toMatchObject({ flexShrink: 1 });
    expect(header.props.numberOfLines).toBeUndefined();
    const back = screen.getByRole("button", { name: "Back" });
    const backStyle = StyleSheet.flatten(typeof back.props.style === "function" ? back.props.style({ pressed: false }) : back.props.style);
    expect(backStyle).toMatchObject({ flexShrink: 0, minHeight: 44 });
    expect(backStyle.height).toBeUndefined();
  });
  it("leaves the room under it to the page when the phone's text is at its largest", async () => {
    await render(<ScreenBar title="Connect your server" onBack={() => undefined} />);
    expect(screen.getByRole("header").props.maxFontSizeMultiplier).toBe(1.55);
    expect(screen.getByText("Back").props.maxFontSizeMultiplier).toBe(1.55);
  });
});
