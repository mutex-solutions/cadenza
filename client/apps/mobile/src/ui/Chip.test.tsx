import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Chip } from "./Chip";

function minHeight(el: { props: { style?: unknown } }): number {
  const raw = el.props.style;
  const style = typeof raw === "function" ? (raw as (s: { pressed: boolean }) => unknown)({ pressed: false }) : raw;
  return (StyleSheet.flatten(style as never) as { minHeight?: number }).minHeight ?? 0;
}

describe("Chip", () => {
  it("shows its label and count, reads as selected when pressed, and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<Chip label="Needs you" count={3} pressed onPress={onPress} accessibilityLabel="Needs you, 3" />);
    const chip = screen.getByRole("button", { name: "Needs you, 3" });
    expect(screen.getByText("3")).toBeTruthy();
    expect(chip.props.accessibilityState).toEqual({ selected: true });
    await fireEvent.press(chip);
    expect(onPress).toHaveBeenCalledTimes(1);
  });
  it("is at least 44 pt tall for a comfortable tap", async () => {
    await render(<Chip label="Filter ▾" menu onPress={() => undefined} accessibilityLabel="Filter" />);
    expect(minHeight(screen.getByRole("button", { name: "Filter" }))).toBeGreaterThanOrEqual(44);
  });
  it("is a collapsed menu button when menu is set", async () => {
    await render(<Chip label="Filter ▾" menu onPress={() => undefined} accessibilityLabel="Filter" />);
    expect(screen.getByRole("button", { name: "Filter" }).props.accessibilityState).toEqual({ expanded: false });
  });
});
