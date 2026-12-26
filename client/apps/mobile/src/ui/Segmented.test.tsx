import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { Segmented } from "./Segmented";
import { screenReaderProblems } from "../test/a11y";
import { colorsFor } from "../lib/palette";
import { AppearanceContext } from "../theme";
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
  it("stands three two by two with large text only when a word is too long for a third", async () => {
    const basis = async (labels: string[]) => {
      await render(<Segmented label="How" options={labels.map((l) => ({ value: l, label: l }))} value="" onChange={() => undefined} />);
      const found = StyleSheet.flatten(screen.getByRole("tab", { name: labels[2] }).props.style).flexBasis;
      await screen.unmount();
      return found;
    };
    const share = ["Share", "Send a copy", "Publish"];
    textAt(1);
    expect(await basis(share)).toBeUndefined();
    textAt(2);
    expect(await basis(share)).toBe("40%");
    expect(await basis(["Auto", "Light", "Dark"])).toBeUndefined();
  });
  it("rings the chosen one in the dark, where its fill is close to the track, and moves no label", async () => {
    const borders = async (mode: "light" | "dark") => {
      await render(
        <AppearanceContext.Provider value={mode}>
          <Segmented label="Appearance" options={OPTIONS} value="dark" onChange={() => undefined} />
        </AppearanceContext.Provider>,
      );
      const found = ["Dark", "Auto"].map((name) => {
        const { borderWidth, borderColor } = StyleSheet.flatten(screen.getByRole("tab", { name }).props.style);
        return [borderWidth, borderColor];
      });
      await screen.unmount();
      return found;
    };
    const none = [1, "transparent"];
    expect(await borders("light")).toEqual([none, none]);
    expect(await borders("dark")).toEqual([[1, colorsFor("dark", null).colors.edge], none]);
  });
  it("calls onChange with the tab's value", async () => {
    const onChange = jest.fn();
    await render(<Segmented label="Appearance" options={OPTIONS} value="auto" onChange={onChange} />);
    await fireEvent.press(screen.getByRole("tab", { name: "Light" }));
    expect(onChange).toHaveBeenCalledWith("light");
  });
});
