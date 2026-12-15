import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { ScreenBar } from "./ScreenBar";

describe("ScreenBar", () => {
  it("names the screen and goes back", async () => {
    const onBack = jest.fn();
    await render(<ScreenBar title="Settings" onBack={onBack} />);
    expect(screen.getByRole("header", { name: "Settings" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(onBack).toHaveBeenCalledTimes(1);
  });
});
