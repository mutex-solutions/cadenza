import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { IconButton } from "./IconButton";

describe("IconButton", () => {
  it("is a button named by its label, showing the glyph, and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<IconButton glyph="+" label="Add" onPress={onPress} />);
    expect(screen.getByText("+")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    expect(onPress).toHaveBeenCalledTimes(1);
  });
  it("shows a badge and says how many need you", async () => {
    await render(<IconButton glyph="☰" label="Library" badge={2} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library, 2 need you" })).toBeTruthy();
    expect(screen.getByText("2")).toBeTruthy();
  });
  it("uses the singular for one", async () => {
    await render(<IconButton glyph="☰" label="Library" badge={1} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library, 1 needs you" })).toBeTruthy();
  });
  it("shows no badge for zero", async () => {
    await render(<IconButton glyph="☰" label="Library" badge={0} onPress={() => undefined} />);
    expect(screen.getByRole("button", { name: "Library" })).toBeTruthy();
    expect(screen.queryByText("0")).toBeNull();
  });
});
