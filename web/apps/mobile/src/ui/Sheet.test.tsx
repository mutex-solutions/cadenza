import { describe, expect, it, jest } from "@jest/globals";
import { Text } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../test/safeArea";
import { Sheet } from "./Sheet";

describe("Sheet", () => {
  it("shows its title as a header and its children when visible", async () => {
    await render(
      <Sheet visible title="Filter" onClose={() => undefined} testID="sheet">
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    expect(screen.getByRole("header", { name: "Filter" })).toBeTruthy();
    expect(screen.getByText("Body")).toBeTruthy();
    expect(screen.getByTestId("sheet").props.accessibilityViewIsModal).toBe(true);
  });
  it("renders nothing when hidden", async () => {
    await render(
      <Sheet visible={false} title="Filter" onClose={() => undefined}>
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    expect(screen.queryByText("Body")).toBeNull();
  });
  it("closes when the scrim is pressed (the scrim sits outside the modal view, so screen readers skip it)", async () => {
    const onClose = jest.fn();
    await render(
      <Sheet visible title="Filter" onClose={onClose}>
        <Text>Body</Text>
      </Sheet>,
      { wrapper: SafeArea },
    );
    expect(screen.queryByRole("button", { name: "Close" })).toBeNull();
    await fireEvent.press(screen.getByLabelText("Close", { includeHiddenElements: true }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
