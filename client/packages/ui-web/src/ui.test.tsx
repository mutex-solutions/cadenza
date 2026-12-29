import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { Profiler, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Confirm } from "./Confirm.tsx";
import { Dialog } from "./Dialog.tsx";
import { ErrorText } from "./ErrorText.tsx";
import { Menu, MenuItem } from "./Menu.tsx";
import { ToastView } from "./ToastView.tsx";
import { Toaster, TOAST_MS, TOAST_UNDO_MS } from "./toaster.ts";

/** The nth click of a row, as a browser sends it: `n` is 2 for the second click of a double click. */
function press(el: Element, n = 1) {
  fireEvent.pointerDown(el);
  if (el.isConnected) fireEvent.mouseDown(el, { detail: n });
  if (el.isConnected) fireEvent.click(el, { detail: n });
}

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
    // Without a chevron, focus is enough. An extra scroll can move the page behind the menu.
    const scroll = vi.spyOn(items[1]!, "scrollIntoView");
    fireEvent.keyDown(items[0]!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(items[1]);
    expect(scroll).not.toHaveBeenCalled();
    fireEvent.keyDown(items[1]!, { key: "ArrowDown" });
    expect(document.activeElement).toBe(items[0]);
    expect(screen.getByRole("menuitemradio", { name: /Machine/ }).getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(items[0]!, { key: "Escape" });
    expect(screen.queryByRole("menu")).toBeNull();
    expect(document.activeElement).toBe(btn);
    expect(pick).not.toHaveBeenCalled();
  });

  it("opens above its button near the window's lower edge, and scrolls when neither side has the room", () => {
    let button = { top: 700, bottom: 730 };
    const box = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      const r = this.getAttribute("role") === "menu" ? { top: 0, bottom: 300, height: 300 } : { ...button, height: 30 };
      return { left: 0, right: 100, width: 100, x: 0, y: 0, ...r } as DOMRect;
    });
    vi.stubGlobal("innerHeight", 768);
    try {
      render(<Demo onPick={() => {}} />);
      const btn = screen.getByRole("button", { name: "More" });
      const opened = () => {
        fireEvent.click(btn);
        const menu = screen.getByRole("menu");
        const seen = [menu.classList.contains("menu-up"), menu.style.maxHeight];
        fireEvent.keyDown(menu, { key: "Escape" });
        return seen;
      };
      expect(opened()).toEqual([true, ""]);
      button = { top: 100, bottom: 130 };
      expect(opened()).toEqual([false, ""]);
      vi.stubGlobal("innerHeight", 330);
      expect(opened()).toEqual([false, "188px"]);
    } finally {
      box.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  it("goes down to 16 px above the window's edge when it is long, and tells while there is more below", () => {
    let button = { top: 100, bottom: 130 };
    let end = 900;
    const box = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      const top = button.bottom + 4;
      const menu = { top, height: 900, bottom: top + (parseInt(this.style.maxHeight) || 900) };
      const r = this.getAttribute("role") === "menu" ? menu : this.tagName === "I" ? { top: end, bottom: end } : button;
      return { left: 0, right: 100, width: 100, x: 0, y: 0, ...r } as DOMRect;
    });
    vi.stubGlobal("innerHeight", 768);
    try {
      render(
        <Menu label="Filter" button="Filter" long>
          {() => <MenuItem onSelect={() => {}}>All</MenuItem>}
        </Menu>,
      );
      fireEvent.click(screen.getByRole("button", { name: "Filter" }));
      const menu = screen.getByRole("menu");
      expect(menu.style.maxHeight).toBe("618px");
      vi.stubGlobal("innerHeight", 600);
      fireEvent(window, new Event("resize"));
      expect(menu.style.maxHeight).toBe("450px");
      expect(menu.className).toContain("has-more");
      expect(menu.querySelector(".mi-more")?.getAttribute("aria-hidden")).toBe("true");
      end = 580;
      fireEvent.scroll(menu);
      expect(menu.className).not.toContain("has-more");
      // Hardly any room below: it opens above its button.
      button = { top: 520, bottom: 550 };
      fireEvent.keyDown(menu, { key: "Escape" });
      fireEvent.click(screen.getByRole("button", { name: "Filter" }));
      expect(screen.getByRole("menu").className).toContain("menu-up");
      expect(screen.getByRole("menu").style.maxHeight).toBe("504px");
    } finally {
      box.mockRestore();
      vi.unstubAllGlobals();
    }
  });

  it("has its chevron as soon as rows that come late make it too long, before anything is painted", async () => {
    // Every row is 100 px high, the menu at most 400.
    const box = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      const rows = 100 * document.querySelectorAll(".mi").length;
      const [top, bottom] = this.tagName === "I" ? [rows, rows] : [0, Math.min(rows, 400)];
      return { left: 0, right: 100, width: 100, x: 0, y: 0, top, bottom, height: bottom - top } as DOMRect;
    });
    let come: (rows: number) => void = () => {};
    function Rows() {
      const [n, setN] = useState(0);
      come = setN;
      return Array.from({ length: n }, (_, i) => (
        <MenuItem key={i} onSelect={() => {}}>
          Row
        </MenuItem>
      ));
    }
    try {
      render(
        <Menu label="Filter" button="Filter" long>
          {() => <Rows />}
        </Menu>,
      );
      fireEvent.click(screen.getByRole("button", { name: "Filter" }));
      const menu = screen.getByRole("menu");
      expect(menu.className).not.toContain("has-more");
      await act(async () => come(9));
      expect(menu.className).toContain("has-more");
      await act(async () => come(3));
      expect(menu.className).not.toContain("has-more");
    } finally {
      box.mockRestore();
    }
  });

  it("runs an item by its letter and closes", () => {
    const pick = vi.fn();
    render(<Demo onPick={pick} />);
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "s" });
    expect(pick).toHaveBeenCalledWith("settings");
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("tells a capital letter from a small one when both are items, and takes either when only one is", () => {
    const pick = vi.fn();
    render(
      <Menu label="More" button="⋯">
        {() => (
          <>
            <MenuItem hotkey="s" onSelect={() => pick("star")}>
              Star
            </MenuItem>
            <MenuItem hotkey="S" onSelect={() => pick("share")}>
              Share
            </MenuItem>
            <MenuItem hotkey="x" onSelect={() => pick("export")}>
              Export
            </MenuItem>
          </>
        )}
      </Menu>,
    );
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const menu = screen.getByRole("menu");
    fireEvent.keyDown(menu, { key: "S", shiftKey: true });
    fireEvent.keyDown(menu, { key: "s" });
    // Caps lock: X still finds x.
    fireEvent.keyDown(menu, { key: "X", shiftKey: true });
    expect(pick.mock.calls.map((c) => c[0])).toEqual(["share", "star", "export"]);
  });

  it("on a phone, puts the sheet on <body> so a blurred sticky header can't pin it off screen", () => {
    vi.stubGlobal("matchMedia", (q: string) => ({ matches: q === "(max-width: 40rem)", addEventListener() {}, removeEventListener() {} }));
    try {
      render(
        <header style={{ backdropFilter: "blur(8px)" }} data-testid="head">
          <Demo onPick={() => {}} />
        </header>,
      );
      fireEvent.click(screen.getByRole("button", { name: "More" }));
      const menu = screen.getByRole("menu");
      expect(screen.getByTestId("head").contains(menu)).toBe(false);
      expect(menu.parentElement).toBe(document.body);
      expect(document.activeElement).toBe(within(menu).getAllByRole("menuitem")[0]);
      fireEvent.keyDown(menu, { key: "Escape" });
      expect(screen.queryByRole("menu")).toBeNull();

      press(screen.getByRole("button", { name: "More" }));
      press(document.querySelector(".menu-scrim")!, 2);
      expect(screen.getByRole("menu")).toBeTruthy();
      press(document.querySelector(".menu-scrim")!);
      expect(screen.queryByRole("menu")).toBeNull();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("closes on a click outside", () => {
    render(<Demo onPick={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.pointerDown(document.body);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("stays open after a double click on its button, and picks nothing", () => {
    const pick = vi.fn();
    render(<Demo onPick={pick} />);
    const btn = screen.getByRole("button", { name: "More" });
    press(btn);
    press(btn, 2);
    const item = within(screen.getByRole("menu")).getByRole("menuitem");
    press(item, 2);
    expect(pick).not.toHaveBeenCalled();
    press(btn);
    expect(screen.queryByRole("menu")).toBeNull();
  });
});

/** Its question takes the place of its button; once it is answered, the next row takes its place. */
function RowsDemo({ onRemove }: { onRemove: (row: string) => void }) {
  const [rows, setRows] = useState(["first", "second"]);
  const [asking, setAsking] = useState(false);
  return (
    <ul>
      {rows.map((row) => (
        <li key={row}>
          {asking ? (
            <p>
              Remove it?{" "}
              <button
                onClick={() => {
                  onRemove(row);
                  setAsking(false);
                  setRows((all) => all.filter((r) => r !== row));
                }}
              >
                Yes, {row}
              </button>
            </p>
          ) : (
            <button onClick={() => setAsking(true)}>Remove {row}</button>
          )}
        </li>
      ))}
      <li>
        <button onClick={() => onRemove("again")}>Again</button>
      </li>
    </ul>
  );
}

describe("a double click", () => {
  it("never presses the button that takes the place of the one pressed: a question's, or the next row's", () => {
    const onRemove = vi.fn();
    render(<RowsDemo onRemove={onRemove} />);
    press(screen.getByRole("button", { name: "Remove first" }));
    press(screen.getByRole("button", { name: "Yes, first" }), 2);
    expect(onRemove).not.toHaveBeenCalled();
    press(screen.getByRole("button", { name: "Yes, first" }));
    expect(onRemove.mock.calls).toEqual([["first"]]);
    press(screen.getByRole("button", { name: "Remove second" }), 2);
    expect(screen.queryByRole("button", { name: "Yes, second" })).toBeNull();
    press(screen.getByRole("button", { name: "Remove second" }));
    expect(screen.getByRole("button", { name: "Yes, second" })).toBeTruthy();
  });

  it("presses a button that stays in its place twice", () => {
    const onRemove = vi.fn();
    render(<RowsDemo onRemove={onRemove} />);
    press(screen.getByRole("button", { name: "Again" }));
    press(screen.getByRole("button", { name: "Again" }), 2);
    expect(onRemove).toHaveBeenCalledTimes(2);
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

  it("stays open when the second click of a double click lands beside it; a click there closes it", () => {
    render(<DialogDemo />);
    press(screen.getByRole("button", { name: "Rename" }));
    const scrim = screen.getByRole("dialog").parentElement!;
    press(scrim, 2);
    press(scrim, 3);
    expect(screen.getByRole("dialog")).toBeTruthy();
    press(scrim);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("stays open when a press that began in it ends beside it", () => {
    render(<DialogDemo />);
    press(screen.getByRole("button", { name: "Rename" }));
    const scrim = screen.getByRole("dialog").parentElement!;
    // Selecting text past the edge: the browser sends the click to what holds both ends.
    fireEvent.pointerDown(screen.getByLabelText("Name"));
    fireEvent.click(scrim, { detail: 1 });
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("with nothing to press in it, puts focus on what it says, so the arrows can scroll it", () => {
    render(
      <Dialog title="Keys" onClose={() => {}}>
        <p>A long list</p>
      </Dialog>,
    );
    expect(document.activeElement).toBe(screen.getByRole("group", { name: "Keys" }));
    expect(document.activeElement?.textContent).toBe("A long list");
  });

  it("closes with an Escape pressed the moment it is on the page", () => {
    const close = vi.fn();
    render(
      <Profiler id="shown" onRender={() => fireEvent.keyDown(document.body, { key: "Escape" })}>
        <Dialog title="Rename" onClose={close}>
          <input />
        </Dialog>
      </Profiler>,
    );
    expect(close).toHaveBeenCalledOnce();
  });

  it("returns focus to the opener of the dialog whose place it took, also over several", () => {
    const Loading = ({ next }: { next: () => void }) => (
      <Dialog title="Loading" onClose={() => {}}>
        <button onClick={next}>Go on</button>
      </Dialog>
    );
    function Steps() {
      const [step, setStep] = useState(0);
      return (
        <>
          <button onClick={() => setStep(1)}>Open</button>
          {step === 1 && <Loading next={() => setStep(2)} />}
          {step === 2 && (
            <Confirm title="Sure?" confirmLabel="Yes" onConfirm={() => Promise.resolve()} onClose={() => setStep(3)}>
              Text
            </Confirm>
          )}
          {step === 3 && (
            <Dialog title="Last" onClose={() => setStep(0)}>
              <input aria-label="Name" />
            </Dialog>
          )}
        </>
      );
    }
    render(<Steps />);
    const opener = screen.getByRole("button", { name: "Open" });
    opener.focus();
    fireEvent.click(opener);
    fireEvent.click(screen.getByRole("button", { name: "Go on" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    const last = screen.getByRole("textbox", { name: "Name" });
    expect(document.activeElement).toBe(last);
    fireEvent.keyDown(last, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it("returns focus to its opener also when a field in it takes focus by itself", () => {
    const page = (open: boolean) => (
      <>
        <button>Open a link</button>
        {open && (
          <Dialog title="Link" onClose={() => {}}>
            {/* eslint-disable-next-line jsx-a11y/no-autofocus -- what the test is about */}
            <input aria-label="Link" autoFocus />
          </Dialog>
        )}
      </>
    );
    const { rerender } = render(page(false));
    const opener = screen.getByRole("button", { name: "Open a link" });
    opener.focus();
    rerender(page(true));
    expect(document.activeElement).toBe(screen.getByRole("textbox"));
    rerender(page(false));
    expect(document.activeElement).toBe(opener);
  });
});

function ConfirmDemo({ onConfirm }: { onConfirm: () => Promise<void> }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button onClick={() => setOpen(true)}>Remove</button>
      {open && (
        <Confirm title="Remove it?" confirmLabel="Remove" danger onConfirm={onConfirm} onClose={() => setOpen(false)}>
          <p>It goes away.</p>
        </Confirm>
      )}
    </>
  );
}

describe("Confirm", () => {
  it("runs the action, closes on success and returns focus", async () => {
    const onConfirm = vi.fn(async () => {});
    render(<ConfirmDemo onConfirm={onConfirm} />);
    const opener = screen.getByRole("button", { name: "Remove" });
    opener.focus();
    fireEvent.click(opener);
    const dialog = screen.getByRole("dialog", { name: "Remove it?" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    await act(async () => undefined);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it("takes the second click of a double click for no answer; the next click, Enter or a screen reader's press counts", () => {
    const onConfirm = vi.fn(() => new Promise<void>(() => {}));
    render(<ConfirmDemo onConfirm={onConfirm} />);
    press(screen.getByRole("button", { name: "Remove" }));
    const run = within(screen.getByRole("dialog")).getByRole("button", { name: "Remove" });
    press(run, 2);
    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(run); // a press without a mouse has detail 0
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("takes a double click made in it as usual", () => {
    render(<ConfirmDemo onConfirm={async () => {}} />);
    press(screen.getByRole("button", { name: "Remove" }));
    const dialog = screen.getByRole("dialog");
    const seen = vi.fn();
    dialog.addEventListener("click", seen);
    press(dialog, 1);
    press(dialog, 2);
    expect(seen).toHaveBeenCalledTimes(2);
  });

  it("stays open with the error when the action fails", async () => {
    const onConfirm = vi.fn(async () => {
      throw new PlainError("nope");
    });
    render(<ConfirmDemo onConfirm={onConfirm} />);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    fireEvent.click(within(screen.getByRole("dialog", { name: "Remove it?" })).getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("Nope.")).toBeTruthy();
    expect(screen.getByRole("dialog", { name: "Remove it?" })).toBeTruthy();
  });

  it("can't be dismissed or run again while the action runs", async () => {
    let finish!: () => void;
    const onConfirm = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
    render(<ConfirmDemo onConfirm={onConfirm} />);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    const dialog = screen.getByRole("dialog", { name: "Remove it?" });
    const run = within(dialog).getByRole("button", { name: "Remove" });
    fireEvent.click(run);
    fireEvent.click(run);
    expect(onConfirm).toHaveBeenCalledTimes(1);
    const cancel = within(dialog).getByRole("button", { name: "Cancel" }) as HTMLButtonElement;
    expect(cancel.disabled).toBe(true);
    fireEvent.click(cancel);
    fireEvent.keyDown(dialog, { key: "Escape" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    press(dialog.parentElement!);
    expect(screen.getByRole("dialog", { name: "Remove it?" })).toBeTruthy();
    await act(async () => finish());
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("can be cancelled again once a failed action has finished", async () => {
    const onConfirm = vi.fn(async () => {
      throw new PlainError("nope");
    });
    render(<ConfirmDemo onConfirm={onConfirm} />);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    const dialog = screen.getByRole("dialog", { name: "Remove it?" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));
    await screen.findByText("Nope.");
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("ErrorText", () => {
  it("shows a retry button when given one", () => {
    const retry = vi.fn();
    render(<ErrorText error={new PlainError("down")} onRetry={retry} />);
    expect(screen.getByRole("alert").textContent).toContain("Down.");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  it("comes into view in a long dialog each time it appears, and never moves a page", () => {
    const scroll = vi.fn();
    vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(scroll);
    try {
      const dialog = (error: unknown) => (
        <Dialog title="Share" onClose={() => {}}>
          <button type="button">Send</button>
          <ErrorText error={error} />
        </Dialog>
      );
      const { rerender, unmount } = render(dialog(null));
      expect(scroll).not.toHaveBeenCalled();
      rerender(dialog(new PlainError("down")));
      expect(scroll).toHaveBeenCalledTimes(1);
      expect(scroll).toHaveBeenCalledWith({ block: "nearest" });
      // Read again in the background and failed again: whoever scrolled away stays there.
      rerender(dialog(new PlainError("down")));
      expect(scroll).toHaveBeenCalledTimes(1);
      rerender(dialog(null));
      rerender(dialog(new PlainError("down")));
      expect(scroll).toHaveBeenCalledTimes(2);
      unmount();
      render(<ErrorText error={new PlainError("down")} />);
      expect(scroll).toHaveBeenCalledTimes(2);
    } finally {
      vi.restoreAllMocks();
    }
  });
});

describe("Toaster", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("shows news with Open, and ctrl Z doesn't open it", () => {
    const t = new Toaster();
    const open = vi.fn();
    render(<ToastView toaster={t} />);
    act(() => t.news("Mai shared “Plan” with you", open));
    expect(t.undo()).toBe(false);
    act(() => vi.advanceTimersByTime(TOAST_MS + 10));
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(open).toHaveBeenCalledTimes(1);
    expect(t.getState()).toBeNull();
  });

  it("labels the action that opens the removal controls", () => {
    const t = new Toaster();
    const review = vi.fn();
    render(<ToastView toaster={t} />);
    act(() => t.news("Your agent shared “Plan” with Mai", review, "Take back"));
    fireEvent.click(screen.getByRole("button", { name: "Take back" }));
    expect(review).toHaveBeenCalledOnce();
  });

  it("drops queued invitation actions when the session ends", () => {
    const t = new Toaster();
    t.news("First", vi.fn(), "Remove");
    t.news("Second", vi.fn(), "Take back");
    t.clear();
    expect(t.getState()).toBeNull();
    t.show("New session");
    t.dismiss();
    expect(t.getState()).toBeNull();
  });

  it("keeps each removal action when an agent invites two people at once", () => {
    const t = new Toaster();
    t.news("Shared with Mai", vi.fn(), "Remove");
    t.news("Shared with Khoa", vi.fn(), "Take back");
    expect(t.getState()?.text).toBe("Shared with Mai");
    t.dismiss();
    expect(t.getState()?.text).toBe("Shared with Khoa");
  });

  it("keeps an Undo on screen when news arrives, and shows the news after it", () => {
    const t = new Toaster();
    t.show("Deleted", () => {});
    t.news("Mai shared “Plan” with you", () => {});
    expect(t.getState()?.text).toBe("Deleted");
    vi.advanceTimersByTime(TOAST_UNDO_MS + 1);
    expect(t.getState()?.text).toBe("Mai shared “Plan” with you");
    vi.advanceTimersByTime(TOAST_UNDO_MS + 1);
    expect(t.getState()).toBeNull();
  });

  it("keeps an Undo on screen when several things arrive, which have no Open", () => {
    const t = new Toaster();
    t.show("Deleted", () => {});
    t.news("Mai shared 2 things with you");
    expect(t.getState()?.text).toBe("Deleted");
    vi.advanceTimersByTime(TOAST_UNDO_MS + 1);
    expect(t.getState()?.text).toBe("Mai shared 2 things with you");
  });

  it("shows news that waited after Undo has answered, not for a moment before it", () => {
    const t = new Toaster();
    t.show("Removed “Plan” from your library", () => setTimeout(() => t.show("“Plan” is back"), 500));
    t.news("Mai shared “Budget” with you", () => {});
    t.undo();
    expect(t.getState()).toBeNull();
    vi.advanceTimersByTime(499);
    expect(t.getState()).toBeNull();
    vi.advanceTimersByTime(1);
    expect(t.getState()?.text).toBe("“Plan” is back");
    vi.advanceTimersByTime(TOAST_MS + 1);
    expect(t.getState()?.text).toBe("Mai shared “Budget” with you");
  });

  it("shows news after an Undo that says nothing, and again after a message that replaced it", () => {
    const t = new Toaster();
    t.show("Deleted", () => {});
    t.news("Mai shared “Plan” with you", () => {});
    t.undo();
    vi.advanceTimersByTime(TOAST_UNDO_MS);
    expect(t.getState()?.text).toBe("Mai shared “Plan” with you");
    t.show("Link copied");
    expect(t.getState()?.text).toBe("Link copied");
    vi.advanceTimersByTime(TOAST_MS + 1);
    expect(t.getState()?.text).toBe("Mai shared “Plan” with you");
  });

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

  it("stays as long as it is told to, also after the pointer left it", () => {
    const t = new Toaster();
    t.show("Not sent", () => {}, 10_000);
    vi.advanceTimersByTime(9_999);
    expect(t.getState()?.text).toBe("Not sent");
    t.hold(true);
    t.hold(false);
    vi.advanceTimersByTime(9_999);
    expect(t.getState()?.text).toBe("Not sent");
    vi.advanceTimersByTime(1);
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

describe("ErrorText", () => {
  it("never shows a browser's own text, and keeps Try again", () => {
    const log = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const again = vi.fn();
    render(<ErrorText error={new DOMException("The quota has been exceeded.", "QuotaExceededError")} onRetry={again} />);
    expect(screen.getByRole("alert").textContent).toBe("Something went wrong. Try again.Try again");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(again).toHaveBeenCalledOnce();
    log.mockRestore();
  });
});
