import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeAll, expect, it, onTestFinished, vi } from "vitest";
import { countDrafts } from "../../app/drafts.ts";
import { libItem, libPage, makeServices } from "../../app/test/helpers.tsx";
import { renderCounts } from "../../app/test/renderCounts.tsx";
import { groupByPref } from "../../app/prefs.ts";
import { loadLate } from "./lazy.tsx";
import { Sidebar } from "./Sidebar.tsx";

beforeAll(async () => void (await loadLate()));
afterEach(() => vi.useRealTimers());
const row = (id: string) => document.querySelector<HTMLElement>(`[data-row="${id}"]`)!;

it.each(["client", "date"] as const)(
  "a row pressed as the search answers stays the same link until the click and after it (%s)",
  async (by) => {
    groupByPref.set(by);
    onTestFinished(() => groupByPref.set("date"));
    vi.useFakeTimers({ now: new Date(2026, 5, 15, 12) });
    const items = [libItem("a"), libItem("b")];
    const made = makeServices({ "GET /api/v1/library": ({ url }) => (url.includes("q=") ? libPage([items[0]!]) : libPage(items)) });
    await made.services.library.reload();
    renderCounts(<Sidebar />, made);
    await act(async () => {});
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "a" } });
    const line = document.querySelector(".lt-sub")!;
    expect(line.textContent).toBe("Clear");
    const pressed = row("a");
    fireEvent.pointerDown(pressed);
    fireEvent.mouseDown(pressed);
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(pressed.isConnected).toBe(true);
    expect.soft(line.textContent).toBe("Clear");
    fireEvent.pointerUp(pressed);
    fireEvent.click(pressed);
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(line.textContent).toBe("1 of 1 match “a”Clear");
    expect(row("b")).toBeNull();
    expect(row("a")).toBeTruthy();
    expect(pressed.isConnected).toBe(true);
  },
);

it("holds the count when matching drafts arrive separately during a press", async () => {
  vi.useFakeTimers();
  const made = makeServices({ "GET /api/v1/library": () => libPage([libItem("a")]) });
  await made.services.library.reload();
  renderCounts(<Sidebar />, made);
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "a" } });
  await act(() => vi.advanceTimersByTimeAsync(1000));
  const line = document.querySelector(".lt-sub .cnt")!;
  expect(line.textContent).toBe("1 of 1 match “a”");
  fireEvent.pointerDown(row("a"));
  act(() => countDrafts(made.services.client, { all: 1, q: "a", found: 1 }));
  expect.soft(line.textContent).toBe("1 of 1 match “a”");
  fireEvent.pointerCancel(row("a"));
  await act(() => vi.advanceTimersByTimeAsync(0));
  expect(line.textContent).toBe("2 of 2 match “a”");
});
