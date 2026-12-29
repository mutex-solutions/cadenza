import { Suspense } from "react";
import { act, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { lazy } from "./lazy.ts";
import { ServerAway } from "./ServerAway.tsx";

it("keeps the page and offers Reload when a dialog's file fails for a reason nobody knows", async () => {
  const bug = new Error("Engine 99 can't have this");
  const load = vi.fn(() => Promise.reject(bug));
  const Dialog = lazy(load);
  const error = vi.spyOn(console, "error").mockImplementation(() => undefined);
  render(
    <>
      <p>Library</p>
      <Suspense fallback={null}>
        <Dialog />
      </Suspense>
      <ServerAway />
    </>,
  );
  expect(await screen.findByRole("button", { name: "Reload" })).toBeTruthy();
  expect(screen.getByText("Library")).toBeTruthy();
  // True on any screen: the message stays when the person moves on.
  expect(screen.getByText("Part of Cadenza needs a reload. Copy any unsaved text first.")).toBeTruthy();
  expect(error).toHaveBeenCalledExactlyOnceWith(bug);
  expect(load).toHaveBeenCalledTimes(1);
  error.mockRestore();
});

it("stops asking when the last waiting screen goes away and checks again on return", async () => {
  vi.useFakeTimers();
  const probe = vi.fn().mockRejectedValue(new TypeError("offline"));
  vi.stubGlobal("fetch", probe);
  try {
    const Page = lazy(() => new Promise<never>(() => {}));
    const open = () =>
      render(
        <Suspense fallback={null}>
          <Page />
        </Suspense>,
      );
    const first = open();
    const second = open();
    await act(() => vi.advanceTimersByTimeAsync(2500));
    first.unmount();
    probe.mockClear();
    await act(() => vi.advanceTimersByTimeAsync(2000));
    expect(probe).toHaveBeenCalled();
    second.unmount();
    probe.mockClear();
    await act(() => vi.advanceTimersByTimeAsync(120_000));
    expect(probe).not.toHaveBeenCalled();
    const again = open();
    await act(() => vi.advanceTimersByTimeAsync(3000));
    expect(probe).toHaveBeenCalled();
    again.unmount();
  } finally {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  }
});
