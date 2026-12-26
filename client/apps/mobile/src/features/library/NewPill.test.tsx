import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Dimensions } from "react-native";
import { NewPill } from "./NewPill";

describe("NewPill", () => {
  it("says how many wait, and shows them on tap", async () => {
    const onPress = jest.fn();
    await render(<NewPill count={3} onPress={onPress} />);
    expect(screen.getByText("3 new · Show")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "3 new artifacts. Show them." }));
    expect(onPress).toHaveBeenCalledTimes(1);
  });
  it("is not there while nothing waits", async () => {
    await render(<NewPill count={0} onPress={jest.fn()} />);
    expect(screen.queryByTestId("new-pill")).toBeNull();
  });
  it("stands beside the title, and at the bottom when the text is too large for both", async () => {
    const before = Dimensions.get("window");
    const text = (fontScale: number) => Dimensions.set({ window: { ...before, width: 412, fontScale } });
    text(1);
    const { unmount } = await render(<NewPill count={3} onPress={jest.fn()} />);
    expect(screen.getByTestId("new-pill")).toHaveStyle({ right: 16, top: 2 });
    await unmount();
    text(2);
    await render(<NewPill count={3} onPress={jest.fn()} above={90} />);
    expect(screen.getByTestId("new-pill")).toHaveStyle({ right: 16, bottom: 106 });
    expect(screen.getByTestId("new-pill")).not.toHaveStyle({ top: 2 });
    Dimensions.set({ window: before });
  });
  it("grows with large text", async () => {
    await render(<NewPill count={3} onPress={jest.fn()} />);
    expect(screen.getByTestId("new-pill")).toHaveStyle({ minHeight: 44 });
    expect(screen.getByTestId("new-pill")).not.toHaveStyle({ height: 44 });
  });
});
