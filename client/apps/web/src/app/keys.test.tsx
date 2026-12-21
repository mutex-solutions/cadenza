import { fireEvent, render, screen } from "@testing-library/react";
import { Dialog } from "@cadenza/ui-web";
import { afterEach, describe, expect, it, vi } from "vitest";
import { KeyProvider, useKeys } from "./keys.tsx";
import { singleKeysPref } from "./prefs.ts";

afterEach(() => singleKeysPref.set(true));

function Demo({ onApprove }: { onApprove: () => void }) {
  useKeys({ approve: onApprove });
  return <button>Approve</button>;
}

function press(init: KeyboardEventInit, before?: (e: KeyboardEvent) => void) {
  const e = new KeyboardEvent("keydown", { key: "a", bubbles: true, cancelable: true, ...init });
  before?.(e);
  document.body.dispatchEvent(e);
  return e;
}

describe("the app key registry", () => {
  it("runs a single-key shortcut and marks the event handled", () => {
    const approve = vi.fn();
    render(
      <KeyProvider>
        <Demo onApprove={approve} />
      </KeyProvider>,
    );
    const e = press({});
    expect(approve).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);
  });

  it("ignores keys the setting turns off, already-handled keys, and composition", () => {
    const approve = vi.fn();
    render(
      <KeyProvider>
        <Demo onApprove={approve} />
      </KeyProvider>,
    );
    singleKeysPref.set(false);
    press({});
    singleKeysPref.set(true);
    press({}, (e) => e.preventDefault());
    press({ isComposing: true });
    expect(approve).not.toHaveBeenCalled();
  });

  it("waits while a native dialog is open, so Escape closes it instead of navigating", () => {
    const back = vi.fn();
    function Back() {
      useKeys({ back });
      return null;
    }
    render(
      <KeyProvider>
        <Back />
        <dialog open>
          <button type="button">Close</button>
        </dialog>
      </KeyProvider>,
    );
    const close = screen.getByRole("button", { name: "Close" });
    close.focus();
    fireEvent.keyDown(close, { key: "Escape" });
    expect(back).not.toHaveBeenCalled();
  });

  it("leaves Escape to an open dialog when a click inside it dropped focus to the page", () => {
    const back = vi.fn();
    const close = vi.fn();
    function Back() {
      useKeys({ back });
      return null;
    }
    render(
      <KeyProvider>
        <Back />
        <Dialog title="Share" onClose={close}>
          <button type="button">Cancel</button>
        </Dialog>
      </KeyProvider>,
    );
    (document.activeElement as HTMLElement).blur();
    expect(document.activeElement).toBe(document.body);
    press({ key: "Escape" });
    expect(back).not.toHaveBeenCalled();
    expect(close).toHaveBeenCalledTimes(1);
  });
});
