import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, within } from "@testing-library/react-native";
import { SheetItem } from "./SheetItem";
import { screenReaderProblems } from "../test/a11y";

describe("SheetItem", () => {
  it("is a menu item read with its hint, and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<SheetItem label="Sources" hint="Your servers" icon="server" onPress={onPress} />);
    const item = screen.getByRole("menuitem", { name: "Sources, Your servers" });
    expect(screen.getByText("Your servers")).toBeTruthy();
    expect(item.props.accessibilityState).toEqual({ disabled: false });
    await fireEvent.press(item);
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("is a radio that reads checked", async () => {
    await render(<SheetItem kind="radio" label="Dark" checked onPress={() => undefined} />);
    expect(screen.getByRole("radio", { name: "Dark" }).props.accessibilityState).toEqual({ checked: true, disabled: false });
  });
  it("is a real switch, read unchecked, that calls onPress when flipped", async () => {
    const onPress = jest.fn();
    await render(<SheetItem kind="switch" label="Public" onPress={onPress} />);
    const sw = screen.getByRole("switch", { name: "Public" });
    expect(sw.props.accessibilityState).toEqual({ checked: false, disabled: false });
    expect(screen.queryByText("[off]")).toBeNull();
    await fireEvent.press(sw);
    expect(onPress).toHaveBeenCalledTimes(1);
  });
  it("does nothing when disabled", async () => {
    const onPress = jest.fn();
    await render(<SheetItem kind="radio" label="Work" disabled onPress={onPress} />);
    const item = screen.getByRole("radio", { name: "Work" });
    expect(item.props.accessibilityState).toEqual({ checked: false, disabled: true });
    await fireEvent.press(item);
    expect(onPress).not.toHaveBeenCalled();
  });
  it("reads a danger item in red", async () => {
    await render(<SheetItem label="Archive" danger onPress={() => undefined} />);
    expect(screen.getByText("Archive")).toHaveStyle({ color: "#B3261E" });
  });

  it("flips a switch from its words, and is read as one switch", async () => {
    const onPress = jest.fn();
    await render(<SheetItem kind="switch" label="Also remove the copies" hint="2 people have one" onPress={onPress} />);
    const row = within(screen.getByRole("switch"));
    await fireEvent.press(row.getByText("Also remove the copies"));
    await fireEvent.press(row.getByText("2 people have one"));
    expect(onPress).toHaveBeenCalledTimes(2);
    expect(screenReaderProblems()).toEqual([]);
  });
});
