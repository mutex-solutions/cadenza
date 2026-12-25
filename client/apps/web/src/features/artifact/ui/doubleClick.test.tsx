import { fireEvent, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { Dialog } from "./Dialog.tsx";
import { Menu } from "./Menu.tsx";

/** A mouse press as a browser sends it; `n` is 2 for the second click of a double click. */
function press(el: Element, n = 1) {
  fireEvent.mouseDown(el, { detail: n });
  if (el.isConnected) fireEvent.click(el, { detail: n });
}

function Deleting({ onDelete }: { onDelete: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Menu label="More" items={[{ label: "Delete", onSelect: () => setOpen(true) }]} />
      {open && (
        <Dialog title="Delete it?" onClose={() => setOpen(false)}>
          <button onClick={onDelete}>Delete for good</button>
        </Dialog>
      )}
    </>
  );
}

describe("a double click", () => {
  it("on a menu's button leaves the menu open", () => {
    render(<Deleting onDelete={() => {}} />);
    const more = screen.getByRole("button", { name: "More" });
    press(more);
    press(more, 2);
    expect(screen.getByRole("menu")).toBeTruthy();
    press(more);
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("on what opens a dialog neither closes it nor presses a button in it", () => {
    const onDelete = vi.fn();
    render(<Deleting onDelete={onDelete} />);
    press(screen.getByRole("button", { name: "More" }));
    press(screen.getByRole("menuitem", { name: "Delete" }));
    const dialog = screen.getByRole("dialog");
    const beside = document.querySelector(".cz-scrim-close")!;
    press(beside, 2);
    press(within(dialog).getByRole("button", { name: "Delete for good" }), 2);
    expect(screen.getByRole("dialog")).toBe(dialog);
    expect(onDelete).not.toHaveBeenCalled();
    press(beside);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
