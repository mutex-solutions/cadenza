import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import * as ReactNative from "react-native";
import { StyleSheet } from "react-native";
import { SwatchPicker } from "./SwatchPicker";
import { screenReaderProblems } from "../test/a11y";

const OPTIONS = [
  { id: "a", name: "Solarized", colors: ["#fff", "#000"] },
  { id: "b", name: "Tokyo Night", colors: ["#111", "#eee"] },
] as const;

describe("SwatchPicker", () => {
  it("makes its tiles wider with large text, so a name isn't broken inside a word", async () => {
    const size = jest.spyOn(ReactNative, "useWindowDimensions").mockReturnValue({ width: 360, height: 800, scale: 3, fontScale: 2 });
    await render(<SwatchPicker label="Style" testID="style" options={OPTIONS} value="a" onChange={() => undefined} />);
    expect(StyleSheet.flatten(screen.getByTestId("style-a").props.style).flexBasis).toBe(208);
    size.mockRestore();
  });
  it("names each tile, says which is chosen and picks another, with names that wrap in large text", async () => {
    const onChange = jest.fn();
    await render(<SwatchPicker label="Colours" options={OPTIONS} value="a" onChange={onChange} />);
    expect(screen.getByRole("button", { name: "Solarized", selected: true })).toBeTruthy();
    expect(screen.getByText("Tokyo Night").props.numberOfLines).toBeUndefined();
    await fireEvent.press(screen.getByRole("button", { name: "Tokyo Night", selected: false }));
    expect(onChange).toHaveBeenCalledWith("b");
    expect(screenReaderProblems()).toEqual([]);
  });
});
