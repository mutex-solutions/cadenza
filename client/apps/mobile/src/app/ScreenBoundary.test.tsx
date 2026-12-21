import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Text } from "../ui/Text";
import { ScreenBoundary } from "./ScreenBoundary";

const broken = { now: true };

function Flaky() {
  if (broken.now) throw new Error("no name on the shared file");
  return <Text>Library</Text>;
}

afterEach(() => {
  broken.now = true;
  jest.restoreAllMocks();
});

describe("ScreenBoundary", () => {
  it("shows what happened and a way back instead of an empty screen", async () => {
    jest.spyOn(console, "error").mockImplementation(() => undefined);
    const warn = jest.spyOn(console, "warn").mockImplementation(() => undefined);
    await render(
      <ScreenBoundary>
        <Flaky />
      </ScreenBoundary>,
    );
    expect(screen.getByText("Something went wrong")).toBeTruthy();
    expect(screen.queryByText("Library")).toBeNull();
    expect(warn).toHaveBeenCalledWith("A screen failed to draw", expect.any(Error));

    broken.now = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(screen.getByText("Library")).toBeTruthy();
    expect(screen.queryByText("Something went wrong")).toBeNull();
  });

  it("stays out of the way when nothing fails", async () => {
    broken.now = false;
    await render(
      <ScreenBoundary>
        <Flaky />
      </ScreenBoundary>,
    );
    expect(screen.getByText("Library")).toBeTruthy();
  });
});
