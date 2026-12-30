import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useStill } from "./still.ts";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

function List({ rows }: { rows: string }) {
  return (
    <main>
      <button type="button">Show</button>
      <a className="row" href="#row">
        {useStill(rows)}
      </a>
    </main>
  );
}

/** The list with "old", and what gives it "new" while `on` is pressed. */
function pressed(on: () => Element) {
  const { rerender } = render(<List rows="old" />);
  fireEvent.pointerDown(on());
  rerender(<List rows="new" />);
  return () => screen.getByRole("link").textContent;
}
const link = () => screen.getByRole("link");
const pass = (ms: number) => act(() => vi.advanceTimersByTime(ms));

it("keeps a pressed list as it was until the click is over", () => {
  const shown = pressed(link);
  expect(shown()).toBe("old");
  fireEvent.pointerUp(link());
  expect(shown()).toBe("old");
  fireEvent.click(link());
  expect(shown()).toBe("old");
  pass(0);
  expect(shown()).toBe("new");
});

it("goes on when a press ends without a click", () => {
  const shown = pressed(link);
  fireEvent.pointerUp(document.body);
  pass(300);
  expect(shown()).toBe("new");
});

it.each(["pointercancel", "contextmenu", "dragstart"])("goes on after %s", (end) => {
  const shown = pressed(link);
  fireEvent(window, new Event(end));
  pass(0);
  expect(shown()).toBe("new");
});

it("doesn't wait for a press beside links and buttons, as on a scroll bar", () => {
  expect(pressed(() => screen.getByRole("main"))()).toBe("new");
});

it("lets Show draw the new rows at once so it can focus the first arrival", () => {
  expect(pressed(() => screen.getByRole("button"))()).toBe("new");
});
