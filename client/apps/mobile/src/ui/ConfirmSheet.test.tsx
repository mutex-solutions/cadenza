import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { SafeArea } from "../test/safeArea";
import { ConfirmSheet } from "./ConfirmSheet";
import { screenReaderProblems } from "../test/a11y";

describe("ConfirmSheet", () => {
  it("wraps its buttons under each other when large text leaves no room beside", async () => {
    const none = () => undefined;
    await render(
      <ConfirmSheet visible title="Remove?" message="" confirmLabel="Remove" cancelLabel="Keep it" onConfirm={none} onCancel={none} />,
      {
        wrapper: SafeArea,
      },
    );
    expect(StyleSheet.flatten(screen.getByTestId("confirm-buttons").props.style).flexWrap).toBe("wrap");
  });
  it("shows the question, what changes and Keep it / Remove, calling each action", async () => {
    const onConfirm = jest.fn();
    const onCancel = jest.fn();
    await render(
      <ConfirmSheet
        visible
        title="Remove Home from this phone?"
        message="Nothing on Home changes."
        confirmLabel="Remove"
        cancelLabel="Keep it"
        danger
        onConfirm={onConfirm}
        onCancel={onCancel}
      />,
      { wrapper: SafeArea },
    );
    expect(screen.getByRole("header", { name: "Remove Home from this phone?" })).toBeTruthy();
    expect(screen.getByText("Nothing on Home changes.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(onCancel).toHaveBeenCalledTimes(1);
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("shows an action error inside the sheet", async () => {
    await render(
      <ConfirmSheet
        visible
        title="Remove Home from this phone?"
        message="Nothing on Home changes."
        confirmLabel="Remove"
        cancelLabel="Keep it"
        error="Storage is locked"
        onConfirm={() => undefined}
        onCancel={() => undefined}
      />,
      { wrapper: SafeArea },
    );
    expect(screen.getByText("Storage is locked")).toBeTruthy();
  });

  it("renders nothing when hidden", async () => {
    await render(
      <ConfirmSheet
        visible={false}
        title="Remove?"
        message="Nothing changes."
        confirmLabel="Remove"
        cancelLabel="Keep it"
        onConfirm={() => undefined}
        onCancel={() => undefined}
      />,
      { wrapper: SafeArea },
    );
    expect(screen.queryByText("Nothing changes.")).toBeNull();
  });
});
