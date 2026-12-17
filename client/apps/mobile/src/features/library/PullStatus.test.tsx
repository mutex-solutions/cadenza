import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { PullStatus, UP_TO_DATE_MS } from "./PullStatus";

describe("PullStatus", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  it("shows nothing before a pull", async () => {
    await render(<PullStatus refreshing={false} />);
    expect(screen.queryByText("Checking…")).toBeNull();
    expect(screen.queryByText("Up to date")).toBeNull();
  });

  it("says Checking… during the check, then Up to date for a moment", async () => {
    await render(<PullStatus refreshing />);
    expect(screen.getByText("Checking…")).toBeTruthy();
    await screen.rerender(<PullStatus refreshing={false} />);
    expect(screen.getByText("Up to date")).toBeTruthy();
    await act(() => jest.advanceTimersByTime(UP_TO_DATE_MS));
    expect(screen.queryByText("Up to date")).toBeNull();
  });

  it("goes back to Checking… when pulled again before Up to date fades", async () => {
    await render(<PullStatus refreshing />);
    await screen.rerender(<PullStatus refreshing={false} />);
    await screen.rerender(<PullStatus refreshing />);
    expect(screen.getByText("Checking…")).toBeTruthy();
    expect(screen.queryByText("Up to date")).toBeNull();
  });
});
