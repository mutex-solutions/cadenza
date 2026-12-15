import { describe, expect, it, jest } from "@jest/globals";
import { Text } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Button, Field, Header, Message } from "./ui";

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

describe("Field", () => {
  it("labels its input and passes text changes through", async () => {
    const onChangeText = jest.fn();
    await render(<Field label="Server" value="" onChangeText={onChangeText} />);
    expect(screen.getByText("Server")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Server"), "https://x.test");
    expect(onChangeText).toHaveBeenCalledWith("https://x.test");
  });
});

describe("Message", () => {
  it("is announced politely", async () => {
    await render(<Message kind="error">Wrong code</Message>);
    expect(screen.getByText("Wrong code").props.accessibilityLiveRegion).toBe("polite");
  });
});

describe("Header", () => {
  it("shows its title as a header between the sides", async () => {
    await render(<Header title="Settings" left={<Text>Back</Text>} right={<Text>Done</Text>} />);
    expect(screen.getByRole("header", { name: "Settings" })).toBeTruthy();
    expect(screen.getByText("Back")).toBeTruthy();
    expect(screen.getByText("Done")).toBeTruthy();
  });
});
