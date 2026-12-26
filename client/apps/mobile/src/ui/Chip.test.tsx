import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Chip, CHIP_SLOP } from "./Chip";
import { screenReaderProblems } from "../test/a11y";

function height(el: { props: { style?: unknown } }, key: "minHeight" | "height" = "minHeight"): number {
  const raw = el.props.style;
  const style = typeof raw === "function" ? (raw as (s: { pressed: boolean }) => unknown)({ pressed: false }) : raw;
  return (StyleSheet.flatten(style as never) as Record<string, number | undefined>)[key] ?? 0;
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
    expect(screenReaderProblems()).toEqual([]);
  });
  it("is drawn 32 pt tall, with a 44 pt tap target", async () => {
    await render(<Chip label="Filter" menu onPress={() => undefined} accessibilityLabel="Filter" />);
    const h = height(screen.getByRole("button", { name: "Filter" }));
    expect(h).toBe(32);
    expect(h + CHIP_SLOP.top + CHIP_SLOP.bottom).toBeGreaterThanOrEqual(44);
  });
  it("keeps a long name inside its row", async () => {
    await render(<Chip label="Nguyễn Thị Hoàng Minh Khánh Phương" onPress={() => undefined} accessibilityLabel="Add" />);
    expect(StyleSheet.flatten(screen.getByRole("button", { name: "Add" }).props.style)).toMatchObject({ maxWidth: "100%" });
    expect(StyleSheet.flatten(screen.getByText(/^Nguyễn/).props.style)).toMatchObject({ flexShrink: 1 });
  });
  it("grows with large text", async () => {
    await render(<Chip label="Filter" menu onPress={() => undefined} accessibilityLabel="Filter" />);
    expect(height(screen.getByRole("button", { name: "Filter" }), "height")).toBe(0);
  });
  it("fills with the accent when pressed", async () => {
    await render(<Chip label="Needs you" pressed onPress={() => undefined} accessibilityLabel="Needs you" />);
    expect(screen.getByRole("button", { name: "Needs you" })).toHaveStyle({ backgroundColor: "#5B3DF5" });
  });
  it("is a collapsed menu button when menu is set", async () => {
    await render(<Chip label="Filter" menu onPress={() => undefined} accessibilityLabel="Filter" />);
    expect(screen.getByRole("button", { name: "Filter" }).props.accessibilityState).toEqual({ expanded: false });
  });
});
