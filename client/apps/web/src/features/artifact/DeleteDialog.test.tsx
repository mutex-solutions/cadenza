import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DeleteDialog } from "./DeleteDialog.tsx";

const show = (onDelete: (withCopies: boolean) => Promise<void>) =>
  renderWith(<DeleteDialog title="Plan" onClose={() => {}} onDelete={onDelete} />, makeServices({}).services);
const copies = () => screen.getByRole<HTMLInputElement>("checkbox", { name: "Also remove the copies" });
const press = () => fireEvent.click(screen.getByRole("button", { name: "Delete" }));

describe("DeleteDialog", () => {
  it("says that copies stay, and leaves them alone unless asked", async () => {
    const onDelete = vi.fn(async () => {});
    show(onDelete);
    expect(
      screen.getByText(/Copies you published or sent stay too, unless you remove them here or later in Settings → Sharing\./),
    ).toBeTruthy();
    expect(copies().checked).toBe(false);
    press();
    await waitFor(() => expect(onDelete).toHaveBeenCalledWith(false));
  });

  it("removes the copies too when asked, and keeps the choice when it fails", async () => {
    const onDelete = vi.fn(() => Promise.reject(new Error("the link was not removed")));
    show(onDelete);
    fireEvent.click(copies());
    press();
    expect(await screen.findByText(/the link was not removed/i)).toBeTruthy();
    expect(onDelete).toHaveBeenCalledWith(true);
    expect(copies().checked).toBe(true);
  });
});
