import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { Notice } from "./Notice.tsx";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

it("goes after 5 seconds, but waits for someone who is on its Undo", () => {
  const done = vi.fn();
  render(<Notice message={{ text: "Saved", undo: () => undefined }} onDone={done} />);
  screen.getByRole("button", { name: "Undo" }).focus();
  act(() => void vi.advanceTimersByTime(12_000));
  expect(done).not.toHaveBeenCalled();
  screen.getByRole("button", { name: "Undo" }).blur();
  act(() => void vi.advanceTimersByTime(5_000));
  expect(done).toHaveBeenCalled();
});
