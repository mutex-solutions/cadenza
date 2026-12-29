import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { AppBar } from "./AppBar";

describe("AppBar", () => {
  it("grows with large text instead of cutting the name", async () => {
    await render(<AppBar onAdd={() => undefined} onMore={() => undefined} />);
    const bar = StyleSheet.flatten(screen.getByTestId("app-bar").props.style);
    expect([bar.height, bar.minHeight]).toEqual([undefined, 48]);
  });
  it("keeps More on the screen when the phone's text is at its largest", async () => {
    await render(<AppBar onAdd={() => undefined} onMore={() => undefined} onNote={() => undefined} />);
    expect(screen.getByText("Cadenza").props.maxFontSizeMultiplier).toBe(1.55);
  });
  it("shows Cadenza and opens add and the library menu", async () => {
    const onAdd = jest.fn();
    const onMore = jest.fn();
    await render(<AppBar onAdd={onAdd} onMore={onMore} />);
    expect(screen.getByRole("header")).toHaveTextContent(/Cadenza/);
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    expect(onAdd).toHaveBeenCalledTimes(1);
    expect(onMore).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "More" }));
    expect(onMore).toHaveBeenCalledTimes(1);
  });
});
