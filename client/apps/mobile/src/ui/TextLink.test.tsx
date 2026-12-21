import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { TextLink } from "./TextLink";
import { screenReaderProblems } from "../test/a11y";

describe("TextLink", () => {
  it("is a button with at least a 44 pt target", async () => {
    const onPress = jest.fn();
    await render(<TextLink label="Do it later" onPress={onPress} />);
    const link = screen.getByRole("button", { name: "Do it later" });
    const style = StyleSheet.flatten(typeof link.props.style === "function" ? link.props.style({ pressed: false }) : link.props.style);
    expect(style.minHeight).toBeGreaterThanOrEqual(44);
    await fireEvent.press(link);
    expect(onPress).toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
  });
});
