import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SheetItem } from "./SheetItem";

describe("SheetItem", () => {
  it("is a menu item read with its hint, and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<SheetItem label="Sources" hint="Your servers" onPress={onPress} />);
    const item = screen.getByRole("menuitem", { name: "Sources, Your servers" });
    expect(screen.getByText("Your servers")).toBeTruthy();
    expect(item.props.accessibilityState).toEqual({ checked: undefined, disabled: false });
    await fireEvent.press(item);
    expect(onPress).toHaveBeenCalledTimes(1);
  });
  it("is a radio that reads checked and shows a filled mark", async () => {
    await render(<SheetItem kind="radio" label="Dark" checked onPress={() => undefined} />);
    expect(screen.getByRole("radio", { name: "Dark" }).props.accessibilityState).toEqual({ checked: true, disabled: false });
    expect(screen.getByText("●")).toBeTruthy();
  });
  it("is a switch that reads unchecked and shows [off]", async () => {
    await render(<SheetItem kind="switch" label="Public" onPress={() => undefined} />);
    expect(screen.getByRole("switch", { name: "Public" }).props.accessibilityState).toEqual({ checked: false, disabled: false });
    expect(screen.getByText("[off]")).toBeTruthy();
  });
  it("does nothing when disabled", async () => {
    const onPress = jest.fn();
    await render(<SheetItem kind="radio" label="Work" disabled onPress={onPress} />);
    const item = screen.getByRole("radio", { name: "Work" });
    expect(item.props.accessibilityState).toEqual({ checked: false, disabled: true });
    await fireEvent.press(item);
    expect(onPress).not.toHaveBeenCalled();
  });
});
