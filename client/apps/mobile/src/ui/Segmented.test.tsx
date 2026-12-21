import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Segmented } from "./Segmented";
import { screenReaderProblems } from "../test/a11y";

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
  it("calls onChange with the tab's value", async () => {
    const onChange = jest.fn();
    await render(<Segmented label="Appearance" options={OPTIONS} value="auto" onChange={onChange} />);
    await fireEvent.press(screen.getByRole("tab", { name: "Light" }));
    expect(onChange).toHaveBeenCalledWith("light");
  });
});
