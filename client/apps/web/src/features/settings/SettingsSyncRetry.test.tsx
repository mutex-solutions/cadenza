/** A failed first choice can finish on focus while the question is still open. */
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { SYNC_OFF } from "@cadenza/app-state";
import { forgetSync, setSyncChoice, startSettingsSync } from "../../app/settingsSync.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { currentLook, setLook } from "../../theme/look.ts";
import { SettingsSyncSection } from "./SettingsSyncSection.tsx";

let stop: () => void;
afterEach(() => {
  stop();
  forgetSync();
  setLook({ appearance: "auto" });
  vi.useRealTimers();
});

const toggle = () => screen.getByRole("switch", { name: "Sync this browser's settings" });
const click = (node: HTMLElement) =>
  act(async () => {
    fireEvent.click(node);
  });

async function retryOnFocus() {
  vi.useFakeTimers({ now: 10000 });
  setSyncChoice({ ...SYNC_OFF, categories: ["appearance"] });
  setLook({ appearance: "light" });
  const settings = { appearance: { v: "auto", t: 0 } };
  const retry = Promise.withResolvers<void>();
  const merge = vi
    .fn(async () => {
      await retry.promise;
      return { body: { settings } };
    })
    .mockRejectedValueOnce(new Error("offline"));
  const { services } = makeServices({
    "GET /api/v1/settings-sync/appearance": () => ({ body: { settings } }),
    "POST /api/v1/settings-sync/appearance": merge,
  });
  stop = startSettingsSync(services.client, services.sources);
  const say = vi.fn();
  renderWith(<SettingsSyncSection say={say} />, services);
  await click(toggle());
  await click(screen.getByText("Use synced settings"));
  expect(screen.getByRole("alert").textContent).toBeTruthy();
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
  });
  expect(merge).toHaveBeenCalledTimes(2);
  return { retry, merge, say };
}

it("dismisses the error and question when focus finishes the first choice", async () => {
  const { retry, merge, say } = await retryOnFocus();
  await act(async () => retry.resolve());
  expect(currentLook().appearance).toBe("auto");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(toggle().getAttribute("aria-checked")).toBe("true");
  expect(say).toHaveBeenCalledTimes(1);
  await act(async () => vi.advanceTimersByTimeAsync(1500));
  expect(merge).toHaveBeenCalledTimes(2);
});

it("Close cancels a pending retry and its reply cannot dismiss a new question", async () => {
  const { retry, say } = await retryOnFocus();
  await click(screen.getByRole("button", { name: "Close" }));
  expect(toggle().getAttribute("aria-checked")).toBe("false");
  await click(toggle());
  await act(async () => retry.resolve());
  expect(screen.getByRole("dialog", { name: "Which settings?" })).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(currentLook().appearance).toBe("light");
  expect(say).not.toHaveBeenCalled();
});
