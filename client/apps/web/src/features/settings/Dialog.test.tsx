import { render } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { Dialog } from "./Dialog.tsx";

it("opens settings over the page as a modal dialog", () => {
  const modal = vi.spyOn(HTMLDialogElement.prototype, "showModal");
  try {
    render(
      <Dialog title="Settings" onClose={vi.fn()}>
        Options
      </Dialog>,
    );
    expect(modal).toHaveBeenCalledOnce();
  } finally {
    modal.mockRestore();
  }
});
