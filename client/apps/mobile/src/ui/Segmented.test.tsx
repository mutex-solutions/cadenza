import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { Segmented } from "./Segmented";
import { screenReaderProblems } from "../test/a11y";
import { textAt } from "../test/textSize";

const OPTIONS = [
  { value: "auto", label: "Auto" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
] as const;

describe("Segmented", () => {
  it("is a tab list whose chosen tab reads selected", async () => {
    await render(<Segmented label="Appearance" options={OPTIONS} value="dark" onChange={() => undefined} />);
    expect(screen.getByLabelText("Appearance").props.accessibilityRole).toBe("tablist");
    expect(screen.getByRole("tab", { name: "Dark" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByRole("tab", { name: "Auto" }).props.accessibilityState).toEqual({ selected: false });
    expect(screenReaderProblems()).toEqual([]);
  });
  it("grows with large text and wraps a label instead of cutting it", async () => {
    for (const size of ["default", "round"] as const) {
      await render(<Segmented label="Appearance" size={size} options={OPTIONS} value="dark" onChange={() => undefined} />);
      const tab = StyleSheet.flatten(screen.getByRole("tab", { name: "Dark" }).props.style);
      expect(tab.height).toBeUndefined();
      expect(tab.minHeight).toBeGreaterThanOrEqual(30);
    }
    await render(<Segmented label="Appearance" options={OPTIONS} value="dark" onChange={() => undefined} />);
    expect(screen.getByText("Dark").props.numberOfLines).toBeUndefined();
  });
  it("stands four two by two with large text, so that no word breaks, and gives a finger 44", async () => {
    const four = ["1 day", "7 days", "30 days", "Never"].map((label) => ({ value: label, label }));
    const style = () => StyleSheet.flatten(screen.getByRole("tab", { name: "Never" }).props.style);
    textAt(1);
    await render(<Segmented label="End" options={four} value="Never" onChange={() => undefined} testID="end" />);
    expect(style().flexBasis).toBeUndefined();
    const track = StyleSheet.flatten(screen.getByTestId("end").props.style);
    expect(Number(style().minHeight) + 2 * Number(track.padding)).toBeGreaterThanOrEqual(44);
    await screen.unmount();
    textAt(2);
    await render(<Segmented label="End" options={four} value="Never" onChange={() => undefined} testID="end" />);
    expect(style().flexBasis).toBe("40%");
    expect(StyleSheet.flatten(screen.getByTestId("end").props.style).flexWrap).toBe("wrap");
  });
  it("calls onChange with the tab's value", async () => {
    const onChange = jest.fn();
    await render(<Segmented label="Appearance" options={OPTIONS} value="auto" onChange={onChange} />);
    await fireEvent.press(screen.getByRole("tab", { name: "Light" }));
    expect(onChange).toHaveBeenCalledWith("light");
  });
});
