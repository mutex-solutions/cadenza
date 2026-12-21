import { render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { forgetKeys, KeyProvider, loadKeys, useKeys } from "./keys.tsx";

afterEach(async () => {
  vi.doUnmock("./lateKeys.ts");
  await loadKeys();
});

const press = () => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true, cancelable: true }));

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
