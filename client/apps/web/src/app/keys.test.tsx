import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useLayoutEffect } from "react";
import { Dialog } from "@cadenza/ui-web";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forgetKeys, KeyProvider, loadKeys, useKeys, useLateKeys } from "./keys.tsx";
import { singleKeysPref } from "./prefs.ts";

afterEach(async () => {
  singleKeysPref.set(true);
  await loadKeys();
});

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

  it("takes a key as soon as the screen is on the page, before it is painted", () => {
    const approve = vi.fn();
    function Page() {
      useLayoutEffect(() => void press({}), []);
      return (
        <KeyProvider>
          <Demo onApprove={approve} />
        </KeyProvider>
      );
    }
    render(<Page />);
    expect(approve).toHaveBeenCalledTimes(1);
  });

  it("leaves the arrows to a group of radio buttons", () => {
    const next = vi.fn();
    function List() {
      useKeys({ "list-next": next });
      return <input type="radio" aria-label="Own work" />;
    }
    render(
      <KeyProvider>
        <List />
      </KeyProvider>,
    );
    expect(fireEvent.keyDown(screen.getByRole("radio"), { key: "ArrowDown" })).toBe(true);
    expect(next).not.toHaveBeenCalled();
    fireEvent.keyDown(document.body, { key: "ArrowDown" });
    expect(next).toHaveBeenCalledTimes(1);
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

  it("runs a key pressed before the key list has loaded as soon as it has, in the order pressed", async () => {
    forgetKeys();
    const ran: string[] = [];
    function Both() {
      useKeys({ comment: () => void ran.push("comment"), versions: () => void ran.push("versions") });
      return null;
    }
    const shown = render(
      <KeyProvider>
        <Both />
      </KeyProvider>,
    );
    press({ key: "v" });
    press({ key: "c" });
    expect(ran).toEqual([]);
    await waitFor(() => expect(ran).toEqual(["versions", "comment"]));
    press({ key: "c" });
    expect(ran).toEqual(["versions", "comment", "comment"]);
    shown.unmount();
  });

  it("gives keys that need what loads later their handlers once it has loaded", async () => {
    forgetKeys();
    const made = vi.fn();
    const comment = vi.fn();
    function Late({ n }: { n: number }) {
      useLateKeys((late) => {
        made(typeof late.shellKeys);
        return { comment: () => comment(n) };
      });
      return null;
    }
    const shown = render(
      <KeyProvider>
        <Late n={1} />
      </KeyProvider>,
    );
    expect(made).not.toHaveBeenCalled();
    press({ key: "c" });
    await waitFor(() => expect(comment).toHaveBeenCalledWith(1));
    expect(made).toHaveBeenCalledWith("function");
    shown.rerender(
      <KeyProvider>
        <Late n={2} />
      </KeyProvider>,
    );
    press({ key: "c" });
    expect(comment).toHaveBeenLastCalledWith(2);
    shown.unmount();
    press({ key: "c" });
    expect(comment).toHaveBeenCalledTimes(2);
  });

  it("runs nothing for a screen that went away before the key list loaded", async () => {
    forgetKeys();
    const comment = vi.fn();
    function Page() {
      useKeys({ comment });
      return null;
    }
    const shown = render(
      <KeyProvider>
        <Page />
      </KeyProvider>,
    );
    press({ key: "c" });
    shown.unmount();
    await loadKeys();
    await Promise.resolve();
    expect(comment).not.toHaveBeenCalled();
  });
});

it("does not replay a field event while loading shortcuts", async () => {
  forgetKeys();
  const ran = vi.fn();
  function Page() {
    useKeys({ comment: ran });
    return null;
  }
  const shown = render(
    <KeyProvider>
      <Page />
      <input aria-label="Name" />
    </KeyProvider>,
  );
  const e = new KeyboardEvent("keydown", { key: "c", bubbles: true });
  fireEvent(screen.getByLabelText("Name"), e);
  const stamp = vi.spyOn(e, "timeStamp", "get");
  press({ key: "c" });
  await waitFor(() => expect(ran).toHaveBeenCalledOnce());
  expect(stamp).not.toHaveBeenCalled();
  shown.unmount();
});
