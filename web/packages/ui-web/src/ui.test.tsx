import { act, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Dialog } from "./Dialog.tsx";
import { Menu, MenuItem } from "./Menu.tsx";
import { ToastView } from "./ToastView.tsx";
import { Toaster, TOAST_MS, TOAST_UNDO_MS } from "./toaster.ts";

function Demo({ onPick }: { onPick: (v: string) => void }) {
  return (
    <Menu label="More" button="⋯">
      {(close) => (
        <>
          <MenuItem hotkey="s" onSelect={() => (onPick("settings"), close())}>
            Settings
          </MenuItem>
          <MenuItem checked={true} hint="Each machine" onSelect={() => (onPick("machine"), close())}>
            Machine
          </MenuItem>
        </>
      )}
    </Menu>
  );
}

describe("Menu", () => {
  it("drops down under its button, moves with arrows, closes with Esc back to the button", () => {
    const pick = vi.fn();
    render(<Demo onPick={pick} />);
    const btn = screen.getByRole("button", { name: "More" });
    expect(btn.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(btn);
    expect(btn.getAttribute("aria-expanded")).toBe("true");
    const items = [...screen.getByRole("menu").querySelectorAll<HTMLElement>("[role^=menuitem]")];
    expect(document.activeElement).toBe(items[0]);
    fireEvent.keyDown(items[0]!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(items[1]);
    fireEvent.keyDown(items[1]!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(items[0]);
    expect(screen.getByRole("menuitemradio", { name: /Machine/ }).getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(items[0]!, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(btn);
    expect(pick).not.toHaveBeenCalled();
  });

  it("runs an item by its letter and closes", () => {
    const pick = vi.fn();
    render(<Demo onPick={pick} />);
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "s" });
    expect(pick).toHaveBeenCalledWith("settings");
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("closes on a click outside", () => {
    render(<Demo onPick={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.pointerDown(document.body);
    expect(screen.queryByRole("menu")).toBeNull();
  });
});

function DialogDemo() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button onClick={() => setOpen(true)}>Rename</button>
      {open && (
        <Dialog title="Rename" onClose={() => setOpen(false)}>
          <input aria-label="Name" />
          <button>Save</button>
        </Dialog>
      )}
    </>
  );
}

describe("Dialog", () => {
  it("is labelled, focuses the first field, keeps Tab inside and returns focus on Esc", () => {
    render(<DialogDemo />);
    const opener = screen.getByRole("button", { name: "Rename" });
    opener.focus();
    fireEvent.click(opener);
    const dlg = screen.getByRole("dialog", { name: "Rename" });
    expect(dlg.getAttribute("aria-modal")).toBe("true");
    expect(document.activeElement).toBe(screen.getByLabelText("Name"));
    const save = screen.getByRole("button", { name: "Save" });
    save.focus();
    fireEvent.keyDown(save, { key: "Tab" });
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Close" }));
    fireEvent.keyDown(dlg, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
  });
});

describe("Toaster", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("shows a message, longer with Undo, and runs Undo once", () => {
    const t = new Toaster();
    const undo = vi.fn();
    render(<ToastView toaster={t} />);
    act(() => t.show("Starred", undo));
    expect(screen.getByRole("status").textContent).toContain("Starred");
    act(() => vi.advanceTimersByTime(TOAST_MS + 10));
    expect(t.getState()).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(undo).toHaveBeenCalledTimes(1);
    expect(t.undo()).toBe(false);
    act(() => t.show("Copied"));
    act(() => vi.advanceTimersByTime(TOAST_MS + 10));
    expect(t.getState()).toBeNull();
  });

  it("waits while the pointer is on it", () => {
    const t = new Toaster();
    t.show("Renamed", () => {});
    t.hold(true);
    vi.advanceTimersByTime(TOAST_UNDO_MS * 2);
    expect(t.getState()?.text).toBe("Renamed");
    t.hold(false);
    vi.advanceTimersByTime(TOAST_UNDO_MS + 1);
    expect(t.getState()).toBeNull();
  });
});
