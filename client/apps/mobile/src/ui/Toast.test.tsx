import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../test/safeArea";
import { Toast } from "./Toast";
import { screenReaderProblems } from "../test/a11y";

describe("Toast", () => {
  it("is a polite alert with its text and no Undo by default", async () => {
    await render(<Toast text="Copied" />, { wrapper: SafeArea });
    const toast = screen.getByTestId("toast");
    expect(screen.getByRole("alert", { name: "Copied" })).toBeTruthy();
    expect(toast.props.accessibilityLiveRegion).toBe("polite");
    expect(screen.getByText("Copied")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows Undo when the action can be undone", async () => {
    const onUndo = jest.fn();
    await render(<Toast text="Unstarred" onUndo={onUndo} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("button", { name: "Undo" }));
    expect(onUndo).toHaveBeenCalledTimes(1);
  });
});
