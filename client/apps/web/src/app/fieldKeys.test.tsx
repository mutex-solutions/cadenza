/** A field that hasn't appeared owns text, not actions. */
import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { cancelField, waitForField } from "./fieldKeys.ts";
import { KeyProvider, useAwaitedKeys, useKeys } from "./keys.tsx";
import { navigate } from "./router.tsx";
import { needsReload } from "./staleChunks.ts";

afterEach(cancelField);

function press(key: string, init: KeyboardEventInit = {}) {
  return fireEvent.keyDown(document.activeElement ?? document.body, { key, ...init });
}

it("only finished characters reach the selection, once, without waking shortcuts", async () => {
  const action = vi.fn();
  const input = vi.fn();
  function Page() {
    useKeys({ approve: action, queue: action, "send-note": action, commands: action });
    return <input className="dest" defaultValue="a sample" onInput={input} onFocus={(e) => e.currentTarget.setSelectionRange(2, 8)} />;
  }
  render(
    <KeyProvider>
      <Page />
    </KeyProvider>,
  );
  waitForField(".dest", vi.fn());
  press("a", { isComposing: true });
  press("Escape", { isComposing: true });
  press(";", { ctrlKey: true });
  press("Enter", { metaKey: true });
  press("v", { altKey: true });
  press("Q", { shiftKey: true });
  press("a");
  press("q");
  const field = screen.getByRole<HTMLInputElement>("textbox");
  await act(async () => field.focus());
  expect(field.value).toBe("a Qaq");
  field.blur();
  await act(async () => field.focus());
  expect(input).toHaveBeenCalledTimes(1);
  expect(action).not.toHaveBeenCalled();
});

it.each(["Escape", "focus", "navigation", "failure"])("%s discards an awaited Comment and releases page keys", async (why) => {
  const comment = vi.fn();
  const star = vi.fn();
  function Page({ waiting }: { waiting: boolean }) {
    useKeys(waiting ? { star } : { star, comment });
    useAwaitedKeys(waiting ? ["comment"] : undefined);
    return <button>Other</button>;
  }
  const page = (waiting: boolean) => (
    <KeyProvider>
      <Page waiting={waiting} />
    </KeyProvider>
  );
  const view = render(page(true));
  press("c");
  press("s");
  expect(star).not.toHaveBeenCalled();
  if (why === "Escape") press("Escape");
  if (why === "focus") screen.getByRole("button").focus();
  if (why === "navigation") navigate("/elsewhere");
  if (why === "failure") void needsReload();
  await act(async () => view.rerender(page(false)));
  expect(comment).not.toHaveBeenCalled();
  press("s");
  expect(star).toHaveBeenCalledTimes(1);
});
