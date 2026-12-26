import { render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { forgetKeys, KeyProvider, loadKeys, useKeys } from "./keys.tsx";

afterEach(async () => {
  vi.doUnmock("./lateKeys.ts");
  vi.doUnmock("./staleChunks.ts");
  await loadKeys();
});

/** Presses A, now or at a time counted from when the page loaded. */
function press(at?: number) {
  const e = new KeyboardEvent("keydown", { key: "a", bubbles: true, cancelable: true });
  if (at !== undefined) Object.defineProperty(e, "timeStamp", { value: at });
  document.body.dispatchEvent(e);
}

it("asks for the key list again on the next key when it could not load", async () => {
  forgetKeys();
  vi.doMock("./lateKeys.ts", () => {
    throw new Error("offline");
  });
  const approve = vi.fn();
  function Demo() {
    useKeys({ approve });
    return null;
  }
  render(
    <KeyProvider>
      <Demo />
    </KeyProvider>,
  );
  press();
  await expect(loadKeys()).rejects.toThrow();
  await Promise.resolve();
  expect(approve).not.toHaveBeenCalled();

  vi.doUnmock("./lateKeys.ts");
  press();
  await waitFor(() => expect(approve).toHaveBeenCalledTimes(1));
});

it("loads the key list by itself once the server is back, and runs no key pressed long before", async () => {
  let back = () => {};
  const answers = new Promise<void>((done) => (back = done));
  // The wait itself is staleChunks.ts's, with its own tests.
  const untilLoaded = vi.fn(<T,>(load: () => Promise<T>) => answers.then(load));
  // The setup has loaded keys.tsx with the real wait: only a new copy takes this one.
  vi.resetModules();
  vi.doMock("./staleChunks.ts", () => ({ untilLoaded }));
  const keys = await import("./keys.tsx");
  const { firstScreenShows } = await import("./firstScreen.ts");
  // Read from the disk now, so a busy machine can't make the new key old.
  await import("./lateKeys.ts");
  const ran: string[] = [];
  function Demo() {
    keys.useKeys({ approve: (e) => void ran.push(e.timeStamp < 0 ? "old" : "new") });
    return null;
  }
  render(
    <keys.KeyProvider>
      <Demo />
    </keys.KeyProvider>,
  );
  expect(untilLoaded).not.toHaveBeenCalled();
  firstScreenShows();
  await waitFor(() => expect(untilLoaded).toHaveBeenCalledExactlyOnceWith(keys.loadKeys));
  press(-60_000);
  press();
  expect(ran).toEqual([]);
  back();
  await waitFor(() => expect(ran).toEqual(["new"]));
});
