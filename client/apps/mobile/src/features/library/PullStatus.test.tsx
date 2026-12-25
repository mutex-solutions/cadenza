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
    await render(<PullStatus refreshing={false} result="Up to date" />);
    expect(screen.queryByText("Checking…")).toBeNull();
    expect(screen.queryByText("Up to date")).toBeNull();
  });

  it("says Checking… during the check, then Up to date for a moment", async () => {
    await render(<PullStatus refreshing result="Up to date" />);
    expect(screen.getByText("Checking…")).toBeTruthy();
    await screen.rerender(<PullStatus refreshing={false} result="Up to date" />);
    expect(screen.getByText("Up to date")).toBeTruthy();
    await act(() => jest.advanceTimersByTime(UP_TO_DATE_MS));
    expect(screen.queryByText("Up to date")).toBeNull();
  });

  it("keeps how the pull ended when a filter then hides the source it missed", async () => {
    await render(<PullStatus refreshing result={null} />);
    await screen.rerender(<PullStatus refreshing={false} result="Can't reach Home." />);
    await screen.rerender(<PullStatus refreshing={false} result="Up to date" />);
    expect(screen.getByText("Can't reach Home.")).toBeTruthy();
    expect(screen.queryByText("Up to date")).toBeNull();
  });

  it("goes back to Checking… when pulled again before Up to date fades", async () => {
    await render(<PullStatus refreshing result="Up to date" />);
    await screen.rerender(<PullStatus refreshing={false} result="Up to date" />);
    await screen.rerender(<PullStatus refreshing result="Up to date" />);
    expect(screen.getByText("Checking…")).toBeTruthy();
    expect(screen.queryByText("Up to date")).toBeNull();
  });
});
