import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Button } from "./Button";

describe("Button", () => {
  it("is a button with its title that calls onPress", async () => {
    const onPress = jest.fn();
    await render(<Button title="Save" kind="primary" onPress={onPress} />);
    const btn = screen.getByRole("button", { name: "Save" });
    expect(btn.props.accessibilityState).toEqual({ disabled: false, busy: false });
    await fireEvent.press(btn);
    expect(onPress).toHaveBeenCalledTimes(1);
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
    await fireEvent.press(screen.getByTestId("b"));
    expect(onPress).not.toHaveBeenCalled();
  });
});
