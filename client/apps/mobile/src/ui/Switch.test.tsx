import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Switch } from "./Switch";
import { screenReaderProblems } from "../test/a11y";

describe("Switch", () => {
  it("is a switch read with its label and state, and flips on press", async () => {
    const onChange = jest.fn();
    await render(<Switch label="Quiet hours" value={false} onChange={onChange} />);
    const sw = screen.getByRole("switch", { name: "Quiet hours" });
    expect(sw.props.accessibilityState).toEqual({ checked: false, disabled: false });
    await fireEvent.press(sw);
    expect(onChange).toHaveBeenCalledWith(true);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("turns off when on", async () => {
    const onChange = jest.fn();
    await render(<Switch label="Private titles" value onChange={onChange} />);
    await fireEvent.press(screen.getByRole("switch", { name: "Private titles" }));
    expect(onChange).toHaveBeenCalledWith(false);
  });
  it("does nothing when disabled", async () => {
    const onChange = jest.fn();
    await render(<Switch label="Quiet hours" value disabled onChange={onChange} />);
    await fireEvent.press(screen.getByRole("switch", { name: "Quiet hours" }));
    expect(onChange).not.toHaveBeenCalled();
  });
});
