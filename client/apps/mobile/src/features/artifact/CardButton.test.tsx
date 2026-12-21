import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { CardButton } from "./CardButton";
import { screenReaderProblems } from "../../test/a11y";

describe("CardButton", () => {
  it("is a button with its label that calls onPress", async () => {
    const onPress = jest.fn();
    await render(<CardButton label="Send" primary onPress={onPress} />);
    const btn = screen.getByRole("button", { name: "Send" });
    expect(btn.props.accessibilityState).toEqual({ disabled: false, busy: false });
    await fireEvent.press(btn);
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("reads as disabled and ignores presses when disabled", async () => {
    const onPress = jest.fn();
    await render(<CardButton label="Send" disabled onPress={onPress} />);
    const btn = screen.getByRole("button", { name: "Send" });
    expect(btn.props.accessibilityState).toEqual({ disabled: true, busy: false });
    await fireEvent.press(btn);
    expect(onPress).not.toHaveBeenCalled();
  });
  it("shows a spinner instead of the label while busy, and is disabled", async () => {
    const onPress = jest.fn();
    await render(<CardButton testID="b" label="Send" busy onPress={onPress} />);
    expect(screen.queryByText("Send")).toBeNull();
    const btn = screen.getByTestId("b");
    expect(btn.props.accessibilityState).toEqual({ disabled: true, busy: true });
    await fireEvent.press(btn);
    expect(onPress).not.toHaveBeenCalled();
  });
});
