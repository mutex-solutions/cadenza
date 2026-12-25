import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { ScreenProblem } from "./ScreenProblem";

describe("ScreenProblem", () => {
  it("says the screen could not be shown and offers to try again", async () => {
    const onRetry = jest.fn();
    await render(<ScreenProblem onRetry={onRetry} />);
    expect(screen.getByRole("header", { name: "Something went wrong" })).toBeTruthy();
    expect(screen.getByText("Cadenza couldn't show this screen.")).toBeTruthy();

    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("offers Back only where there is a screen to go back to", async () => {
    const onBack = jest.fn();
    const { rerender } = await render(<ScreenProblem onRetry={jest.fn()} onBack={onBack} />);
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(onBack).toHaveBeenCalledTimes(1);
    await rerender(<ScreenProblem onRetry={jest.fn()} />);
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  });
});
