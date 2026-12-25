import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { IconButton } from "./IconButton";
import { screenReaderProblems } from "../test/a11y";

describe("IconButton", () => {
  it("is a button named by its label and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<IconButton icon="plus" label="Add" onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows a badge and says how many need you", async () => {
    await render(<IconButton icon="panel" label="Library" badge={2} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library, 2 need you" })).toBeTruthy();
    expect(screen.getByText("2")).toBeTruthy();
  });
  it("lets the badge and the button grow with large text", async () => {
    await render(<IconButton icon="panel" label="Library" badge={2} onPress={() => undefined} />);
    const badge = StyleSheet.flatten(screen.getByText("2").props.style);
    expect([badge.height, badge.lineHeight]).toEqual([undefined, undefined]);
    const button = StyleSheet.flatten(screen.getByRole("button").props.style);
    expect([button.height, button.minHeight]).toEqual([undefined, 44]);
  });
  it("uses the singular for one", async () => {
    await render(<IconButton icon="panel" label="Library" badge={1} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library, 1 needs you" })).toBeTruthy();
  });
  it("shows no badge for zero", async () => {
    await render(<IconButton icon="panel" label="Library" badge={0} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library" })).toBeTruthy();
    expect(screen.queryByText("0")).toBeNull();
  });
});
