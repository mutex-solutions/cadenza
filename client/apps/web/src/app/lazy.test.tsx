import { Suspense } from "react";
import { render, screen } from "@testing-library/react";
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
  expect(screen.getByText("Part of Cadenza needs a reload. Copy words you haven't saved first.")).toBeTruthy();
  expect(error).toHaveBeenCalledExactlyOnceWith(bug);
  expect(load).toHaveBeenCalledTimes(1);
  error.mockRestore();
});
