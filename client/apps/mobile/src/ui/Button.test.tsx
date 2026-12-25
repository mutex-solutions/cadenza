import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { colorsFor } from "../lib/palette";
import { Button, buttonColors } from "./Button";
import { screenReaderProblems } from "../test/a11y";

describe("Button", () => {
  it("is a button with its title that calls onPress", async () => {
    const onPress = jest.fn();
    await render(<Button title="Save" kind="primary" onPress={onPress} />);
    const btn = screen.getByRole("button", { name: "Save" });
    // busy is spelled out, so Android stops reading "busy" once a busy button is idle again.
    expect(btn.props.accessibilityState).toMatchObject({ disabled: false, busy: false });
    await fireEvent.press(btn);
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("ignores presses when disabled", async () => {
    const onPress = jest.fn();
    await render(<Button title="Save" disabled onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Save" }));
    expect(onPress).not.toHaveBeenCalled();
  });
  it("shows a spinner and reads busy while busy", async () => {
    const onPress = jest.fn();
    await render(<Button testID="b" title="Save" busy onPress={onPress} />);
    expect(screen.queryByText("Save")).toBeNull();
    expect(screen.getByTestId("b").props.accessibilityState).toMatchObject({ disabled: true, busy: true });
    expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("b"));
    expect(onPress).not.toHaveBeenCalled();
  });
  it.each(["light", "dark"] as const)("primary is ink with text on ink in %s, never the accent", (scheme) => {
    const { colors } = colorsFor(scheme, null);
    expect(buttonColors(colors, scheme, "primary", false)).toEqual({ bg: colors.ink, fg: colors.onInk });
    expect(buttonColors(colors, scheme, "primary", false).bg).not.toBe(colors.accent);
  });
  it("a disabled primary turns quiet grey; secondary keeps its ring", () => {
    const { colors } = colorsFor("dark", null);
    expect(buttonColors(colors, "dark", "primary", true)).toEqual({ bg: colors.surface, fg: colors.mutedOnFill });
    expect(buttonColors(colors, "dark", "secondary", false)).toEqual({ bg: colors.sheet, fg: colors.text, ring: colors.lineStrong });
  });
});
