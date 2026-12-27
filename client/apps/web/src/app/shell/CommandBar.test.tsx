import { act, fireEvent, screen, within } from "@testing-library/react";
import { ToastView } from "@cadenza/ui-web";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setCommandBar, setKeysHelp, useCommandBar, useKeysHelp } from "../help.ts";
import { KeyProvider, useKeys, type KeyHandlers } from "../keys.tsx";
import { singleKeysPref } from "../prefs.ts";
import { makeServices, renderWith } from "../test/helpers.tsx";
import { CommandBar } from "./CommandBar.tsx";
import { KeysHelp } from "./KeysHelp.tsx";

afterEach(() => {
  singleKeysPref.set(true);
  act(() => {
    setCommandBar(false);
    setKeysHelp(false);
  });
});

function Host({ handlers }: { handlers: KeyHandlers }) {
  useKeys(handlers);
  useKeys({ commands: () => setCommandBar(true), help: () => setKeysHelp(true) }, true);
  const bar = useCommandBar();
  const help = useKeysHelp();
  return (
    <>
      <a href="/a/t1">Row</a>
      {bar && <CommandBar />}
      {help && <KeysHelp />}
    </>
  );
}

function show(handlers: KeyHandlers) {
  const { services } = makeServices({});
  renderWith(
    <KeyProvider>
      <Host handlers={handlers} />
      <ToastView toaster={services.toaster} />
    </KeyProvider>,
    services,
  );
  const row = screen.getByRole("link", { name: "Row" });
  act(() => row.focus());
  return row;
}

const open = () => {
  fireEvent.keyDown(document.activeElement ?? document.body, { key: ":", shiftKey: true });
  return screen.getByRole("dialog", { name: "Commands" });
};
const names = (bar: HTMLElement) =>
  within(bar)
    .getAllByRole("option")
    .map((o) => o.firstChild?.textContent);

describe("the command bar", () => {
  it.each([{ isComposing: true }, { keyCode: 229 }])("leaves Enter to the input method: %o", (ime) => {
    const share = vi.fn();
    show({ share });
    const field = within(open()).getByRole("combobox");
    fireEvent.change(field, { target: { value: "share" } });
    fireEvent.keyDown(field, { key: "Enter", ...ime });
    expect(share).not.toHaveBeenCalled();
    fireEvent.keyDown(field, { key: "Enter" });
    expect(share).toHaveBeenCalledTimes(1);
  });

  it("opens with : and lists what this screen takes, each with its keys", () => {
    show({ share: vi.fn(), star: vi.fn(), "list-next": vi.fn() });
    const bar = open();
    expect(document.activeElement).toBe(within(bar).getByRole("combobox", { name: "Type a command" }));
    // Moving is a key, not a command; Delete has no handler here.
    expect(names(bar)).toEqual(["Show the keys", "Star or unstar", "Share"]);
    expect(within(bar).getByRole("option", { name: /^Share/ }).textContent).toBe("Shareshift S");
    expect(
      within(bar)
        .getByRole("option", { name: /^Show the keys/ })
        .getAttribute("aria-selected"),
    ).toBe("true");
  });

  it("narrows as you type, and says when nothing matches", () => {
    show({ share: vi.fn(), star: vi.fn() });
    const bar = open();
    const field = within(bar).getByRole("combobox");
    fireEvent.change(field, { target: { value: "sta un" } });
    expect(names(bar)).toEqual(["Star or unstar"]);
    fireEvent.change(field, { target: { value: "zzz" } });
    expect(within(bar).queryAllByRole("option")).toHaveLength(0);
    expect(within(bar).getByRole("status").textContent).toBe("No command matches.");
  });

  it("runs the one you pick with ↓ and enter, where the reader was", () => {
    let at: Element | null = null;
    const share = vi.fn(() => {
      at = document.activeElement;
    });
    const row = show({ share, star: vi.fn() });
    const bar = open();
    const field = within(bar).getByRole("combobox");
    fireEvent.keyDown(field, { key: "ArrowDown" });
    fireEvent.keyDown(field, { key: "ArrowDown" });
    expect(
      within(bar)
        .getByRole("option", { name: /^Share/ })
        .getAttribute("aria-selected"),
    ).toBe("true");
    fireEvent.keyDown(field, { key: "ArrowDown" });
    fireEvent.keyDown(field, { key: "ArrowUp" });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(share).toHaveBeenCalledTimes(1);
    expect(at).toBe(row);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("runs a command on click, and says so when nothing takes it", async () => {
    show({ star: () => false });
    const bar = open();
    fireEvent.click(within(bar).getByRole("option", { name: /^Star or unstar/ }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(await screen.findByText("That command doesn't work on this screen.")).toBeTruthy();
  });

  it("with single-key shortcuts off, opens with ctrl ; and shows only the keys that still work", () => {
    singleKeysPref.set(false);
    show({ share: vi.fn(), undo: vi.fn() });
    fireEvent.keyDown(document.body, { key: ":", shiftKey: true });
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.keyDown(document.body, { key: ";", ctrlKey: true });
    const bar = screen.getByRole("dialog", { name: "Commands" });
    expect(within(bar).getByRole("option", { name: /^Share/ }).textContent).toBe("Share");
    expect(within(bar).getByRole("option", { name: /^Undo/ }).textContent).toBe("Undo the last actionctrl Z");
  });
});

describe("the ? list", () => {
  const groups = (dlg: HTMLElement) =>
    within(dlg)
      .getAllByRole("heading", { level: 3 })
      .map((h) => h.textContent);

  it("lists every key by where it works", () => {
    show({});
    fireEvent.keyDown(document.body, { key: "?", shiftKey: true });
    const dlg = screen.getByRole("dialog", { name: "Keys" });
    expect(groups(dlg)).toEqual([
      "Anywhere",
      "Go to",
      "Library and lists",
      "Artifact",
      "When an agent asks",
      "Settings, Clients and Admin",
      "Menus and dialogs",
    ]);
    const row = (label: string) => within(dlg).getAllByText(label)[0]?.parentElement?.textContent;
    expect(row("Next or previous section")).toBe("] ][ [shift Jshift KNext or previous section");
    expect(row("Star or unstar")).toBe("s*Star or unstar");
    expect(row("Share")).toBe("shift SShare");
    expect(row("Copy link")).toBe("yCopy link");
    expect(row("Half a page")).toBe("ctrl Dctrl UHalf a page");
    expect(dlg.textContent).toContain("Single-key shortcuts can be turned off in Settings → Keyboard.");
  });

  it("with single-key shortcuts off, opens from the command bar and lists only what still works", () => {
    singleKeysPref.set(false);
    show({});
    fireEvent.keyDown(document.body, { key: "?", shiftKey: true });
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.keyDown(document.body, { key: ";", ctrlKey: true });
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "Enter" });
    const dlg = screen.getByRole("dialog", { name: "Keys" });
    expect(groups(dlg)).not.toContain("Go to");
    expect(within(dlg).queryByText("Star or unstar")).toBeNull();
    expect(within(dlg).getByText("Move in the list").parentElement?.textContent).toBe("↓↑Move in the list");
    expect(dlg.textContent).toContain("Single-key shortcuts are off");
  });
});
