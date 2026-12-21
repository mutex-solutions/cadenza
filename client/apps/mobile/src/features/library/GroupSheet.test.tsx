import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { GroupSheet } from "./GroupSheet";
import { screenReaderProblems } from "../../test/a11y";

describe("GroupSheet", () => {
  it("lists the choices as radios with the current one checked", async () => {
    await render(<GroupSheet visible value="author" onPick={() => undefined} onClose={() => undefined} />, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Group by" })).toBeTruthy();
    const radios = screen.getAllByRole("radio");
    expect(radios).toHaveLength(3);
    expect(screen.getByRole("radio", { name: /^Author/ }).props.accessibilityState.checked).toBe(true);
    expect(screen.getByRole("radio", { name: /^Computer/ }).props.accessibilityState.checked).toBe(false);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("picks a choice and closes", async () => {
    const onPick = jest.fn();
    const onClose = jest.fn();
    await render(<GroupSheet visible value="machine" onPick={onPick} onClose={onClose} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("radio", { name: "None, One list, newest first" }));
    expect(onPick).toHaveBeenCalledWith("none");
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
