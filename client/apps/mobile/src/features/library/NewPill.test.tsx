import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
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
  it("grows with large text", async () => {
    await render(<NewPill count={3} onPress={jest.fn()} />);
    expect(screen.getByTestId("new-pill")).toHaveStyle({ minHeight: 44 });
    expect(screen.getByTestId("new-pill")).not.toHaveStyle({ height: 44 });
  });
});
