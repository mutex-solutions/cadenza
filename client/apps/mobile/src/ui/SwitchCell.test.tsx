import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../test/a11y";
import { SwitchCell } from "./SwitchCell";

describe("SwitchCell", () => {
  it("is one switch, read with its label, line and state, and flips from its words", async () => {
    const onChange = jest.fn();
    await render(<SwitchCell title="This phone" label="Notifications on this phone" sub="Off" value={false} onChange={onChange} />);
    const sw = screen.getByRole("switch", { name: "Notifications on this phone, Off" });
    expect(sw.props.accessibilityState).toEqual({ checked: false, disabled: false });
    await fireEvent.press(screen.getByText("This phone"));
    expect(onChange).toHaveBeenLastCalledWith(true);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("turns off when on", async () => {
    const onChange = jest.fn();
    await render(<SwitchCell title="Private titles" value onChange={onChange} />);
    await fireEvent.press(screen.getByRole("switch", { name: "Private titles" }));
    expect(onChange).toHaveBeenCalledWith(false);
  });
  it("does nothing when disabled, and keeps its words readable", async () => {
    const onChange = jest.fn();
    await render(<SwitchCell title="Quiet hours" value disabled onChange={onChange} />);
    await fireEvent.press(screen.getByText("Quiet hours"));
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole("switch")).toHaveStyle({ opacity: 1 });
  });
});
