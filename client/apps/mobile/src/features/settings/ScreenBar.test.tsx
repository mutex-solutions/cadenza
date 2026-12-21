import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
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
  it("lets a long title shrink and wrap beside Back instead of pushing it off a narrow screen", async () => {
    const title = "Sign in to cadenza.mutex.solutions";
    await render(<ScreenBar title={title} onBack={() => undefined} />);
    const header = screen.getByRole("header", { name: title });
    expect(StyleSheet.flatten(header.props.style)).toMatchObject({ flexShrink: 1 });
    expect(header.props.numberOfLines).toBeUndefined();
    const back = screen.getByRole("button", { name: "Back" });
    const backStyle = StyleSheet.flatten(typeof back.props.style === "function" ? back.props.style({ pressed: false }) : back.props.style);
    expect(backStyle).toMatchObject({ flexShrink: 0 });
  });
});
